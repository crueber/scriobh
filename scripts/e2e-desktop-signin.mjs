#!/usr/bin/env node
// e2e-desktop-signin: a desktop instance's sign-in through an organisation's provider, in a real browser
// (docs/plans/DESKTOP-IPC.md, "An external provider: a port only during a browser sign-in"). The development issuer,
// run on its own (cmd/scriobh-dev-idp), stands in for the provider. Two browser contexts play the two parts:
//
//   the window   a context that holds the launch cookie, as the shell's window does. A link to another port of
//                127.0.0.1 is not loaded in it: the shell refuses that navigation and offers the address to the system
//                browser, so here the window's context answers it with 204 (no navigation) and the script notes it.
//   the browser  a fresh context with no cookie at all: the person's web browser, opened at the address the window
//                offered. It signs in at the provider and comes back to the sign-in listener, never to the window's port.
//
// The window then shows who signed in and takes the session only on "Continue as …".
//
// It runs on a development build, which counts the port check's refusals: the window's whole session, proof, switch
// and sign-in included, must have none. The browser must be sent no cookie.
//
// The window's contexts run the service worker, as the shell's window does.
//
// Run: node scripts/e2e-desktop-signin.mjs [--shots <dir>]
import { spawn, spawnSync } from "node:child_process";
import { createInterface } from "node:readline";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { createKit, eq, ok } from "./e2e-kit.mjs";
import { desktopEnv, launchToken, startServer } from "./harness.mjs";

const token = launchToken();
const secretKey = "e2e-desktop-signin-key-0123456789abcdef";
const kit = await createKit("e2e-desktop-signin", { tags: "", env: { ...desktopEnv(token), SCRIOBH_SECRET_KEY: secretKey } });
kit.deadline(240000);
kit.origins = [];
const shots = process.argv.includes("--shots") ? process.argv[process.argv.indexOf("--shots") + 1] : "";

// The stand-in provider, on a port of its own; it accepts any loopback redirect address ending in /auth/oidc/callback.
const idpBin = join(kit.tmp, "scriobh-dev-idp");
const built = spawnSync("go", ["build", "-o", idpBin, "./cmd/scriobh-dev-idp"], { cwd: fileURLToPath(new URL("..", import.meta.url)), encoding: "utf8" });
if (built.status !== 0) throw new Error(`go build ./cmd/scriobh-dev-idp failed:\n${built.stdout}${built.stderr}`);
const clientSecret = "e2e-corp-client-secret-0123456789";
const idp = spawn(idpBin, ["-listen", "127.0.0.1:0", "-client-id", "scriobh-at-corp", "-client-secret", clientSecret], { stdio: ["ignore", "pipe", "pipe"] });
const issuer = await new Promise((res, rej) => {
  const t = setTimeout(() => rej(new Error("the stand-in provider printed no ISSUER")), 15000);
  createInterface({ input: idp.stdout }).on("line", (l) => { const m = /^ISSUER (\S+)/.exec(l); if (m) { clearTimeout(t); res(m[1]); } });
});
kit.origins.push(new URL(issuer).origin);

const refusalsIn = (log) => log.split("\n").filter((l) => l.includes("the port check refused a request"));
const sideways = (page) => page.evaluate(() => document.documentElement.scrollWidth > document.documentElement.clientWidth + 1);

// A window: its context answers a navigation to another port of 127.0.0.1 as the shell does (it is not loaded there)
// and keeps the address it was asked to offer.
const offered = [];
async function newWindow() {
  // The service worker on, as in the shell's window: its requests must get past the port check too.
  const ctx = await kit.newContext({ serviceWorkers: "allow", viewport: { width: 1280, height: 800 } });
  await ctx.route((u) => u.hostname === "127.0.0.1" && u.port !== new URL(kit.base()).port, async (route) => {
    if (route.request().isNavigationRequest()) offered.push(route.request().url());
    await route.fulfill({ status: 204, body: "" });
  });
  const page = await ctx.newPage();
  kit.watch(page, "window");
  kit.main = page;
  return { ctx, page };
}
// The start address the page shows; its origin is the sign-in listener's, which this run started.
async function shownStart(page) {
  const href = await page.getAttribute("#dx-open", "href");
  kit.origins.push(new URL(href).origin);
  return href;
}
let { ctx: win, page: wp } = await newWindow();

// The person's browser at an offered address: signs in at the provider as who; returns the page it ends on and its context.
async function inBrowser(start, who) {
  const ctx = await kit.newContext({ viewport: { width: 1024, height: 700 } });
  const bp = await ctx.newPage();
  kit.watch(bp, "browser");
  await bp.goto(start, { waitUntil: "load" });
  ok(bp.url().startsWith(issuer + "/authorize"), "the start address goes on to the provider: " + bp.url());
  const q = new URL(bp.url()).searchParams;
  eq(q.get("redirect_uri"), `http://${new URL(start).host}/auth/oidc/callback`, "the redirect address is the sign-in listener's callback");
  eq(q.get("code_challenge_method"), "S256", "PKCE");
  await Promise.all([bp.waitForURL((u) => u.host === new URL(start).host, { timeout: 15000 }), bp.getByRole("button", { name: `Sign in as ${who}` }).click()]);
  await bp.waitForLoadState("load");
  return { bp, ctx };
}

let switched = false;

await kit.test("first run, and the provider is entered", async () => {
  await wp.goto(`${kit.base()}/desktop/start?t=${token}`, { waitUntil: "load" });
  await wp.fill("#dp-name", "Ada Local");
  await Promise.all([wp.waitForURL(kit.base() + "/"), wp.keyboard.press("Enter")]);
  ok(await wp.locator("body.signed-in").count(), "the window is signed in as the local profile");
  const r = await kit.api(win, "PUT", "/api/v1/desktop/idp", { issuer, client_id: "scriobh-at-corp", client_secret: clientSecret });
  eq(r.status, 200, "desktop.idp.set from the window");
});

await kit.test("the provider is proved in the browser (change 26); the window shows who", async () => {
  await wp.goto(kit.base() + "/desktop/identity", { waitUntil: "load" });
  await wp.locator("#di-switch #dx-continue").click();
  await wp.waitForSelector("#dx-open");
  ok(await wp.locator("#dx-status[hx-trigger]").count(), "the identity page polls while the browser signs in");
  const shown = await shownStart(wp);
  const before = offered.length;
  await wp.locator("#dx-open").click();
  await kit.waitFor(() => offered.length > before, "the window to offer the start address");
  const start = offered[offered.length - 1];
  ok(/^http:\/\/127\.0\.0\.1:\d+\/desktop\/identity\/verify\?ticket=[A-Za-z0-9_-]+$/.test(start), "the offered address is the proof's start address: " + start);
  eq(start, shown, "the address offered is the one the page shows");
  ok(new URL(start).port !== new URL(kit.base()).port, "the sign-in listener is not the window's port");
  const { bp, ctx } = await inBrowser(start, "writer@dev.scriobh");
  ok((await bp.textContent("h1")).includes("Go back to Scríobh"), "the browser is told to go back");
  eq((await ctx.cookies()).length, 0, "cookies the browser was given");
  eq(await bp.locator('link[rel="stylesheet"], script, img').count(), 0, "the listener's page loads nothing");
  await ctx.close();
  await wp.waitForURL((u) => u.pathname === "/desktop/identity" && u.search.includes("verified=1"), { timeout: 15000 });
  ok((await wp.textContent("#di-verified")).includes("writer@dev.scriobh"), "the window shows who was proved");
  if (shots) await wp.screenshot({ path: join(shots, "desktop-identity-proved-1280.png"), fullPage: true, caret: "initial" }); // a hidden caret would leave an empty style attribute on each field
});

await kit.test("the switch, and a restart on the provider", async () => {
  await wp.fill("#di-confirm", issuer);
  await Promise.all([wp.waitForURL(/\/desktop\/identity/), wp.locator("#di-confirm").press("Enter")]);
  ok(await wp.locator("#di-pending").count(), "the switch waits for the restart");
  const first = refusalsIn(kit.srv.log);
  for (const l of first.slice(0, 10)) console.log("    " + l);
  eq(first.length, 0, "requests of the window the port check refused before the switch");
  // The window is closed with the application; the next launch opens a new one (whose session this one held is not
  // carried over, so it starts signed out, as after a sign-out or an expired session).
  await win.close();
  await kit.srv.stop();
  const t2 = launchToken();
  kit.srv = await startServer(kit.bin, kit.dataDir, { ...desktopEnv(t2), SCRIOBH_SECRET_KEY: secretKey });
  ({ ctx: win, page: wp } = await newWindow());
  await wp.goto(`${kit.base()}/desktop/start?t=${t2}`, { waitUntil: "load" });
  eq(new URL(wp.url()).pathname, "/desktop/signin", "a signed-out window on an external provider is offered the browser sign-in");
  await kit.waitFor(() => wp.evaluate(async () => { const r = await navigator.serviceWorker.ready; return r.active && r.active.state === "activated"; }), "the service worker to be active", 15000);
  await wp.reload({ waitUntil: "load" });
  switched = true;
});

await kit.test("\"Continue in your browser\": the browser signs in, the window is handed its session", async () => {
  ok(switched, "control");
  ok((await wp.textContent("h1")).includes("Sign in with your browser"), "the page's heading");
  ok(!(await wp.locator("body.signed-in").count()), "the window is signed out");
  await wp.setViewportSize({ width: 390, height: 800 });
  ok(!(await sideways(wp)), "the page scrolls sideways at 390 px");
  if (shots) await wp.screenshot({ path: join(shots, "desktop-external-390.png"), fullPage: true, caret: "initial" }); // a hidden caret would leave an empty style attribute on each field
  await wp.setViewportSize({ width: 1280, height: 800 });
  // The keyboard alone: the button is reached and pressed with the keyboard.
  await wp.locator("#dx-continue").focus();
  await Promise.all([wp.waitForSelector("#dx-open"), wp.keyboard.press("Enter")]);
  ok(await wp.locator('#dx-status[data-phase="waiting"][hx-get="/desktop/signin/status"]').count(), "the window waits and polls");
  if (shots) await wp.screenshot({ path: join(shots, "desktop-external-waiting-1280.png"), fullPage: true, caret: "initial" }); // a hidden caret would leave an empty style attribute on each field
  const shown = await shownStart(wp);
  const before = offered.length;
  await wp.locator("#dx-open").focus();
  await wp.keyboard.press("Enter");
  await kit.waitFor(() => offered.length > before, "the window to offer the start address");
  const start = offered[offered.length - 1];
  ok(/^http:\/\/127\.0\.0\.1:\d+\/desktop\/signin\/start\?ticket=[A-Za-z0-9_-]+$/.test(start), "the offered address is the sign-in's start address: " + start);
  eq(start, shown, "the address offered is the one the page shows");
  const { bp, ctx } = await inBrowser(start, "writer@dev.scriobh");
  ok((await bp.textContent("h1")).includes("Signed in. Go back to Scríobh."), "the browser is told to go back");
  eq((await ctx.cookies()).length, 0, "cookies the browser was given");
  // The listener closed with the sign-in.
  const again = await ctx.request.get(start).then((x) => x.status(), () => "closed");
  eq(again, "closed", "the sign-in listener after the sign-in");
  // The window, polling, shows who signed in at the provider and waits for "Continue as …" (a sign-in finished by
  // someone else is never taken unseen); pressed with the keyboard, it lands in the library as the account that moved.
  await wp.waitForSelector("#dx-continue-as", { timeout: 15000 });
  ok((await wp.textContent("#dx-done")).includes("writer@dev.scriobh"), "the window shows who signed in");
  ok(!(await wp.locator("#dx-status[hx-trigger]").count()), "the window stops polling once the sign-in is done");
  if (shots) await wp.screenshot({ path: join(shots, "desktop-external-continue-1280.png"), fullPage: true, caret: "initial" }); // a hidden caret would leave an empty style attribute on each field
  await wp.locator("#dx-continue-as").focus();
  await Promise.all([wp.waitForURL(kit.base() + "/", { timeout: 15000 }), wp.keyboard.press("Enter")]);
  ok(await wp.locator("body.signed-in").count(), "the window is signed in");
  eq((await kit.api(win, "GET", "/api/v1/projects")).status, 200, "the window's session");
  const lines = refusalsIn(kit.srv.log);
  console.log(`  the port check's refusals in the window's session after the switch: ${lines.length}`);
  for (const l of lines.slice(0, 10)) console.log("    " + l);
  eq(lines.length, 0, "requests of the window the port check refused");
  // The browser has nothing on the window's port: no session, and the port check's answer (counted, on purpose).
  eq((await ctx.request.get(kit.base() + "/")).status(), 404, "the window's port from the browser");
  await kit.waitFor(() => refusalsIn(kit.srv.log).length === 1, "the browser's request to be the one refusal");
  await ctx.close();
});

idp.kill("SIGTERM");
await kit.finish("e2e-desktop-signin");
