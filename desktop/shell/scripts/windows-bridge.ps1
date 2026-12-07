<#
.SYNOPSIS
  The bridge from the Tauri app to the Go shell on Windows: installs the released Tauri 2.6.1 app, runs it once, then
  runs the Go installer over it exactly as the Tauri updater runs an update (/P /UPDATE /R), and checks that the Go app
  takes over the same install, data folder, Credential Manager item and WebView2 storage. Exits non-zero on any failure.

.DESCRIPTION
    pwsh -NoProfile -File desktop/shell/scripts/windows-bridge.ps1 -Installer C:\path\to\scriobh-desktop-v2.7.4-windows-amd64-setup.exe

  For a throwaway Windows machine (a GitHub runner): it refuses to run where Scriobh is installed or a data folder
  exists. The Tauri 2.6.1 installer is downloaded from the GitHub release and checked against the SHA-256 below.

  In order (every wait is bounded):
    1. the Tauri 2.6.1 installer, silent; the Tauri app started, its window open, its data folder holding a database,
       its key in Credential Manager (instance-secret-key.Scriobh) and its WebView2 storage in
       %LOCALAPPDATA%\app.scriobh\EBWebView; then its window closed, and the app and its server gone.
    2. the Go installer run as tauri-plugin-updater 2.14.1 runs it (ShellExecute, "/P /UPDATE /R"): it exits 0 and starts
       the app again itself (/R).
    3. one uninstall entry (HKCU\...\Uninstall\Scriobh) with the new version, the install folder holding the Go shell's
       three files; the relaunched app's server answers GET /healthz over its socket (it opened the Tauri app's
       database, which it can only do with the key it read from Credential Manager: a key it cannot read stops the
       launch, and it never makes a new one for a folder that has a database); still one Credential Manager item; a
       visible window with WebView2 under the app, whose storage is the same EBWebView folder (written by this run,
       and no WebView2 folder beside the program).
    4. the window closed: exit code 0; the uninstaller; the data folder left.
  Not covered: the Tauri updater's own check, download and menu (the feed and the click); the installer here is the one
  built by this run, not the one the feed names.
#>
param(
  [Parameter(Mandatory = $true)][string]$Installer,
  [int]$TimeoutSeconds = 120
)

$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest

$TauriUrl    = 'https://github.com/crueber/scriobh/releases/download/v2.6.1/scriobh-desktop-v2.6.1-windows-amd64-setup.exe'
$TauriSha256 = '4144aca6fd55d928298ed3be097abbba485eee4b8d77563ba6fce13613bb627e'

function Say([string]$m) { Write-Host "windows-bridge: $m" }
function Ok([string]$m) { Write-Host "windows-bridge: ok: $m" }
function Fail([string]$m) { Write-Host "windows-bridge: FAIL: $m"; throw "windows-bridge: $m" }

$instDir   = Join-Path $env:LOCALAPPDATA 'Scriobh'
$dataDir   = Join-Path $env:APPDATA 'Scriobh'
$ownDir    = Join-Path $env:LOCALAPPDATA 'app.scriobh'
$ebDir     = Join-Path $ownDir 'EBWebView'
$uninstKey = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\Scriobh'
$app       = Join-Path $instDir 'scriobh-desktop.exe'
$credTarget = 'instance-secret-key.Scriobh'

Add-Type -TypeDefinition @'
using System;
using System.Collections.Generic;
using System.Runtime.InteropServices;
using System.Text;
public static class BridgeWindows {
  delegate bool EnumProc(IntPtr hwnd, IntPtr lParam);
  [DllImport("user32.dll")] static extern bool EnumWindows(EnumProc cb, IntPtr lParam);
  [DllImport("user32.dll")] static extern uint GetWindowThreadProcessId(IntPtr hwnd, out uint pid);
  [DllImport("user32.dll")] static extern bool IsWindowVisible(IntPtr hwnd);
  [DllImport("user32.dll", CharSet = CharSet.Unicode)] static extern int GetClassName(IntPtr hwnd, StringBuilder s, int n);
  [DllImport("user32.dll", CharSet = CharSet.Unicode)] static extern int GetWindowText(IntPtr hwnd, StringBuilder s, int n);
  [DllImport("user32.dll")] public static extern bool PostMessage(IntPtr hwnd, uint msg, IntPtr w, IntPtr l);
  public class Win { public IntPtr Handle; public string Class; public string Title; public bool Visible; }
  public static List<Win> Of(int pid) {
    var all = new List<Win>();
    EnumWindows((h, l) => {
      uint p; GetWindowThreadProcessId(h, out p);
      if (p == (uint)pid) {
        var c = new StringBuilder(256); GetClassName(h, c, 256);
        var t = new StringBuilder(512); GetWindowText(h, t, 512);
        all.Add(new Win { Handle = h, Class = c.ToString(), Title = t.ToString(), Visible = IsWindowVisible(h) });
      }
      return true;
    }, IntPtr.Zero);
    return all;
  }
}
'@

function Wait-Until([scriptblock]$cond, [int]$seconds) {
  $deadline = (Get-Date).AddSeconds($seconds)
  while ((Get-Date) -lt $deadline) { if (& $cond) { return $true }; Start-Sleep -Milliseconds 500 }
  return [bool](& $cond)
}
function Get-Procs([string]$name) { @(Get-CimInstance Win32_Process -Filter "Name = '$name'" -ErrorAction SilentlyContinue) }
function Get-AppProc { @(Get-Procs 'scriobh-desktop.exe' | Where-Object { $_.ExecutablePath -eq $app }) | Select-Object -First 1 }
# The Credential Manager items for the key (cmdkey prints each as "Target: LegacyGeneric:target=<name>").
function Get-Creds { @(& cmdkey.exe /list 2>$null | Where-Object { $_ -match 'Target:' -and $_.Contains($credTarget) }) }
function Get-Visible([int]$id) { @([BridgeWindows]::Of($id) | Where-Object { $_.Visible -and $_.Title }) | Select-Object -First 1 }
function Invoke-SocketGet([string]$path, [string]$route) {
  $sock = [System.Net.Sockets.Socket]::new([System.Net.Sockets.AddressFamily]::Unix, [System.Net.Sockets.SocketType]::Stream, [System.Net.Sockets.ProtocolType]::Unspecified)
  try {
    $sock.ReceiveTimeout = 5000; $sock.SendTimeout = 5000
    $sock.Connect([System.Net.Sockets.UnixDomainSocketEndPoint]::new($path))
    [void]$sock.Send([System.Text.Encoding]::ASCII.GetBytes("GET $route HTTP/1.1`r`nHost: localhost`r`nConnection: close`r`n`r`n"))
    $buf = New-Object byte[] 4096; $all = New-Object System.IO.MemoryStream
    while (($n = $sock.Receive($buf)) -gt 0) { $all.Write($buf, 0, $n) }
    $text = [System.Text.Encoding]::UTF8.GetString($all.ToArray())
    if ($text -match '^HTTP/1\.[01] (\d{3})') { return [int]$Matches[1] }
    return 0
  } finally { $sock.Dispose() }
}
function Close-And-Wait([int]$id, [string]$who) {
  $w = Get-Visible $id
  if ($null -eq $w) { Fail "$who has no visible window to close" }
  [void][BridgeWindows]::PostMessage($w.Handle, 0x0010, [IntPtr]::Zero, [IntPtr]::Zero) # WM_CLOSE, as the close button
  $gone = Wait-Until { -not (Get-Process -Id $id -ErrorAction SilentlyContinue) -and @(Get-Procs 'scriobh-desktop-server.exe').Count -eq 0 } 40
  if (-not $gone) { Fail "$who or its server was still running 40 s after its window was closed" }
}
function Stop-Leftovers {
  foreach ($n in 'scriobh-desktop.exe', 'scriobh-desktop-server.exe') { foreach ($p in Get-Procs $n) { Stop-Process -Id $p.ProcessId -Force -ErrorAction SilentlyContinue } }
}

try {
  # ---- 0. A clean machine, and the Tauri installer as released.
  if (-not (Test-Path -LiteralPath $Installer -PathType Leaf)) { Fail "no installer at $Installer" }
  $Installer = (Resolve-Path -LiteralPath $Installer).Path
  if (Test-Path -LiteralPath $uninstKey) { Fail "Scriobh is already installed for this account; this script runs only on a clean machine" }
  if (Test-Path -LiteralPath $dataDir) { Fail "a data folder already exists ($dataDir); this script runs only on a clean machine" }
  $tauri = Join-Path ([IO.Path]::GetTempPath()) 'scriobh-desktop-v2.6.1-windows-amd64-setup.exe'
  Invoke-WebRequest -Uri $TauriUrl -OutFile $tauri -UseBasicParsing
  $got = (Get-FileHash -Algorithm SHA256 -LiteralPath $tauri).Hash.ToLower()
  if ($got -ne $TauriSha256) { Fail "the Tauri 2.6.1 installer's SHA-256 is $got, not the pinned $TauriSha256" }
  Say "Tauri 2.6.1 installer from the GitHub release (sha256 $got); Go installer $Installer (sha256 $((Get-FileHash -Algorithm SHA256 -LiteralPath $Installer).Hash.ToLower()))"
  # The first-run notices said and the update question answered (no automatic checks: this run installs the Go
  # installer itself), in the folder both shells keep them in.
  New-Item -ItemType Directory -Force -Path $ownDir | Out-Null
  foreach ($m in 'notice-keychain-unavailable', 'notice-key-missing', 'notice-key-file-over-keychain', 'updates-asked') { New-Item -ItemType File -Force -Path (Join-Path $ownDir $m) | Out-Null }

  # ---- 1. The Tauri app, installed and run once.
  $p = Start-Process -FilePath $tauri -ArgumentList '/S' -Wait -PassThru
  if ($p.ExitCode -ne 0) { Fail "the Tauri 2.6.1 installer exited with $($p.ExitCode)" }
  $tv = (Get-ItemProperty -LiteralPath $uninstKey).DisplayVersion
  if ($tv -ne '2.6.1') { Fail "the Tauri install says version [$tv]" }
  $t = Start-Process -FilePath $app -WorkingDirectory $instDir -PassThru
  $ready = Wait-Until {
    if ($t.HasExited) { return $true }
    (Test-Path -LiteralPath (Join-Path $dataDir 'scriobh.db')) -and (Test-Path -LiteralPath $ebDir) -and (@(Get-Creds).Count -ge 1) -and ($null -ne (Get-Visible $t.Id))
  } $TimeoutSeconds
  if ($t.HasExited) { Fail "the Tauri app exited by itself with $($t.ExitCode)" }
  if (-not $ready) { Fail "after $TimeoutSeconds s the Tauri app had not made its database, its WebView2 storage, its key and its window (db $(Test-Path (Join-Path $dataDir 'scriobh.db')), EBWebView $(Test-Path $ebDir), key $(@(Get-Creds).Count))" }
  Start-Sleep -Seconds 5
  $w = Get-Visible $t.Id
  Ok "the Tauri 2.6.1 app ran: window [$($w.Title)], a database in $dataDir, its key in Credential Manager ($credTarget), WebView2 storage in $ebDir"
  Close-And-Wait $t.Id 'the Tauri app'
  Ok 'the Tauri app and its server exited after its window was closed'
  $ebBefore = (Get-Item -LiteralPath $ebDir).LastWriteTimeUtc
  Start-Sleep -Seconds 2

  # ---- 2. The Go installer, as the Tauri updater runs it.
  # Not -Wait: Start-Process -Wait waits for the process and everything it starts, and /R starts the app, which runs
  # until it is closed. Wait for the installer's own process only (the handle is read first so ExitCode is kept).
  $p = Start-Process -FilePath $Installer -ArgumentList '/P', '/UPDATE', '/R' -PassThru
  $null = $p.Handle
  if (-not $p.WaitForExit(300000)) { Fail 'the Go installer, run as an update (/P /UPDATE /R), did not exit within 5 minutes' }
  if ($p.ExitCode -ne 0) { Fail "the Go installer, run as an update (/P /UPDATE /R), exited with $($p.ExitCode)" }
  $script:g = $null
  if (-not (Wait-Until { $script:g = Get-AppProc; $null -ne $script:g } 60)) { Fail 'the installer did not start the app again (/R)' }
  Ok "the Go installer exited 0 and started the app again (pid $($script:g.ProcessId))"

  # ---- 3. The Go app on the Tauri app's install, data, key and storage.
  $keys = @(Get-ChildItem 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall' | Where-Object { $_.GetValue('DisplayName') -eq 'Scriobh' })
  if ($keys.Count -ne 1) { Fail "$($keys.Count) uninstall entries are named Scriobh, want 1" }
  $gv = (Get-ItemProperty -LiteralPath $uninstKey).DisplayVersion
  if ($gv -eq '2.6.1') { Fail 'the uninstall entry still says 2.6.1' }
  $files = @(Get-ChildItem -LiteralPath $instDir -Recurse -File | ForEach-Object { $_.Name } | Sort-Object)
  if (($files -join ' ') -ne 'scriobh-desktop-server.exe scriobh-desktop.exe uninstall.exe') { Fail "the install folder holds [$($files -join ' ')]" }
  Ok "one uninstall entry, version $gv, and the install folder holds the Go shell's three files"
  $sockFile = Join-Path $dataDir 'desktop\socket'
  $script:code = 0
  $up = Wait-Until {
    if (-not (Test-Path -LiteralPath $sockFile)) { return $false }
    try { $script:code = Invoke-SocketGet ((Get-Content -LiteralPath $sockFile -TotalCount 1).Trim()) '/healthz' } catch { $script:code = 0 }
    $script:code -eq 200
  } $TimeoutSeconds
  if (-not $up) { Fail "the Go app's server did not answer over its socket ($script:code): it could not open the Tauri app's data with the key in Credential Manager" }
  Ok "the Go app's server answers over its socket on the Tauri app's data folder, which it opened with the key the Tauri app put in Credential Manager"
  if (@(Get-Creds).Count -ne 1) { Fail "$(@(Get-Creds).Count) Credential Manager items for $credTarget, want 1" }
  Ok 'still one Credential Manager item'
  $script:w = $null
  if (-not (Wait-Until { $script:w = @([BridgeWindows]::Of($script:g.ProcessId) | Where-Object { $_.Visible -and $_.Class -eq 'WailsWebviewWindow' }) | Select-Object -First 1; $null -ne $script:w } 60)) { Fail 'the Go app shows no visible window' }
  $wv = @(Get-CimInstance Win32_Process -Filter "Name = 'msedgewebview2.exe' AND ParentProcessId = $($script:g.ProcessId)" -ErrorAction SilentlyContinue)
  if ($wv.Count -lt 1) { Fail 'no WebView2 process runs under the Go app' }
  Start-Sleep -Seconds 5
  if ((Get-Item -LiteralPath $ebDir).LastWriteTimeUtc -le $ebBefore -and -not @(Get-ChildItem -LiteralPath $ebDir -Recurse -File -ErrorAction SilentlyContinue | Where-Object { $_.LastWriteTimeUtc -gt $ebBefore }).Count) {
    Fail "nothing in $ebDir was written by the Go app: its WebView2 keeps its storage elsewhere"
  }
  foreach ($other in (Join-Path $instDir 'scriobh-desktop.exe.WebView2'), (Join-Path $env:LOCALAPPDATA 'scriobh-desktop.exe'), (Join-Path $env:APPDATA 'scriobh-desktop.exe')) {
    if (Test-Path -LiteralPath $other) { Fail "the Go app's WebView2 made $other (its storage is not the Tauri app's)" }
  }
  Ok "the Go app's window [$($script:w.Title)] is open with WebView2, whose storage is the Tauri app's $ebDir"

  # ---- 4. Close, uninstall.
  $gid = $script:g.ProcessId
  $proc = Get-Process -Id $gid
  [void][BridgeWindows]::PostMessage($script:w.Handle, 0x0010, [IntPtr]::Zero, [IntPtr]::Zero)
  if (-not (Wait-Until { $proc.HasExited -and @(Get-Procs 'scriobh-desktop-server.exe').Count -eq 0 } 40)) { Fail 'the Go app or its server was still running 40 s after its window was closed' }
  Ok 'the Go app and its server exited after its window was closed'
  $p = Start-Process -FilePath (Join-Path $instDir 'uninstall.exe') -ArgumentList '/S' -Wait -PassThru
  if ($p.ExitCode -ne 0) { Fail "the uninstaller exited with $($p.ExitCode)" }
  if (-not (Wait-Until { -not (Test-Path -LiteralPath $instDir) -and -not (Test-Path -LiteralPath $uninstKey) } 60)) { Fail 'after 60 s the install folder or the uninstall key is still there' }
  if (-not (Test-Path -LiteralPath $dataDir)) { Fail 'the data folder is gone' }
  Ok 'uninstalled; the data folder was left'
  Say 'all checks passed'
  exit 0
} catch {
  if ("$_" -notlike 'windows-bridge:*') { Write-Host "windows-bridge: FAIL: $_" }
  foreach ($d in $instDir, $dataDir, $ownDir) { if (Test-Path -LiteralPath $d) { Write-Host "${d}:"; Get-ChildItem -LiteralPath $d -Force | Format-Table -AutoSize | Out-Host } }
  (@(Get-Procs 'scriobh-desktop.exe') + @(Get-Procs 'scriobh-desktop-server.exe')) | Select-Object ProcessId, ParentProcessId, Name, ExecutablePath | Out-Host
  & cmdkey.exe /list | Out-Host
  Stop-Leftovers
  exit 1
}
