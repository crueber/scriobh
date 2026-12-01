# Desktop IPC: the app over the shell's own scheme, the server on a Unix socket (branch `spike/desktop-ipc`)

The idea: one server, one op registry, two transports. The web version keeps its TCP port. In the desktop apps the server, still a child of the shell, listens only on an owner-only Unix socket. The window loads the app from the shell's own scheme (`wails://localhost` on macOS and Linux, `http://wails.localhost` on Windows), and the shell's asset middleware passes each request over the socket to the server. The CLI and MCP would use the same socket.

**Result on macOS: disproved as designed.** A page on `wails://localhost` gets no cookies at all, and no redirect is followed: not for navigations, a native form post answered with a 303, `fetch` or `XMLHttpRequest`. The app signs in through OIDC with cookies and answers almost every form with a 303, so it cannot run on this origin unchanged. The brief's stop rule applied, so phase 2 (the prototype on the real server) was not started. Nothing in the server, the shell's `app` package or the build changed.

Run on macOS 26.6.2 (25G83), Apple silicon, Wails v3.1.0 with patches 0001 to 0006, 2026-11-30.

## How it was tested

- **`desktop/shell/cmd/ipcprobe`** is a development probe, not the shell. It opens one Wails window on `wails://localhost/`. Its asset middleware answers `/wails/*` with 403, refuses any host but `localhost`, and strips Wails' `X-Wails-*` headers. Everything else goes through `httputil.ReverseProxy` (with `FlushInterval: -1`) to a throwaway HTTP server on a Unix socket: mode 0600, in a 0700 folder. With `--direct`, the middleware serves the same handler itself, with no socket.
- **The page** runs under the app's own CSP (`script-src 'self'`, `connect-src 'self'`). It runs a fixed sequence and reports each answer as a GET query, so a request body that went missing cannot hide a report. The server records every request with its `Cookie`, `Origin`, `Referer`, `Sec-Fetch-*`, `Content-Type` and `Host`.
- **`desktop/shell/scripts/ipcprobe.sh <scratch dir>`** builds the probe and runs it four times. It prints PASS or FAIL against what the design needs, and INFO for observations.
  - Launch 1: through the socket, with fresh website data.
  - Launch 2: the same again, reusing launch 1's data.
  - Launch 3: `--direct`, to tell the engine's behaviour from the proxy's.
  - Launch 4: through the socket, with the network lock off.
  - The network lock's proxy points at a loopback listener the script owns, with nothing excluded, so every connection WebKit attempts is counted.
- **Final run:** 106 passed, 53 failed. The failures are the same in all four launches. They are listed below; none is a broken test.
- **`cmd/ipcprobe/csrf_test.go`** replays the request headers WebKit sent through the server's own checks (item 7).

## Results, item by item

"Seen" means observed in the four launches, identically in each unless the item says otherwise. "Inferred" means reasoned from source or headers, not run.

| # | Question | Result | Evidence |
| --- | --- | --- | --- |
| 1 | Streaming through the scheme handler | **Pass** | The server sent five events 300 ms apart. `EventSource` saw them at 302, 604, 904, 1206 and 1507 ms; the server-to-page lag was 0 to 2 ms. A `fetch` body reader got five separate chunks at the same spacing. Same through the socket and direct. |
| 2 | Disconnect cancels the server's request | **Pass** | The handler's `r.Context()` ended, on the server behind the socket, at these times: an aborted `fetch` at 601 ms (aborted at 600 ms); `EventSource.close()` at 999 to 1003 ms (closed at 1000 ms); leaving the page with an open `EventSource`, a streaming `fetch` and a pending `fetch` at 1500 to 1509 ms for all three (the navigation was at 1500 ms). Nothing kept streaming. |
| 3 | Cookies | **Fail** | No cookie was ever stored or sent; 57 requests per launch, none with a `Cookie` header. Seven single `Set-Cookie` responses were tried: plain, HttpOnly, SameSite=Lax, SameSite=Strict, `Path=/auth`, `Max-Age` (persistent) and `Expires`. One was a `Set-Cookie` on the document's own response. `document.cookie = "c_js=1; path=/"` read back empty straight away. Launch 2 got no persistent cookie from launch 1. Identical through the socket, direct and without the lock, so it is WebKit's handling of the scheme, not the proxy, Wails' header flattening (one `Set-Cookie` per response was enough to fail) or the lock. Patch 0007, which would join several `Set-Cookie` values, was therefore not written. |
| 4 | Redirects | **Fail** | `fetch` of a 301, 302, 303 or 307 resolved with that status, `redirected=false`, and the `Location` header readable by the script. `XMLHttpRequest` got the 302 itself. A navigation to a 302 that leads to a 303 stopped at the first hop. The title went empty, the window's address stayed on the 302's URL (read with `window.URL()` from the shell), and the server saw only the first hop. A native urlencoded form post answered with a 303 (the app's usual answer to a form) reached the server. The window then stayed on the post's URL, and the target was never requested. |
| 5 | Request bodies | **Mostly pass; one fail** | Intact: `fetch` with a urlencoded string (200 kB), `URLSearchParams`, JSON, `FormData` with a 5 MB file, a 5 MB `Blob` and a 1 MB `ArrayBuffer`; a keepalive `fetch`; `XMLHttpRequest` urlencoded and with a 5 MB `FormData`; a native urlencoded form post (200 kB); a native multipart form post with text fields only. A 5 MB round trip took 33 to 63 ms in the page. The binary-body cases pass only because Wails injects a script into every page that replaces `fetch` and `XMLHttpRequest` and sends binary bodies as base64 text (`darwin_body_fetch_shim.js`; its marker was present in every launch). Its comment says WebKit gives a scheme handler no body at all for binary bodies; that was read in source and not tested without the shim. **Lost:** a native multipart form post with a file (3 MB, put into the file input through `DataTransfer`) reached the server with an empty body (`Content-Length` 0, `multipart: NextPart: EOF`). `sendBeacon` throws `TypeError: Beacons can only be sent over HTTP(S)`. |
| 6 | Downloads | **Fail for attachments; blob works** | A link to a `Content-Disposition: attachment` response: the request reached the server, but the shell's download hook never fired and nothing was saved. A `blob:` link with `download` started a download and saved 14 bytes. The link with `download` to an attachment sent no request at all, so that case is undetermined (it came 1.5 s after the first attachment click). |
| 7 | Origin and CSRF headers | **Seen; the server would accept them, see below** | `fetch` and XHR: no `Origin` and no `Sec-Fetch-*`; `fetch` sends `Referer: wails://localhost/...`, XHR sends none. Native form posts: `Origin: wails://localhost`, no `Sec-Fetch-*`, no `Referer`. Navigations and `EventSource`: none of these headers. The server saw `Host: localhost`, as the proxy sets it. No `X-Wails-*` header reached the server. |
| 8 | Secure context and storage | **Mostly pass** | `isSecureContext` is true; `crypto.subtle.digest` and `crypto.randomUUID` work. `localStorage` and IndexedDB written in launch 1 were read back in launch 2. Cache Storage, `BroadcastChannel` and a dedicated `Worker` work. `serviceWorker.register()` rejects ("must be called with a script URL whose protocol is either HTTP or HTTPS") and returns a promise; it does not throw. `web/static/js/pwa.js` catches that rejection, so it fails soft (inferred from its source; the real `pwa.js` was not run). `clipboard.writeText` with no user gesture worked in one ad hoc launch and in one launch of the first scripted run, and was refused (`NotAllowedError`) in every other launch; undetermined, with no cause found. |
| 9 | Wails runtime on the same origin | **Pass, with the middleware as the only wall** | The page still has `window._wails` (`flags`, `invoke`, `environment`), `window.wails` and the native bridge. `fetch` and `POST` of `/wails/runtime`, `/wails/runtime.js` and `/wails/transport.js` were all answered 403 by the shell's middleware, and `import("/wails/runtime.js")` failed. `wails.Events`, `Browser` and `Window` are absent. No event reached the app. `wails:event:emit` was refused (AllowSimpleEventEmit is off). `wails:runtime:ready` was accepted once, as in the spike. This matters more here than in the port build: there, the page's CSP blocked `wails:` requests; on this origin `connect-src 'self'` allows them, and only the middleware refuses them. |
| 10 | Network lock and sockets | **Partly** | The proxy lock with nothing excluded applies (`proxyConfigurations`, macOS 14 and later). Three separate facts: (a) lsof, sampled every 0.5 s on the probe and its three WebKit processes, saw no TCP or UDP socket, listening or not, in any launch. That is enough to show nothing listens, not that nothing connects. (b) The counting listener got exactly one SOCKS5 connection per clicked outside link (3 clicks, 3 connections, first bytes `05 01 00`), on loopback, about 13 ms after the click. That is WebKit's pre-connection to the link's host, sent through the lock as designed. (c) So "WebKit opens zero sockets" is false; "WebKit opens nothing off this computer" held. `fetch("http://127.0.0.1:9/")` and `fetch("http://wails.localhost/")` failed with no connection, which is consistent with mixed-content blocking from a secure origin (inferred). |
| 11 | Navigation lock | **Partly seen** | A clicked `https://example.com` link was refused by an own-origin policy (scheme `wails`, host `localhost`, no user, no port). A script navigation to `http://127.0.0.1:9/` left no refusal note and no connection, so its outcome was not determined. `fetch("wails://other/")` and `wails://localhost:1/` failed without ever reaching the middleware's host check, so that check was not exercised. |

### Item 7: would the server accept these requests?

The checks were replayed with the captured headers and `Host: localhost` (`TestTheServersChecksOnWhatWebKitSendsFromTheScheme`).
- `http.CrossOriginProtection` (`internal/server/middleware.go`) passes all four shapes. `fetch` and XHR carry neither `Sec-Fetch-Site` nor `Origin`, which the check treats as "not a browser". The form post's `Origin` host equals `Host`.
- `desktopidp.OwnNavigation` passes all four, given base `wails://localhost`.
- `desktopidp.HostAllowed` refuses `localhost`: it is written for a loopback IP with a port, and would need changing.
- So the server accepts these requests because WebKit sends no `Origin` or `Sec-Fetch-Site`, not because it recognises them as the app's own. Any process running as the same user can connect to an owner-only socket, and the design puts the CLI and MCP on it too; those clients use API keys, not cookies. On a TCP port, where a browser can reach it, it would not be safe.

## Why there is no clean fix (macOS)

From the macOS SDK's public WebKit headers (Command Line Tools SDK on this Mac):

- **`WKURLSchemeTask`** has `didReceiveResponse:`, `didReceiveData:`, `didFinish` and `didFailWithError:`, and nothing for redirects. A 3xx handed to `didReceiveResponse:` is the final response, as seen.
- **The only public cookie API is `WKHTTPCookieStore`** (`getAllCookies`, `setCookie`, `deleteCookie`, a policy and an observer). The app writes to it, not the page.
  - Using it to carry the session is the workaround the brief rules out: the shell holding the session makes it part of sign-in, against invariants 1 and 6.
  - It would not help anyway. WebKit sent no cookie and kept no `document.cookie` on this scheme, so it would have to be the shell that adds a `Cookie` header in the proxy.
- So this SDK on macOS 26.6 has no public API for redirects or cookies on a custom scheme. "Impossible" is not claimed.

Candidate routes, **none tried**, each against a rule or with unknown behaviour. Routes 1 and 2 are from memory and were not checked on this system:

1. **Private WebKit SPI.** `-[WKURLSchemeTask _willPerformRedirection:newRequest:completionHandler:]` (WKURLSchemeTaskPrivate) could give real redirects. It does nothing for cookies, and private API can change in any macOS release.
2. **Swizzling `+[WKWebView handlesURLScheme:]`.** This could register the scheme handler for `https` (e.g. `https://scriobh.invalid`), so the page has an https origin and WebKit's cookie storage might accept `document.cookie`. Whether WebKit applies `Set-Cookie` from a scheme handler's response is unknown, redirects would still need route 1, and a new patch would have to change Wails' `setURLSchemeHandler:forURLScheme:@"wails"`.
3. **A cookie jar in the shell, or the proxy following redirects.** Ruled out by the brief (invariants 1 and 6). It also loses the address bar's update and the cookies set mid-chain, both of which the sign-in needs.
4. **Server auth without cookies.** For example, a bearer token held in page storage and sent on every `fetch`. Navigations and native form posts cannot carry a header, OIDC's state and nonce cookies would need replacing, and every 303 after a form post would have to become something else. That changes the auth design and much of the web layer, and the web version would then differ from the desktop one.

## Other platforms: read in source, not run

- **Windows** (WebView2, `http://wails.localhost`, `WebResourceRequested`):
  - The origin is an `http` URL, so cookies and redirects may behave differently from macOS. Not run, unknown.
  - `responsewriter_windows.go` buffers the whole response and does not implement `http.Flusher`, so SSE, the live updates (`web/static/js/live.js`, a streaming `fetch`) and streamed AI replies would arrive only when the response ends, which for a live stream is never.
  - It joins repeated headers into one `AppendHeader(k, strings.Join(v, ","))`, which breaks several `Set-Cookie` values whose `Expires` date has a comma.
  - Wails' own runtime chunks its request bodies "to work around WebView2's ~2MB limit on request body content delivery" (`transport_http.go`), so app uploads above about 2 MB through the scheme are at risk.
- **Linux** (WebKitGTK, `wails://localhost`, `webkit_web_context_register_uri_scheme`): the same engine family as macOS, so the same cookie and redirect behaviour is likely. Inferred, not run.
- **Live updates on Windows** were not prototyped. They matter only for a design that serves the app through the scheme, and on macOS that design fails on items 3 and 4 first. With the port kept, WebView2 talks to the server over plain HTTP and streams as it does today.

## What this leaves for the owner to decide

1. **The desktop window's transport.** Recommended default: keep the loopback TCP port for the window, as today. On macOS the page needs a real `http` origin for its cookies and redirects, and that means a socket WebKit can connect to. What protects that port today stays: the launch token, the proof on `/healthz`, the launch cookie, the Host check and the cross-origin check. The alternatives are routes 1, 2 and 4 above. Route 4 is the only one within the invariants, and it is a rewrite of auth and form handling.
2. **A Unix socket for the CLI and MCP only.** Optional, and independent of 1. The server could also listen on an owner-only socket in desktop mode, for `scriobh-cli` and MCP clients on the same computer, while the window keeps the port.
   - Today the CLI takes an `http(s)` base URL and an API key (`internal/cli/client.go`; `isLoopback` only relaxes the plain-http warning), and `/mcp` is Streamable HTTP for outside clients (FEATURES F-303, F-753, F-787).
   - So a socket would be an additional way in, not a replacement. It would need a new CLI flag or URL form (`make skill` and the CLI snapshot).
   - Recommended default: not now. It removes no port while the window needs one.
3. **The external identity provider's browser sign-in** (`/desktop/identity/verify?ticket=`, the fixed-port setting) and the updater's `OfferOutside(address)`.
   - Neither changes if decision 1 keeps the port: the browser sign-in still reaches the server's port.
   - `OfferOutside` opens an outside https page and uses the port only to tell the app's own addresses from outside ones (`outside.Prepare` → `nav.Decide`).
   - The options weighed for a port-less design only matter if decision 1 goes another way: a `scriobh://` deep-link callback (RFC 8252 private-use scheme), a short-lived loopback listener only during a browser sign-in, or no external providers on desktop.
   - Recommended default: no change.

## Unverified

- Windows and Linux: nothing here was run on either.
- Any macOS but 26.6.2. The probe was a development build, not a bundled, signed app.
- The real server on the scheme. Phase 2 was not started, so these were not done: the server's socket mode, the issuer dialing the socket, the upgrade from a port-build data folder, the CLI and MCP over a socket, and the harness changes (`scripts/e2e-desktop.mjs`, `make desktop-smoke`, `desktop/shell/scripts/smoke.sh`, `desktop/scripts/launch-check.sh`). None was needed for the finding.
- A file picked from disk in a native multipart form (only an in-memory `File` set through `DataTransfer` was tried). So "the cover upload, a native multipart form, would lose its file" is inferred.
- The real `pwa.js` on this origin, and why `clipboard.writeText` was sometimes allowed.
- The middleware's refusal of other hosts. WebKit stopped those requests before they reached it.

## The design the owner chose (2026-11-30)

The owner's answer to the three questions above: **lock the port down to the window, and use IPC for everything else.** For an external provider, a **loopback port opens only while a browser sign-in is under way**. This is the contract for the build. Code that disagrees with it is wrong until this section is changed.

### The window's port

- In desktop mode, and in no other, the server keeps one loopback TCP listener for the shell's window: `127.0.0.1`, an ephemeral port, and the port bound last time tried first (as now).
- **Only a holder of the launch token gets past it.** Every request on that listener is answered as an unknown address (404, the same body) unless it falls under one of these:
  - `GET /desktop/start?t=<token>`: unchanged. The token is good once, compared in constant time, and refused cross-site. It sets the launch cookie.
  - The request carries the launch cookie for this launch.
  - `GET /healthz` with the shell's challenge (contract change 30). It proves which process holds the port before the shell sends the token there. It shows nothing without the token.
  - **Transition only, until W6 deletes it:** the Tauri shell's `save-now` and `save-status`, proved by the shell key header (change 31). The Go shell sends these over the socket instead. *(Done: W6 deleted the Tauri shell and the server no longer lets these through on the port.)*
- **The port check** (named so it isn't confused with the project passphrase gate) runs before anything else: before routing, the session middleware, and REST, MCP and static files. So an API key, a browser tab, or another program on this computer can't use the port. It gets its own sweep test, which classifies every registered route. `TestEveryRouteIsClassifiedForTheGate` belongs to the passphrase gate and is unchanged.
- **`/healthz` without a challenge** gets 404 on the port, like anything else. Plain health is asked over the socket. These scripts change accordingly: `desktop/scripts/launch-check.sh`, the Linux package job that runs it, `scripts/e2e-desktop.mjs`, `make desktop-smoke`, and `desktop/shell/scripts/smoke.sh`.
- **The window's requests that WebKit makes without credentials** would be refused. Find and list them: the web manifest (`<link rel="manifest">` is fetched without credentials by default), and any download the shell fetches itself rather than WebKit. Fix each in the page (e.g. `crossorigin="use-credentials"`) or in the shell. Don't exempt a path.
- **Counting refusals:** the server counts the port check's refusals in a development build and logs them. The Go shell smoke and `e2e-desktop` record the count for a full window session, and it must be zero.
- **The server calling itself:** today the sign-in client reaches the embedded issuer (discovery, JWKS and the token exchange) by dialling the server's own TCP address (`internal/auth/oidc.go`). Those requests carry no launch cookie. In desktop mode, that client gets an **in-process transport**: an `http.RoundTripper` that calls the issuer's handler directly, with no network at all. The issuer's URL, and so `iss` and the window's `/desktop-idp/authorize` address, stays the window's origin. `/desktop-idp/*` is **not** exempted from the port check: the window reaches `authorize` with its launch cookie, and nothing else reaches it over the network.
- **The window never takes an external provider's fixed port.** "The port bound last time first" ignores that port, which now belongs to the sign-in listener (below). An install that used an external provider with a fixed port therefore moves its window to a new port once. The page storage stored under the old origin (unsaved drafts not yet sent) stays behind. That is stated in the release notes.
- Outside desktop mode nothing changes. The web version keeps one TCP listener with every route on it.

### The socket (everything else)

- In desktop mode the server also listens on a Unix socket, `<data>/desktop/scriobh.sock`. Its folder is mode 0700 and the socket 0600. *(Stage 2 review:)* the server checks the mode after setting it and does not serve a socket whose mode did not take (a volume that ignores permissions), and it reads every connection's peer credentials (`LOCAL_PEERCRED` on macOS, `SO_PEERCRED` on Linux) and closes, before reading a byte, one whose user is not its own; on Windows the folder's access list is the protection and no credentials are read (`TestOnlyThePersonsOwnProgramsAreServed`, `TestASocketWhoseModeDidNotTakeIsNotServed`).
  - **Long data folders:** macOS limits a socket path to 104 bytes and Linux to 108. When the path is longer, the socket goes in a short folder of the person's own, named by a hash of the data folder. The path in use is always written to `<data>/desktop/socket`, so the CLI can find it.
  - **Leftover files:** a stale socket is removed before binding, but only while the server holds the data folder's single-instance lock.
- The server announces it on stdout, after `LISTEN`: `SOCKET <path>`.
- **The socket serves:**
  - the shell's control routes: `/healthz` with the challenge, `save-now` and `save-status` with the shell key;
  - REST (`/api/...`) and MCP (`/mcp`), with an API key, exactly as on the web.
- **It refuses** the HTML pages, `/desktop/start` and sign-in. On the socket nobody signs in through the window. The socket's file mode is what keeps other users out; a principal still comes only from an API key.
- **The address, the Host header and the logs:** a socket request has no remote address. Everything that reads one gets the fixed value `local`: the address bucket, the passphrase and API-key lockouts, and the request log. The CLI sends `Host: localhost`, and the server's Host check accepts exactly that on the socket and nothing else there. On the port, the Host rules are unchanged.
- **The fallback folder** for a long path is the person's own, never a shared temporary folder: `$XDG_RUNTIME_DIR` on Linux, and on macOS the per-user `confstr(_CS_DARWIN_USER_TEMP_DIR)` folder. It is created 0700, and refused unless it is owned by the person and not writable by group or others.
- **The CLI checks the socket before sending a key.** It refuses a socket that isn't owned by the person running it, or whose folder is group- or world-writable. *(Stage 2 review:)* the folder must also be owned by the person, and after connecting the CLI reads the listening program's peer credentials and sends nothing unless it is the person's own; on Windows it reads the folder's access list and refuses one that lets anyone but the person, SYSTEM and the Administrators write (compiled only, never run) (`TestTheClientWantsTheFolderToBeThePersons`, `TestTheClientWantsTheServerToBeThePersons`). A saved CLI setting that points at a desktop instance's old `http://127.0.0.1:<port>` gets a clear error naming the socket to use instead, not a bare connection refusal.
- **What a person loses on a desktop instance:** REST and MCP over HTTP from another program, and MCP clients configured with an HTTP address (FEATURES F-303, F-753, F-787). They use the socket, through `scriobh-cli` or `scriobh-cli mcp`. The web version keeps HTTP. The FEATURES lines say so.
- **Share links on a desktop instance** (F-139) open only in the app's window. They could only ever be opened on the same computer, since the port is loopback. Now an ordinary browser gets the port check's refusal too. In the window, the share page sends this origin's cookies on a desktop instance, and only there (`data-desktop`). The server ignores cookies on `/s/` either way.
- **The CLI:** `scriobh-cli` gets a way to name a socket, `unix:<path>` as the server address. With no address configured, it uses a running desktop instance's socket, found through `<data>/desktop/socket`. `scriobh-cli mcp`, the stdio bridge outside MCP clients start, uses the same client. A new flag or address form changes the CLI snapshot, so run `make skill`.
- **Windows:** Go's `unix` network on Windows 10 1803 and later, with the same code and the same path rule under `%LocalAppData%`. File modes mean nothing there: the protection is the folder's ACL, which allows only the person (and SYSTEM). The server sets that ACL explicitly rather than inheriting it. Compiled only; never run here.
- **One registry:** REST over the socket is the same handler as REST over TCP. Nothing is written twice, and invariant 3 holds.

### An external provider: a port only during a browser sign-in

**Built as stage 2** (branch `spike/desktop-ipc-signin`; contract change 33), after the port check, the socket, the shell and the CLI (stage 1) were verified. It is a new sign-in flow, so it gets an independent review before it's called done: "Stage 2 for review" below lists what to look at.

- The shell's outside-link handling must allow an `http://127.0.0.1:<sign-in port>` address to go to the browser. ~~Today `outside.Prepare` and `nav.Decide` treat loopback as the app's own.~~ (They treated only the window's exact port as the app's own and offered every other loopback address as an ordinary outside link; see "What stage 2 settled".) Change it only for the sign-in listener's exact address.
- The start ticket is tied to the window request that asked for it, through the launch cookie. The handoff address is good once, answers only a request carrying this launch's cookie, and expires with the sign-in.
- The existing rules stand: the identity coming back must match the bound account, and the profile's fixed issuer string can't be produced by an external token.

- The window can't show a provider's page, another site, so sign-in happens in the person's web browser (as now). What changes is where the browser comes back to.
- **Starting it:** on an instance that uses an external provider, the signed-out window (it has the launch cookie) shows "Continue in your browser". On request, the server:
  - binds a **second** loopback listener, on the provider's fixed port when the settings name one, otherwise on an ephemeral one;
  - has the shell open the person's browser at a one-time start address on it, which goes on to the provider. The shell's existing outside-link question asks first.
- **What the second listener answers:** the start address (a ticket, good once, for five minutes) and the provider's return address. Nothing else: no pages, no API, no static files.
- **Closing it:** it closes when the sign-in finishes, fails, or after five minutes, whichever comes first, and at most one is open at a time.
- **Handing the session to the window:**
  - The browser is shown "Signed in. Go back to Scríobh." No session is set on it, and nothing else opens there.
  - The window, which polls with its launch cookie, gets a one-time handoff address on its own port. That address sets the session cookie in the window.
- **Proving a provider** before switching to it (change 26): the same second listener and the same ticket shape. `/desktop/identity/verify?ticket=` moves there.
- **The provider's settings:** the redirect address registered with the provider is `http://127.0.0.1:<port>/auth/oidc/callback` on the second listener (the application's existing callback path; this section said `/auth/callback`). The fixed-port setting now names that port, not the window's.

### What stage 2 settled (for the owner to accept)

- **The callback path** is the existing `/auth/oidc/callback`, not `/auth/callback`: nothing registered at a provider changes.
- **Other loopback addresses are no longer offered to the system browser.** Before, the Go shell treated only the window's port as the app's and offered `localhost`, `::1` and any other port of `127.0.0.1` as ordinary outside links (the plan's "loopback is the app's own" was wrong about this). Now nothing on this computer goes to the browser but the sign-in start address, on the port the server names. A link in a manuscript to a local development server is therefore refused in the window and not offered. The smoke's localhost step expects that now (not run: the screen was locked). The Tauri shell, until W6, still offers them.
- **How the shell learns the port:** it asks the server, `GET /desktop/signin-port` over the socket with the shell key, before the question and again after the yes. A page cannot answer for the server, and a response header is not visible to the navigation policy. No stdout line was added.
- **The window's part takes two presses and the shell's question:** *Continue in your browser* (a form, which opens the listener), then the start address as a link, which the shell offers. A redirect straight from the form to the start address would save a press, but it cannot work: the application's policy has `form-action 'self'`, and WebKit stops a form's redirect to another origin before the shell's navigation policy is asked (the smoke's section 3 observes it: the shell is never asked and the page stays). Changing that policy is not on the table, so the link stays.
- **"Continue as …"** (stage 2 review): a finished sign-in is not taken on its own; the window shows who signed in at the provider and the person presses "Continue as …" (a POST with a token tied to the launch cookie).
- **Asking again replaces** the sign-in under way (its listener is closed first), so a browser tab closed half way costs nothing; there is still at most one.
- **The window polls with htmx** (`hx-trigger="every 2s"` on the part of the page that shows the sign-in, `HX-Redirect` to the handoff); a page without script gets the handoff as a link on a reload. No new script.
- **State, nonce and verifier live in the server's memory** with the sign-in (`auth.OIDC.BeginFlow`/`CompleteFlow`, which share the cookie flow's checks), because the listener never sets a cookie. The window's old prove-in-the-window path and its ticket cookie are gone; `GET /desktop/identity/verify` exists only on the listener.
- **"The identity must match the bound account"** is read as the existing rule: the account is found by issuer and subject (`Users.SignIn`), so the moved identity gets the moved account; another identity at the provider is another account by its groups (as `TestDesktopSwitchToAnExternalProviderAndBack` always had it), never the moved one; an identity carrying the address of an account bound to someone else is refused with nothing changed. Restricting an external instance to the one moved identity would be a new rule, not built.
- **The fixed port is kept from the window** also before a switch (when a provider with a port is stored), since the proof uses the listener too.
- **The listener's pages are plain HTML** with nothing loaded: it serves no stylesheet, by design. The template lint allows one off-origin link, the start address on `127.0.0.1`, as an `<a href>` only.

### Stage 2 for review

Every new address, listener, ticket and cookie, what each checks, and the test that pins it. Code: `internal/server/desktop_signin.go`; the shell's `nav/nav.go`, `outside/outside.go`, `launch/loopback.go` (`SignInPort`) and `app/window.go` (`maybeOfferSignIn`).

| What | Where | Checks | Pinned by |
| --- | --- | --- | --- |
| `POST /desktop/signin` | window's port | the port check (launch cookie); external provider only, else 404; signed in goes to `/`; the form token `FormToken("signin")` tied to the launch cookie; the application's cross-origin check on POST; a fixed port held elsewhere is 409 with words, an unreachable provider 502, nothing opened | `TestDesktopSignInRoutesAreTheWindowsOnly`, `TestDesktopSignInUsesTheFixedPortAndSaysWhenItIsTaken`, `TestDesktopRecoveryFromTheCommandLine` |
| `POST /ui/desktop/identity/ticket` (the proof) | window's port | `uiRoute` (session, session form token), administrator, embedded issuer, this launch's cookie; the candidate provider's discovery first | `TestDesktopProveTheProviderFromAWebBrowser`, `TestDesktopSwitchCannotLockTheAdministratorOut` |
| The sign-in listener | `127.0.0.1:<fixed or any>` | bound only by the two requests above; one sign-in at a time (a new one replaces the old on the same listener); the sign-in ends on done, on failure and at `signinTTL` (5 min); the listener closes after done, and after a failure or the deadline is held for `signinHold` (10 min) answering both start addresses and the callback with 410 "This sign-in is over", taken over by a new sign-in without letting the port go; closed when the server stops; keep-alive off; `Connection: close` | `TestDesktopSignInListenerOpensOnRequestAndAnswersOnlyItsTwoAddresses`, `TestDesktopSignInListenerClosesOnEveryEnding`, `TestDesktopSignInIsOneAtATimeAndTicketsAreGoodOnce` |
| Its Host check | listener | exactly `127.0.0.1:<its port>`, else 421 | `TestDesktopSignInListenerOpensOnRequestAndAnswersOnlyItsTwoAddresses` |
| Everything else on it | listener | the port check's fixed 404, every route of the application and junk paths and other methods (the window's launch cookie sent along changes nothing) | the same test's sweep |
| The ticket | `GET /desktop/signin/start?ticket=` or `GET /desktop/identity/verify?ticket=` | 32 random bytes, base64url, stored as SHA-256, constant-time compare, exactly one value of at most 128 characters, the sign-in still current and unstarted and before its deadline; once; `Sec-Fetch-Site: cross-site` is the 404 and spends nothing; a wrong one spends and ends nothing; redirects (302) to the provider with PKCE S256, state, nonce and the listener's callback as `redirect_uri` | `TestDesktopSignInIsOneAtATimeAndTicketsAreGoodOnce`, `TestDesktopProveTheProviderFromAWebBrowser`, `TestDesktopSwitchCannotLockTheAdministratorOut` (cross-site), e2e-desktop-signin |
| The callback | `GET /auth/oidc/callback` on the listener | only after the ticket was used, and only with this sign-in's `state`, compared in constant time first (else the 404 and nothing ends: `TestACallbackThatIsNotThisSignInsEndsNothing`); `CompleteFlow` against the flow in memory (error parameter, state, code, PKCE verifier, ID token, nonce, redirect, expiry; never this program's own issuer strings); then `signInIdentity` (`Users.SignIn`, refusals audited) or, for a proof, admin still, verified address, administrators' group, `SealProof` and `desktop.idp.verify`; ends the sign-in either way | `TestDesktopSignInListenerClosesOnEveryEnding`, `TestAFlowKeptByTheServerIsTheSameSignIn`, `TestAFlowNeverYieldsTheIssuerStringsOfThisProgramsOwnIssuers` |
| No cookie on the browser | listener | handlers set none; `noCookies` drops any `Set-Cookie`; the `Cookie` header is deleted before anything reads it | the cookie watch in `signInThroughBrowser`/`proveInBrowser` and the tests above; e2e-desktop-signin (zero cookies) |
| `GET /desktop/signin` | window's port | the port check; external provider only; signed in goes to `/`; shows only this launch's sign-in | `TestDesktopSwitchToAnExternalProviderAndBack`, `TestDesktopSignInHandoffIsOnceForThisLaunchAndExpires` |
| `GET /desktop/signin/status` (`?kind=prove`) | window's port | the port check; the sign-in's launch digest equals this request's cookie's; for a proof a signed-in administrator who is the one who asked; reports a failure once; `no-store` | `TestDesktopSignInIsOneAtATimeAndTicketsAreGoodOnce` (another launch's), `TestDesktopSignInRoutesAreTheWindowsOnly`, `TestDesktopSignInListenerClosesOnEveryEnding` |
| The handoff | `POST /desktop/signin/handoff` ("Continue as …") | the port check; external provider; the form token `FormToken("signin-handoff")` tied to the launch cookie and the cross-origin check; launch digest; the sign-in done; one value, SHA-256, constant time; before the deadline; once (the record is dropped); then `startSession` (the callback's session code). The window shows who signed in first and does not poll on; a GET does nothing | `TestDesktopSignInHandoffIsOnceForThisLaunchAndExpires`, `TestTheWindowShowsWhoSignedInBeforeItTakesTheSession` |
| `GET /desktop/signin-port` | socket only | the socket's own checks (owner-only file, `Host: localhost`, no cookie) and the shell key; on the port it is refused (404) even with the launch cookie and the key | `TestDesktopSignInRoutesAreTheWindowsOnly`, `TestDesktopProveTheProviderFromAWebBrowser` (the port reported while open and 0 after), the shell's `TestRealServerAnswersSaveNowToTheShellsKeyAndToNothingElse` (the production binary) |
| Paths as spelled (review) | the port check, the socket's allow-list, the sign-in listener | every exception and allowed route is compared with the request's escaped path (`r.URL.EscapedPath()`), never the decoded one, so `/desktop%2Fstart`, `%2f`, `%73`, a doubled encoding are the refusal, not the application's page of an unknown address (which a session would sign) | `TestEveryRouteIsClassifiedForThePortCheck` (encoded spellings, with and without a session: exactly `Not found.`), `TestTheSocketComparesThePathAsSpelled`, the listener sweep |
| `OPTIONS *` (review) | the window's port, the socket, the sign-in listener | `DisableGeneralOptionsHandler`: it reaches the Host check and the port check (or the socket's) and is refused | `TestOptionsStarIsRefusedLikeAnythingElse` |
| A proof's settings (review) | `SealProof` | sealed for the provider's settings as they were when the proof began (`rec.x`), which its checks were made against; refused if they changed meanwhile, and `desktop.idp.verify` compares them again | `TestAProofIsForTheSettingsItWasBegunWith` |
| The shell's offer | `app/window.go` | `nav.Decide` drops every address on this computer but the app; `nav.LooksLikeSignInStart` (exact shape) then `outside.OfferSignIn`: `SignInPort` before the question, the question, `SignInPort` again after a yes, then the browser is opened in the shell's own process (package `opener`: NSWorkspace, ShellExecuteW, the D-Bus desktop portal; `xdg-open` only when no portal answers), never with the address on a command line; one question at a time | `nav` `TestNoOtherAddressOnThisComputerIsOffered`, `TestTheSignInStartAddressIsExact`; `outside` `TestOnlyTheServersSignInStartAddressIsOfferedAndOnlyWhileItIsOpen` (stub browser); `launch` `TestTheSignInPortIsAskedWithTheKeyAndReadStrictly`; `lockdown` `TestTheSystemBrowserIsOpenedOnlyAfterTheQuestionAndOnlyForWhatThePolicyOffers`, `TestAnAddressIsNeverOpenedOnACommandLine`; `opener` `TestOnlyWebAndMailAddressesAreOpenable` |
| The window never takes the fixed port | `cmd/scriobh` `desktopPrepare`/`desktopListen` | the stored provider's port is avoided in both modes | `cmd/scriobh` `TestDesktopExternalProviderFixedPort` (the production binary: on the provider, and back on the embedded issuer with the provider stored and the fixed port as the remembered one); `TestDesktopSignInUsesTheFixedPortAndSaysWhenItIsTaken` |

### What the build settled that this section left open (accepted 2026-11-30)

- **The refusal.** The port check answers every refused request with one fixed 404, `Not found.`. It doesn't use the per-path 404 page, so a refusal can't tell anything apart.
- **The Host check runs first,** before the port check: a wrong Host gets 421, as before.
- **A long path on Linux.** When the data folder is too long for a socket path and `XDG_RUNTIME_DIR` is unset, the server refuses to start and says why. It doesn't fall back to a shared temporary folder.
- **The "connect an agent" page** gives a desktop instance no web address, only the socket and `scriobh-cli`.
- **The web version changed in two harmless places.** The service worker's precache, and the manifest link (`crossorigin="use-credentials"`), now send same-origin cookies on the web too. Both fetch only static files and the pre-rendered offline page, so no personal page is cached and the server answers as before. Splitting them by mode would add a switch to the worker for no gain.
- **The command line** links `internal/desktopsock`, a standard-library-only package that holds the desktop data folder's rule. It doesn't link the server's configuration; the import boundary test says so.
- **Share links on a desktop instance:** see "What a person loses" above.

### Tests the build owes

1. **Server, port check:** every route on the window's port, without the launch cookie, answers 404 like an unknown address. Test this for a valid API key on `/api` and `/mcp`, and for a valid session cookie without the launch cookie. With the launch cookie the window works as before. `/desktop/start` and the `/healthz` challenge are unchanged.
2. **Server, socket:** the socket answers REST, MCP and the shell routes, and refuses pages, sign-in and `/desktop/start`. Check its file modes, and the long-path fallback and its `desktop/socket` record. Outside desktop mode there's no socket.
3. **Server, external sign-in:** with the development issuer standing in as the provider:
   - the second listener opens only on request, answers only its two addresses, and closes on success, failure and timeout;
   - its tickets are good once;
   - the session reaches the window only through the handoff;
   - the browser gets no session.
4. **CLI:** a `unix:` address, finding a desktop instance, and the MCP bridge over the socket.
5. **Go shell:**
   - the launch reads `SOCKET`, checks `/healthz` over the socket, still proves the port holder over TCP, and runs `save-now` and `save-status` over the socket;
   - the smoke and the lockdown test are updated and pass;
   - `launch-check`, run from outside the process, shows the server holding one TCP listener on loopback and the socket, and nothing else.
6. **Harnesses:** `scripts/e2e-desktop.mjs` and `make desktop-smoke` pass. They reach the window's port with the launch cookie, as the window does.
7. **Upgrade:** a data folder made by the current release opens with the same account and projects.

### What stays unproven here

The Windows and Linux runtime (both compiled only) and macOS other than 26.6. The external sign-in is proven only against the development issuer, not a real provider. Stage 2 in the Go shell's own window (WKWebView) is run by the smoke's section 12 (`make desktop-go-smoke`): the window's *Continue in your browser*, the link to the start address refused in the window and checked with the server, the shell's question (answered Open by a development switch, `--answer-signin`), the address the shell would open (recorded by `--record-browser`, never opened) being exactly the start address on the port the server named, a plain HTTP client signing in at the stand-in provider, the window polling and "Continue as …" handing it its session, and no refusal of the port check. The smoke's clicks are a development build's `--press`, which runs a click in the page (macOS, development build only). Not run: a real browser opened by the shell (stubbed on purpose), and the shown question.
