// Optional smoke test for the static export and a disposable Docker test DB.
// Invoked by test-db.sh after make setup-browser.
import assert from "node:assert/strict";
import { calendarScenario, watchStatistics } from "./statistics-browser.mjs";
import { practiceScenario } from "./practice-browser.mjs";
import { execFileSync, spawn } from "node:child_process";
import { once } from "node:events";
import {
  cpSync,
  existsSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  renameSync,
  rmSync,
  symlinkSync,
  writeFileSync,
} from "node:fs";
import { createServer } from "node:http";
import { createRequire } from "node:module";
import { tmpdir } from "node:os";
import { basename, extname, join, resolve } from "node:path";
import { setTimeout as delay } from "node:timers/promises";

process.env.PLAYWRIGHT_BROWSERS_PATH = "0";
const { chromium } = createRequire(import.meta.url)("../../tests/browser/node_modules/playwright");
const project = process.argv[2];
assert.match(project, /^leadbass-pg(17|18)-[a-f0-9]{10}$/);
const origin = "http://127.0.0.1:43817";
const api = "http://127.0.0.1:43818/api/v1";
const authKey = "sb-127-auth-token";
const dir = mkdtempSync(join(tmpdir(), "leadbass-progress-"));
const work = join(dir, "frontend");
const shared = join(dir, "browser");
const localEnv = { PATH: process.env.PATH, HOME: process.env.HOME, TMPDIR: tmpdir() };

function staticServer() {
  const types = {
    ".html": "text/html",
    ".css": "text/css",
    ".js": "text/javascript",
    ".txt": "text/plain",
    ".svg": "image/svg+xml",
  };
  return createServer((req, res) => {
    const path = new URL(req.url, origin).pathname
      .replaceAll("%24", "$")
      .replaceAll("%5B", "[")
      .replaceAll("%5D", "]");
    const file = join(work, "out", path, path.endsWith("/") ? "index.html" : "");
    try {
      const data = readFileSync(file);
      res.writeHead(200, {
        "Content-Type": types[extname(file)]
          ? types[extname(file)] + "; charset=utf-8"
          : "application/octet-stream",
      });
      res.end(data);
    } catch {
      res.writeHead(404).end();
    }
  });
}

async function scenario(browser, sessions) {
  const context = await browser.newContext({ timezoneId: "Asia/Tokyo", viewport: { width: 1100, height: 820 } });
  const page = await context.newPage();
  page.on("pageerror", (e) => console.log("BROWSER page error", e.name));
  page.setDefaultTimeout(8000);
  let requests = 0;
  const puts = [];
  let fail = false;
  let rejectToken = false;
  let refreshes = 0;
  let failRead = false;
  let hold;
  let release;
  await context.route("**/*", async (route) => {
    const url = route.request().url();
    if (url.startsWith(origin + "/")) return route.continue();
    if (url === "http://127.0.0.1:43819/auth/v1/token?grant_type=refresh_token") {
      refreshes++;
      return route.fulfill({
        status: 200,
        headers: { "Access-Control-Allow-Origin": origin },
        json: {
          user: { id: sessions[0].id, role: "authenticated", app_metadata: {}, user_metadata: {} },
          access_token: sessions[0].token,
          refresh_token: "test-refresh",
          token_type: "bearer",
          expires_in: 3600,
        },
      });
    }
    if (!url.startsWith(api + "/")) return route.abort();
    if (url.includes("/lesson-progress")) {
      requests++;
      if (route.request().method() === "PUT" && rejectToken) {
        rejectToken = false;
        return route.continue({
          headers: { ...route.request().headers(), authorization: "Bearer invalid" },
        });
      }
      if (
        (route.request().method() === "PUT" && fail) ||
        (route.request().method() === "GET" && failRead)
      ) {
        fail = false;
        failRead = false;
        return route.fulfill({
          status: 503,
          json: { error: "service_unavailable" },
          headers: { "Access-Control-Allow-Origin": origin },
        });
      }
      if (route.request().method() === "GET" && hold) {
        const respond = hold;
        hold = null;
        const response = await route.fetch();
        respond();
        await new Promise((done) => {
          release = done;
        });
        await route.fulfill({ response }).catch(() => {});
        return;
      }
    }
    return route.continue();
  });
  page.on("response", (r) => {
    if (r.request().method() === "PUT") puts.push(r.status());
  });
  const row = (id) => page.locator(`.lesson-row[href="/lessons/${id}/"]`);
  const visible = (text) => page.getByText(text, { exact: true }).first().waitFor();
  async function switchAccount(identity) {
    const session = identity && {
      user: { id: identity.id, role: "authenticated", app_metadata: {}, user_metadata: {} },
      access_token: identity.token,
      refresh_token: "test",
      token_type: "bearer",
      expires_in: 3600,
      expires_at: Math.floor(Date.now() / 1000) + 3600,
    };
    await page.evaluate(
      ({ key, session }) => {
        if (session) localStorage.setItem(key, JSON.stringify(session));
        else localStorage.removeItem(key);
        const channel = new BroadcastChannel(key);
        channel.postMessage({ event: session ? "SIGNED_IN" : "SIGNED_OUT", session });
        channel.close();
      },
      { key: authKey, session },
    );
  }
  async function finish() {
    const button = page.locator(".reading-controls button.primary");
    await button.waitFor();
    for (let i = 0; i < 20; i++) {
      if ((await button.innerText()).includes("レッスンを完了")) {
        await button.press("Enter");
        await page.locator(".completion-panel").waitFor();
        return;
      }
      await button.click();
    }
    throw new Error("missing completion step");
  }
  const storage = () =>
    page.evaluate(async () => ({
      local: { ...localStorage },
      session: { ...sessionStorage },
      db: await indexedDB.databases(),
      cookie: document.cookie,
    }));
  const stats = await watchStatistics({ page, sessions, origin, api, switchAccount, visible });
  await page.goto(origin + "/");
  await visible("Google でログイン");
  await page.evaluate(() => localStorage.setItem("leadbass-progress-v1", "unchanged"));
  const before = await storage();
  await stats.firstLogin();
  assert.deepEqual(await storage(), before);
  await page.goto(origin + "/lessons/");
  await visible("Google でログイン");
  await row(1).click();
  await finish();
  assert.equal(requests, 0);
  assert.deepEqual(await storage(), before);
  console.log("BROWSER guest completed without storage or progress requests");
  await page.locator(".back-link").click();
  await row(1).waitFor();
  failRead = true;
  await switchAccount(sessions[0]);
  await visible("再取得");
  assert.equal(await page.locator(".lesson-state").count(), 0);
  await page.getByRole("button", { name: "再取得" }).click();
  await visible("未完了");
  assert.equal(await page.locator(".lesson-state.complete").count(), 0);
  assert.equal(puts.length, 0);
  await row(1).click();
  await finish();
  await visible("学習記録を保存しました。");
  assert.deepEqual(puts, [201]);
  await page.locator(".back-link").click();
  await row(1).getByText("完了済み").waitFor();
  await stats.home(10, []);
  await page.goto(origin + "/lessons/");
  await page.reload();
  await row(1).getByText("完了済み").waitFor();
  await row(1).click();
  rejectToken = true;
  await finish();
  await visible("学習記録を保存しました。");
  assert.deepEqual(puts, [201, 401, 200]);
  assert.equal(refreshes, 1);
  console.log("BROWSER persisted, restored on reload, refreshed once and replayed");
  await page.locator(".back-link").click();
  await stats.home(10, []);
  await page.goto(origin + "/lessons/");
  await row(8).click();
  fail = true;
  await finish();
  await page.getByText("保存結果を確認できませんでした", { exact: false }).waitFor();
  await page.getByRole("button", { name: "もう一度保存" }).click();
  await visible("学習記録を保存しました。");
  assert.deepEqual(puts, [201, 401, 200, 503, 201]);
  console.log("BROWSER simulated 503 and saved on manual retry");
  const paused = new Promise((resolve) => {
    hold = resolve;
  });
  await page.locator(".back-link").click();
  await Promise.race([
    paused,
    delay(8000).then(() => {
      throw new Error("GET did not start");
    }),
  ]);
  await switchAccount(sessions[1]);
  await visible("未完了");
  release();
  await page.waitForTimeout(150);
  assert.equal(await page.locator(".lesson-state.complete").count(), 0);
  await switchAccount(null);
  await visible("Google でログイン");
  await row(1).click();
  await page.locator(".reading-controls").waitFor();
  await switchAccount(sessions[0]);
  await visible("最初から始め直す");
  await finish();
  assert.equal(puts.length, 5);
  await page.locator(".back-link").click();
  await row(8).getByText("完了済み").waitFor();
  assert.equal(await page.locator(".lesson-state.complete").count(), 2);
  console.log("BROWSER late A response, B isolation, guest start and A re-login verified");
  await practiceScenario({page, sessions, origin, api, switchAccount, visible, storage, stats});
  assert.equal(refreshes, 2);
  await stats.failures();
  assert.equal(refreshes, 4);
  assert.equal(puts.length, 5);
  await context.close();
  await calendarScenario({ browser, identity: sessions[2], origin, api, authKey });
}

const server = staticServer();
// Docker's internal network has no published ports. Relay only these HTTP
// requests to the test container's loopback. Pass headers via stdin.
const container = project + "-browser";
const relay = createServer(async (req, res) => {
  if (
    !["GET", "PUT", "POST", "OPTIONS"].includes(req.method) ||
    !/^\/api\/v1\/(health|users\/me|lesson-progress(\/\d+)?|statistics\/(summary|practice-time)\?[A-Za-z0-9&=_%+-]+|practice-sessions(\/[a-f0-9-]+|\?[A-Za-z0-9&=_%-]+)?)$/.test(req.url)
  ) {
    res.writeHead(404).end();
    return;
  }
  let body = "";
  for await (const chunk of req) {
    body += chunk;
    if (body.length > 1024) return res.writeHead(413).end();
  }
  if (body && !body.startsWith("{")) return res.writeHead(400).end();
  const args = [
    "exec",
    "-i",
    container,
    "curl",
    "-si",
    "--max-time",
    "10",
    "-X",
    req.method,
    "-H",
    "@-",
    "http://127.0.0.1:8081" + req.url,
  ];
  if (body) args.push("--data-binary", body);
  const curl = spawn("docker", args, { env: localEnv });
  const exit = once(curl, "exit");
  const allowed = [
    "authorization",
    "origin",
    "content-type",
    "accept",
    "access-control-request-headers",
    "access-control-request-method",
  ];
  curl.stdin.end(
    allowed
      .filter((h) => req.headers[h])
      .map((h) => h + ": " + req.headers[h])
      .join("\n") + "\n",
  );
  let raw = "";
  for await (const chunk of curl.stdout) raw += chunk;
  if ((await exit)[0] !== 0 || !raw.includes("\r\n\r\n")) {
    res.writeHead(502).end();
    return;
  }
  const [head, data] = raw.split("\r\n\r\n");
  const [status, ...headers] = head.split("\r\n");
  for (const header of headers) {
    const i = header.indexOf(":");
    res.setHeader(header.slice(0, i), header.slice(i + 1).trim());
  }
  res.writeHead(Number(status.split(" ")[1])).end(data);
});
let browser, exit;
try {
  mkdirSync(shared, { mode: 0o700 });
  cpSync("frontend", work, {
    recursive: true,
    filter: (file) => !/^(node_modules|\.next|out|\.env.*|.*\.tsbuildinfo)$/.test(basename(file)),
  });
  symlinkSync(resolve("frontend/node_modules"), join(work, "node_modules"), "dir");
  execFileSync("npm", ["run", "build"], {
    cwd: work,
    stdio: "inherit",
    env: {
      ...localEnv,
      NEXT_TELEMETRY_DISABLED: "1",
      NEXT_PUBLIC_API_BASE_URL: api,
      NEXT_PUBLIC_SUPABASE_URL: "http://127.0.0.1:43819",
      NEXT_PUBLIC_SUPABASE_PUBLISHABLE_KEY: "sb_publishable_browser_test",
    },
  });
  server.listen(43817, "127.0.0.1");
  await once(server, "listening");
  relay.listen(43818, "127.0.0.1");
  await once(relay, "listening");
  const proc = spawn(
    "docker",
    [
      "compose",
      "--env-file",
      "/dev/null",
      "-p",
      project,
      "-f",
      "compose.yaml",
      "-f",
      "compose.test.yaml",
      "run",
      "--rm",
      "-T",
      "--no-deps",
      "--name",
      container,
      "-v",
      shared + ":/browser",
      "--entrypoint",
      "go",
      "integration",
      "test",
      "-tags=integration,browser",
      "-count=1",
      "-run",
      "^TestProgressBrowser$",
      "./internal/database",
    ],
    { stdio: "inherit" },
  );
  exit = once(proc, "exit");
  for (let i = 0; !existsSync(join(shared, "sessions")); i++) {
    if (proc.exitCode !== null || i > 300) throw new Error("test API failed to start");
    await delay(100);
  }
  const sessions = JSON.parse(readFileSync(join(shared, "sessions"), "utf8"));
  const health = await fetch(api + "/health");
  assert.equal(health.status, 200);
  browser = await chromium.launch({ env: localEnv });
  await scenario(browser, sessions);
  writeFileSync(join(shared, "done"), "passed");
  renameSync(join(shared, "done"), join(shared, "result"));
  assert.equal((await exit)[0], 0);
  console.log("BROWSER PostgreSQL rows verified");
} finally {
  if (exit && !existsSync(join(shared, "result"))) {
    writeFileSync(join(shared, "result"), "failed");
    await exit;
  }
  await browser?.close();
  server.close();
  relay.close();
  rmSync(dir, { recursive: true, force: true });
}
