import assert from "node:assert/strict";
import { randomUUID } from "node:crypto";

function timeLabel(n) {
  return Math.floor(n / 60) + "分" + (n % 60) + "秒";
}

async function checkLayout(page) {
  assert.ok(await page.locator(".home-statistics").evaluate((panel) => {
    const rect = panel.getBoundingClientRect();
    return rect.left >= 0 && rect.right <= innerWidth &&
      [panel, ...panel.querySelectorAll("dd,li")].every((el) => el.scrollWidth <= el.clientWidth + 1);
  }));
}

export async function watchStatistics({ page, sessions, origin, api, switchAccount, visible }) {
  let reads = 0;
  let summaries = 0;
  let writes = 0;
  let mode = "";
  let held;
  let release;
  const endpoint = api + "/statistics/";
  const panel = page.locator(".home-statistics");
  const metrics = page.locator(".stat-metrics dd");
  const daily = page.locator(".stat-days li");
  const wait = () => panel.waitFor();
  const guest = async () => {
    await visible("Google でログイン");
    await panel.waitFor({ state: "detached" });
  };
  page.on("request", (request) => {
    if (request.url().startsWith(api) && ["POST", "PUT"].includes(request.method())) writes++;
  });
  await page.route(endpoint + "**", async (route) => {
    const req = route.request();
    reads++;
    if (!req.url().startsWith(endpoint + "summary?")) return route.continue();
    summaries++;
    if (mode === "offline") return route.abort("failed");
    if (mode === "401" || mode === "always401") {
      if (mode === "401") mode = "";
      return route.continue({ headers: { ...req.headers(), authorization: "Bearer invalid" } });
    }
    if (mode === "hold" || mode === "late401") {
      const invalid = mode === "late401";
      mode = "";
      const response = await route.fetch(invalid ?
        { headers: { ...req.headers(), authorization: "Bearer invalid" } } : {});
      assert.equal(response.status(), invalid ? 401 : 200);
      held();
      await new Promise((done) => { release = done; });
      return route.fulfill({ response }).catch(() => {});
    }
    return route.continue();
  });

  async function home(percent, records) {
    const count = reads;
    await page.goto(origin + "/");
    await wait();
    assert.equal(reads, count + 2);
    const sum = records.reduce((n, r) => n + r.duration_seconds, 0);
    const dates = new Map();
    for (const r of records) {
      const day = new Date(Date.parse(r.started_at) + 9 * 3600000).toISOString().slice(0,10);
      dates.set(day, (dates.get(day) ?? 0) + r.duration_seconds);
    }
    assert.deepEqual(await metrics.allTextContents(), [
      timeLabel(sum), records.length + "回", dates.size + "日", percent + "%",
    ]);
    assert.equal(await daily.count(), 7);
    const today = await daily.last().locator("time").getAttribute("datetime");
    assert.equal(await page.locator(".stat-heading small").textContent(), "今日 " + timeLabel(dates.get(today) ?? 0));
    for (const row of await daily.all()) {
      const day = await row.locator("time").getAttribute("datetime");
      assert.equal(await row.locator("span").textContent(), timeLabel(dates.get(day) ?? 0));
    }
    await checkLayout(page);
    console.log("BROWSER statistics", percent + "%", records.length, "records", sum, "seconds");
  }

  async function firstLogin() {
    assert.equal(reads, 0);
    await switchAccount(sessions[1]);
    await wait();
    await visible("まだ学習・練習の記録はありません。");
    assert.deepEqual(await metrics.allTextContents(), ["0分0秒", "0回", "0日", "0%"]);
    assert.deepEqual(await daily.locator("span").allTextContents(), Array(7).fill("0分0秒"));
    assert.equal(reads, 2);
    await switchAccount(null);
    await guest();
    console.log("BROWSER guest no statistics, new account zero-filled, logged out");
  }

  async function failures() {
    const saved = writes;
    const retry = page.getByRole("button", { name: "再取得", exact: true });
    mode = "offline";
    await page.goto(origin + "/");
    await retry.waitFor();
    assert.equal(await panel.count(), 0);
    const prior = summaries;
    mode = "401";
    await retry.click();
    await wait();
    assert.equal(summaries, prior + 2);
    assert.equal(await metrics.nth(1).textContent(), "24回");
    mode = "always401";
    await page.reload();
    await retry.waitFor();
    assert.equal(summaries, prior + 4);
    assert.equal(await panel.count(), 0);
    await page.locator(".hero a").waitFor();
    for (const delayed of ["hold", "late401"]) {
      mode = delayed;
      const started = new Promise((resolve) => { held = resolve; });
      if (delayed === "hold") await retry.click();
      else await switchAccount(sessions[0]);
      await Promise.race([started, page.waitForTimeout(8000).then(() => { throw Error("no held statistics"); })]);
      await switchAccount(null);
      await guest();
      await switchAccount(sessions[1]);
      await wait();
      const count = summaries;
      release();
      await page.waitForTimeout(200);
      assert.equal(summaries, count);
      assert.deepEqual(await metrics.allTextContents(), ["0分0秒", "0回", "0日", "0%"]);
      await switchAccount(null);
      await guest();
    }
    assert.equal(writes, saved);
    console.log("BROWSER offline, retry, 401 then 200, 401 twice, late 200/401 isolated, no resave");
  }
  return { firstLogin, home, failures, reads: () => reads };
}

export async function calendarScenario({ browser, identity, origin, api, authKey }) {
  for (const [at, seconds] of [["2024-02-29T14:59:59.999Z", 9], ["2024-02-29T15:00:00.000Z", 5]]) {
    const response = await fetch(api + "/practice-sessions", {
      method: "POST",
      headers: { Authorization: "Bearer " + identity.token, "Content-Type": "application/json" },
      body: JSON.stringify({
        id: randomUUID(), practice_menu_id: "walk", bpm: 90, status: "completed",
        duration_seconds: seconds, started_at: at, ended_at: "2024-02-29T15:00:20Z",
      }),
    });
    assert.equal(response.status, 201);
    await response.arrayBuffer();
  }
  for (const [timezoneId, expected, streak] of [
    ["Asia/Tokyo", ["0分9秒", "0分5秒"], "2日"],
    ["America/New_York", ["0分14秒", "0分0秒"], "1日"],
  ]) {
    const context = await browser.newContext({ timezoneId, viewport: { width: 375, height: 810 } });
    const page = await context.newPage();
    page.setDefaultTimeout(8000);
    await page.clock.setFixedTime(new Date("2024-03-01T12:00:00Z"));
    await context.route("**/*", (route) => {
      const url = route.request().url();
      return url.startsWith(origin + "/") || url.startsWith(api + "/") ? route.continue() : route.abort();
    });
    await page.addInitScript(({ authKey, identity }) => {
      localStorage.setItem(authKey, JSON.stringify({
        user: { id: identity.id, role: "authenticated", app_metadata: {}, user_metadata: {} },
        access_token: identity.token, refresh_token: "test", token_type: "bearer",
        expires_in: 3600, expires_at: Math.floor(Date.now() / 1000) + 3600,
      }));
    }, { authKey, identity });
    await page.goto(origin + "/");
    await page.locator(".home-statistics").waitFor();
    assert.equal(await page.locator(".stat-heading span").textContent(), timezoneId);
    assert.equal(await page.locator(".stat-metrics dd").nth(2).textContent(), streak);
    assert.deepEqual((await page.locator(".stat-days time").allTextContents()).slice(-2), ["2/29", "3/1"]);
    assert.deepEqual((await page.locator(".stat-days li span").allTextContents()).slice(-2), expected);
    await checkLayout(page);
    await context.close();
    console.log("BROWSER mobile calendar", timezoneId, expected, streak);
  }
}
