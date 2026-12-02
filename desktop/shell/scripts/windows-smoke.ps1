<#
.SYNOPSIS
  Installs the Windows installer silently, starts the app, sees its server answer, quits it, uninstalls it, and checks
  that nothing of the install is left. Exits non-zero on any failure.

.DESCRIPTION
  Written for a GitHub Actions windows-latest runner (PowerShell 7, WebView2 present, an interactive desktop session),
  without a Windows machine to try it on. It first passed in v2.7.2's release (install, the server over its socket,
  the port's refusal, quit, uninstall); that run saw no main window and an exit code of 1 after taskkill, which the
  checks of the window, the webview and the exit code, and the app's standard error, now settle.

    pwsh -NoProfile -File desktop/shell/scripts/windows-smoke.ps1 -Installer C:\path\to\scriobh-desktop-v2.7.0-windows-amd64-setup.exe

  Run it on a throwaway machine: it installs into this account (%LOCALAPPDATA%\Scriobh), and the app's server makes
  its data folder (%APPDATA%\Scriobh) and may put its key in Credential Manager (service Scriobh). It refuses to run
  where Scriobh is already installed or a data folder exists, so that it never touches someone's real install.

  What it checks, in order (every wait is bounded):
    1. installer /S exits 0; the install folder holds exactly scriobh-desktop.exe, scriobh-desktop-server.exe and
       uninstall.exe; the uninstall key (HKCU\...\Uninstall\Scriobh) has the values Tauri's installer wrote; the
       install folder is remembered (HKCU\Software\scriobh\Scriobh); the scriobh: scheme and the .md, .markdown and
       .epub associations open the app; the Start menu and desktop shortcuts exist.
    2. the app starts (scriobh-desktop.exe with no arguments, as the shortcut starts it, its standard output and error
       redirected to files); within the time allowed its server,
       scriobh-desktop-server.exe from the install folder and a child of the app, records its port and socket in the
       data folder (desktop\port, desktop\socket); GET /healthz over the socket (AF_UNIX, the transport everything but
       the window uses) answers 200; a plain GET /healthz on the window's port does not (404: the port answers only
       the launch token's holder); the server listens on 127.0.0.1 only, on that one port. The app shows a visible
       window of Wails' class (WailsWebviewWindow), and WebView2 runs under it (msedgewebview2.exe, a child of the app):
       the window and its webview exist, not only the server.
    3. the window is closed as its close button closes it (WM_CLOSE to that window alone; taskkill would also send it
       to Wails' hidden message window); the app exits by itself with code 0, and its server after it, within the time
       allowed (the app gives the server 10 s).
  What the app writes to standard error (the errors Wails reports through the shell's ErrorHandler) is printed at the
  end, passed or failed.
    4. uninstall.exe /S removes the install folder, the uninstall key, the scheme, the associations and the
       shortcuts, and leaves the data folder (%APPDATA%\Scriobh) where it was.
  The first-run notices and the question about updates are answered in advance (empty marker files in
  %LOCALAPPDATA%\app.scriobh, where the shell keeps them), so that no dialog is open when the app is asked to quit.
#>
param(
  [Parameter(Mandatory = $true)][string]$Installer,
  [int]$StartTimeoutSeconds = 120,
  [int]$QuitTimeoutSeconds = 40
)

$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest

$script:failed = $false
function Say([string]$m) { Write-Host "windows-smoke: $m" }
function Ok([string]$m) { Write-Host "windows-smoke: ok: $m" }
function Fail([string]$m) { Write-Host "windows-smoke: FAIL: $m"; throw "windows-smoke: $m" }

$instDir   = Join-Path $env:LOCALAPPDATA 'Scriobh'
$dataDir   = Join-Path $env:APPDATA 'Scriobh'
$ownDir    = Join-Path $env:LOCALAPPDATA 'app.scriobh'
$uninstKey = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\Scriobh'
$startLnk  = Join-Path ([Environment]::GetFolderPath('Programs')) 'Scriobh.lnk'
$deskLnk   = Join-Path ([Environment]::GetFolderPath('DesktopDirectory')) 'Scriobh.lnk'
$app       = Join-Path $instDir 'scriobh-desktop.exe'
$server    = Join-Path $instDir 'scriobh-desktop-server.exe'

function Get-Default([string]$key) {
  # The key's default value, or $null.
  if (-not (Test-Path -LiteralPath $key)) { return $null }
  return (Get-Item -LiteralPath $key).GetValue('')
}

function Wait-Until([scriptblock]$cond, [int]$seconds) {
  $deadline = (Get-Date).AddSeconds($seconds)
  while ((Get-Date) -lt $deadline) {
    if (& $cond) { return $true }
    Start-Sleep -Milliseconds 500
  }
  return [bool](& $cond)
}

# The processes of that name. PowerShell unrolls what a function returns: none is $null and one is the object itself, so
# a caller that counts wraps the call in @() (with Set-StrictMode, $null.Count throws; the first run on a runner did).
function Get-Procs([string]$name) {
  @(Get-CimInstance Win32_Process -Filter "Name = '$name'" -ErrorAction SilentlyContinue)
}

function Invoke-SocketGet([string]$path, [string]$route) {
  # GET <route> over the server's AF_UNIX socket, with the one Host the socket accepts; returns the status code.
  $sock = [System.Net.Sockets.Socket]::new([System.Net.Sockets.AddressFamily]::Unix, [System.Net.Sockets.SocketType]::Stream, [System.Net.Sockets.ProtocolType]::Unspecified)
  try {
    $sock.ReceiveTimeout = 5000
    $sock.SendTimeout = 5000
    $sock.Connect([System.Net.Sockets.UnixDomainSocketEndPoint]::new($path))
    $req = [System.Text.Encoding]::ASCII.GetBytes("GET $route HTTP/1.1`r`nHost: localhost`r`nConnection: close`r`n`r`n")
    [void]$sock.Send($req)
    $buf = New-Object byte[] 4096
    $all = New-Object System.IO.MemoryStream
    while (($n = $sock.Receive($buf)) -gt 0) { $all.Write($buf, 0, $n) }
    $text = [System.Text.Encoding]::UTF8.GetString($all.ToArray())
    if ($text -match '^HTTP/1\.[01] (\d{3})') { return [int]$Matches[1] }
    return 0
  } finally {
    $sock.Dispose()
  }
}

# The top-level windows of a process: handle, class, title and whether it is visible (EnumWindows).
Add-Type -TypeDefinition @'
using System;
using System.Collections.Generic;
using System.Runtime.InteropServices;
using System.Text;
public static class SmokeWindows {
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

function Show-ShellErrors {
  if ($script:shellErr -and (Test-Path -LiteralPath $script:shellErr)) {
    $text = Get-Content -LiteralPath $script:shellErr -Raw -ErrorAction SilentlyContinue
    if ($text) { Write-Host "windows-smoke: the app's standard error:"; Write-Host $text } else { Say "the app wrote nothing to standard error" }
  }
}

function Stop-Leftovers {
  foreach ($n in 'scriobh-desktop.exe', 'scriobh-desktop-server.exe') {
    foreach ($p in Get-Procs $n) { Stop-Process -Id $p.ProcessId -Force -ErrorAction SilentlyContinue }
  }
}

try {
  # ---- 0. Preconditions: an installer, and a machine with no Scriobh on it.
  if (-not (Test-Path -LiteralPath $Installer -PathType Leaf)) { Fail "no installer at $Installer" }
  $Installer = (Resolve-Path -LiteralPath $Installer).Path
  if (Test-Path -LiteralPath $uninstKey) { Fail "Scriobh is already installed for this account ($uninstKey); this script runs only on a clean machine" }
  if (Test-Path -LiteralPath $dataDir) { Fail "a data folder already exists ($dataDir); this script runs only on a clean machine" }
  if (@(Get-Procs 'scriobh-desktop.exe').Count -or @(Get-Procs 'scriobh-desktop-server.exe').Count) { Fail 'a Scriobh process is already running' }
  Say "installer $Installer ($((Get-Item -LiteralPath $Installer).Length) bytes, sha256 $((Get-FileHash -Algorithm SHA256 -LiteralPath $Installer).Hash.ToLower()))"
  Say "$([Environment]::OSVersion.VersionString); PowerShell $($PSVersionTable.PSVersion)"

  New-Item -ItemType Directory -Force -Path $ownDir | Out-Null
  foreach ($m in 'notice-keychain-unavailable', 'notice-key-missing', 'notice-key-file-over-keychain', 'updates-asked') {
    New-Item -ItemType File -Force -Path (Join-Path $ownDir $m) | Out-Null
  }
  Ok "first-run notices and the update question answered in advance ($ownDir)"

  # The extensions' classes before the install: the uninstall must put back exactly these (a runner may have some).
  $extBefore = @{}
  foreach ($ext in '.md', '.markdown', '.epub') { $extBefore[$ext] = Get-Default "HKCU:\Software\Classes\$ext" }

  # ---- 1. Silent install.
  $p = Start-Process -FilePath $Installer -ArgumentList '/S' -Wait -PassThru
  if ($p.ExitCode -ne 0) { Fail "the silent install exited with $($p.ExitCode)" }
  $files = @(Get-ChildItem -LiteralPath $instDir -Recurse -File | ForEach-Object { $_.Name } | Sort-Object)
  if (($files -join ' ') -ne 'scriobh-desktop-server.exe scriobh-desktop.exe uninstall.exe') { Fail "the install folder holds [$($files -join ' ')]" }
  $k = Get-ItemProperty -LiteralPath $uninstKey
  $want = [ordered]@{
    DisplayName     = 'Scriobh'
    Publisher       = 'scriobh'
    MainBinaryName  = 'scriobh-desktop.exe'
    DisplayIcon     = "`"$app`""
    InstallLocation = "`"$instDir`""
    UninstallString = "`"$(Join-Path $instDir 'uninstall.exe')`""
    NoModify        = 1
    NoRepair        = 1
  }
  foreach ($name in $want.Keys) {
    $got = $k.PSObject.Properties[$name]
    $gotValue = if ($null -eq $got) { '(none)' } else { "$($got.Value)" }
    if ($null -eq $got -or $gotValue -ne "$($want[$name])") { Fail "$uninstKey $name is [$gotValue], want [$($want[$name])]" }
  }
  if (-not $k.PSObject.Properties['DisplayVersion'] -or -not $k.DisplayVersion) { Fail "$uninstKey has no DisplayVersion" }
  if (-not $k.PSObject.Properties['EstimatedSize']) { Fail "$uninstKey has no EstimatedSize" }
  if ((Get-Default 'HKCU:\Software\scriobh\Scriobh') -ne $instDir) { Fail 'HKCU\Software\scriobh\Scriobh does not name the install folder' }
  $open = "`"$app`" `"%1`""
  if ((Get-Default 'HKCU:\Software\Classes\scriobh\shell\open\command') -ne $open) { Fail 'the scriobh: scheme does not open the app' }
  if ($null -eq (Get-Item -LiteralPath 'HKCU:\Software\Classes\scriobh').GetValue('URL Protocol')) { Fail 'scriobh: is not marked as a URL protocol' }
  foreach ($pair in @(@('.md', 'Markdown document'), @('.markdown', 'Markdown document'), @('.epub', 'EPUB book'))) {
    if ((Get-Default "HKCU:\Software\Classes\$($pair[0])") -ne $pair[1]) { Fail "$($pair[0]) is not associated with [$($pair[1])]" }
    if ((Get-Default "HKCU:\Software\Classes\$($pair[1])\shell\open\command") -ne $open) { Fail "$($pair[1]) does not open with the app" }
  }
  if (-not (Test-Path -LiteralPath $startLnk)) { Fail "no Start menu shortcut at $startLnk" }
  if (-not (Test-Path -LiteralPath $deskLnk)) { Fail "no desktop shortcut at $deskLnk" }
  Ok "installed $($k.DisplayVersion) per user into $instDir, with the uninstall key, the scheme, the associations and both shortcuts"

  # ---- 2. Start the app and see its server answer.
  $script:shellErr = Join-Path ([IO.Path]::GetTempPath()) 'scriobh-smoke-shell.err'
  $shellOut = Join-Path ([IO.Path]::GetTempPath()) 'scriobh-smoke-shell.out'
  $shell = Start-Process -FilePath $app -WorkingDirectory $instDir -PassThru -RedirectStandardError $script:shellErr -RedirectStandardOutput $shellOut
  Say "started scriobh-desktop.exe, pid $($shell.Id)"
  $portFile = Join-Path $dataDir 'desktop\port'
  $sockFile = Join-Path $dataDir 'desktop\socket'
  $script:sockPath = $null
  $script:code = 0
  $ready = Wait-Until {
    if ($shell.HasExited) { return $true }
    if (-not (Test-Path -LiteralPath $sockFile) -or -not (Test-Path -LiteralPath $portFile)) { return $false }
    $script:sockPath = (Get-Content -LiteralPath $sockFile -TotalCount 1).Trim()
    try { $script:code = Invoke-SocketGet $script:sockPath '/healthz' } catch { $script:code = 0 }
    return ($script:code -eq 200)
  } $StartTimeoutSeconds
  if ($shell.HasExited) { Fail "the app exited by itself with $($shell.ExitCode) before its server answered" }
  if (-not $ready) { Fail "after $StartTimeoutSeconds s GET /healthz over the socket [$script:sockPath] answered [$script:code], not 200" }
  $port = [int]((Get-Content -LiteralPath $portFile -TotalCount 1).Trim())
  Ok "GET /healthz over the server's socket $script:sockPath answered 200"

  $servers = @(Get-Procs 'scriobh-desktop-server.exe')
  if ($servers.Count -ne 1) { Fail "$($servers.Count) server processes are running, want 1" }
  $srv = $servers[0]
  if ($srv.ExecutablePath -ne $server) { Fail "the server running is $($srv.ExecutablePath), not $server" }
  if ($srv.ParentProcessId -ne $shell.Id) { Fail "the server's parent is pid $($srv.ParentProcessId), not the app ($($shell.Id))" }
  Ok "the server (pid $($srv.ProcessId)) is the installed one, started by the app"

  $listen = @(Get-NetTCPConnection -State Listen -OwningProcess $srv.ProcessId -ErrorAction SilentlyContinue)
  $where = @($listen | ForEach-Object { "$($_.LocalAddress):$($_.LocalPort)" } | Sort-Object -Unique)
  if (($where -join ' ') -ne "127.0.0.1:$port") { Fail "the server listens on [$($where -join ' ')], want only 127.0.0.1:$port" }
  $plain = Invoke-WebRequest -Uri "http://127.0.0.1:$port/healthz" -NoProxy -SkipHttpErrorCheck -TimeoutSec 5 -UseBasicParsing
  if ($plain.StatusCode -ne 404) { Fail "a plain GET /healthz on the window's port answered $($plain.StatusCode), want 404 (only the launch token's holder is served there)" }
  Ok "the server listens on 127.0.0.1:$port only, and the port refuses a request without the launch cookie (404)"

  # The window, and the webview in it: a visible window of Wails' class, and WebView2's browser process under the app.
  $script:main = $null
  $seen = Wait-Until {
    if ($shell.HasExited) { return $true }
    $script:main = @([SmokeWindows]::Of($shell.Id) | Where-Object { $_.Visible -and $_.Class -eq 'WailsWebviewWindow' }) | Select-Object -First 1
    return ($null -ne $script:main)
  } 60
  foreach ($w in [SmokeWindows]::Of($shell.Id)) { Say "window 0x$('{0:x}' -f $w.Handle.ToInt64()) class [$($w.Class)] title [$($w.Title)] visible $($w.Visible)" }
  if ($shell.HasExited) { Fail "the app exited by itself with $($shell.ExitCode) while its window was awaited" }
  if (-not $seen -or $null -eq $script:main) { Fail 'after 60 s the app shows no visible window of class WailsWebviewWindow' }
  $wv = @(Get-CimInstance Win32_Process -Filter "Name = 'msedgewebview2.exe' AND ParentProcessId = $($shell.Id)" -ErrorAction SilentlyContinue)
  if ($wv.Count -lt 1) { Fail 'no WebView2 process (msedgewebview2.exe) runs under the app' }
  Ok "the app's window is open (`"$($script:main.Title)`"), with WebView2 running under the app (pid $($wv[0].ProcessId))"

  # ---- 3. Close the window as its close button does, and see both exit by themselves.
  $srvId = $srv.ProcessId
  [void][SmokeWindows]::PostMessage($script:main.Handle, 0x0010, [IntPtr]::Zero, [IntPtr]::Zero) # WM_CLOSE
  $quit = Wait-Until { $shell.HasExited -and -not (Get-Process -Id $srvId -ErrorAction SilentlyContinue) } $QuitTimeoutSeconds
  if (-not $shell.HasExited) { Fail "the app did not exit within $QuitTimeoutSeconds s of its window being closed" }
  if (-not $quit) { Fail "the server (pid $srvId) was still running $QuitTimeoutSeconds s after the window was closed" }
  if ($shell.ExitCode -ne 0) { Fail "the app exited with code $($shell.ExitCode) after its window was closed, want 0 (its standard error, below, says why)" }
  Ok 'the app (exit code 0) and its server exited by themselves after the window was closed' 

  # ---- 4. Uninstall, and nothing of the install is left.
  $p = Start-Process -FilePath (Join-Path $instDir 'uninstall.exe') -ArgumentList '/S' -Wait -PassThru
  if ($p.ExitCode -ne 0) { Fail "the uninstaller exited with $($p.ExitCode)" }
  # The uninstaller copies itself to the temporary folder and runs from there, so the one started returns at once.
  $gone = Wait-Until { -not (Test-Path -LiteralPath $instDir) -and -not (Test-Path -LiteralPath $uninstKey) } 60
  if (-not $gone) { Fail "after 60 s the install folder or the uninstall key is still there" }
  foreach ($key in 'HKCU:\Software\Classes\scriobh', 'HKCU:\Software\Classes\Markdown document', 'HKCU:\Software\Classes\EPUB book') {
    if (Test-Path -LiteralPath $key) { Fail "$key is still there" }
  }
  foreach ($ext in '.md', '.markdown', '.epub') {
    $v = Get-Default "HKCU:\Software\Classes\$ext"
    if ("$v" -ne "$($extBefore[$ext])") { Fail "$ext points at [$v] after the uninstall, and at [$($extBefore[$ext])] before the install" }
  }
  foreach ($l in $startLnk, $deskLnk) { if (Test-Path -LiteralPath $l) { Fail "$l is still there" } }
  if (-not (Test-Path -LiteralPath $dataDir)) { Fail "the data folder $dataDir is gone: an uninstall must never touch it" }
  if (@(Get-Procs 'scriobh-desktop.exe').Count -or @(Get-Procs 'scriobh-desktop-server.exe').Count) { Fail 'a Scriobh process is still running' }
  Ok "the uninstaller removed the install folder, the key, the scheme, the associations and the shortcuts, and left the data folder"
  Show-ShellErrors
  Say 'all checks passed'
  exit 0
} catch {
  if ("$_" -notlike 'windows-smoke:*') { Write-Host "windows-smoke: FAIL: $_" }
  Write-Host '--- for the record:'
  foreach ($d in $instDir, (Join-Path $dataDir 'desktop'), $ownDir) {
    if (Test-Path -LiteralPath $d) { Write-Host "${d}:"; Get-ChildItem -LiteralPath $d -Force | Format-Table -AutoSize | Out-Host }
  }
  (@(Get-Procs 'scriobh-desktop.exe') + @(Get-Procs 'scriobh-desktop-server.exe')) | Select-Object ProcessId, ParentProcessId, Name, ExecutablePath | Out-Host
  Stop-Leftovers
  Show-ShellErrors
  # Who this is (an elevated administrator's files are owned by the Administrators group), who owns the data folder, and
  # what the installed server says when it is started on its own (8 s, a data folder of its own): the shell does not show
  # the server's output, so this is what tells "the server stopped, and why" apart from "the shell did not start it".
  try {
    $id = [Security.Principal.WindowsIdentity]::GetCurrent()
    $elevated = ([Security.Principal.WindowsPrincipal]$id).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)
    Write-Host "user $($id.Name), elevated administrator: $elevated"
    foreach ($d in $dataDir, (Join-Path $dataDir 'desktop')) { if (Test-Path -LiteralPath $d) { Write-Host "owner of ${d}: $((Get-Acl -LiteralPath $d).Owner)" } }
    if (Test-Path -LiteralPath $server) {
      Write-Host '--- the installed server on its own (8 s, a data folder of its own):'
      $alone = Join-Path ([IO.Path]::GetTempPath()) "scriobh-alone-$PID"
      New-Item -ItemType Directory -Force -Path $alone | Out-Null
      $env:SCRIOBH_DESKTOP = '1'; $env:SCRIOBH_LISTEN = '127.0.0.1:0'; $env:SCRIOBH_DATA_DIR = $alone; $env:SCRIOBH_LAUNCH_TOKEN = 'b' * 64
      $out = Join-Path $alone 'out.txt'; $err = Join-Path $alone 'err.txt'
      $p = Start-Process -FilePath $server -PassThru -NoNewWindow -RedirectStandardOutput $out -RedirectStandardError $err
      if (-not $p.WaitForExit(8000)) { Write-Host '(still running after 8 s: it started)'; Stop-Process -Id $p.Id -Force -ErrorAction SilentlyContinue; Start-Sleep -Seconds 1 }
      else { Write-Host "(it exited by itself with $($p.ExitCode))" }
      foreach ($f in $out, $err) { if (Test-Path -LiteralPath $f) { Get-Content -LiteralPath $f -TotalCount 30 | ForEach-Object { Write-Host "  $_" } } }
    }
  } catch { Write-Host "(the record above is incomplete: $_)" }
  exit 1
}
