import assert from "node:assert/strict";
import { randomUUID } from "node:crypto";

export async function practiceScenario({
  page,
  sessions,
  origin,
  api,
  switchAccount,
  visible,
  storage,
  stats,
}) {
  const [a, b] = sessions;
  const path = api + "/practice-sessions";
  const posted = [];
  const responses = [];
  let traffic = 0;
  let mode = "";
  let notify, release;
  const button = (name) => page.getByRole("button", { name, exact: true });
  const saved = () => visible("練習記録を保存しました。");
  const rows = page.locator(".session-row");
  await page.route(path + "**", async (route) => {
    traffic++;
    const request = route.request();
    if (request.method() !== "POST") return route.continue();
    posted.push(request.postData());
    const action = mode;
    mode = "";
    if (action === "401") {
      return route.continue({ headers: { ...request.headers(), authorization: "Bearer invalid" } });
    }
    if (action === "lose" || action === "hold") {
      // Wait for a real commit before intentionally dropping/delaying delivery.
      const response = await route.fetch();
      assert.equal(response.status(), 201);
      if (action === "lose") return route.abort("failed");
      notify();
      await new Promise((done) => {
        release = done;
      });
      return route.fulfill({ response }).catch(() => {});
    }
    return route.continue();
  });
  page.on("response", (response) => {
    if (response.url() === path && response.request().method() === "POST")
      responses.push(response.status());
  });

  async function open(menu = "first") {
    await page.goto(origin + "/practice/?phrase=" + menu);
    await visible("TAB譜");
    await page.locator(".sound-toggle").click();
    const bpm = page.getByLabel("練習BPM");
    await bpm.fill("180");
    await bpm.press("Enter");
    await page.locator(".tempo-range").evaluate((el) => el.blur());
    assert.equal(await bpm.inputValue(), "180");
  }
  async function start(menu = "first") {
    await open(menu);
    await button("練習スタート").click();
    await page.locator(".player-status strong").waitFor();
  }
  async function interrupt() {
    await button("保存して終了").press("Enter");
    await page.locator(".result-summary").waitFor();
    await visible("途中終了");
  }
  async function ready() {
    await page.waitForFunction(() =>
      Array.from(document.querySelectorAll(".session-controls button")).some(
        (b) => b.textContent === "保存して終了" && !b.disabled,
      ),
    );
  }

  await switchAccount(null);
  await visible("Google でログイン");
  const before = await storage();
  const reads = stats.reads();
  await start();
  await visible("練習完了");
  await page.goto(origin + "/history/");
  await page.locator(".record-access").waitFor();
  assert.equal(traffic, 0);
  assert.equal(stats.reads(), reads);
  assert.deepEqual(await storage(), before);
  await switchAccount(a);
  await visible("まだ練習記録はありません。");
  assert.equal(posted.length, 0);
  console.log("BROWSER guest completed, no history traffic, storage changes or later upload");

  await start();
  assert.equal(await button("保存して終了").isDisabled(), true);
  await button("保存せずに中断").click();
  await button("練習スタート").click();
  await ready();
  await button("保存せずに中断").click();
  assert.equal(posted.length, 0);
  mode = "401";
  await button("練習スタート").click();
  await saved();
  assert.deepEqual(responses, [401, 201]);
  assert.equal(posted[0], posted[1]);
  const completed = JSON.parse(posted[0]);
  assert.equal(completed.status, "completed");
  assert.equal(completed.bpm, 180);
  assert.equal(completed.duration_seconds, 2);
  assert.equal(Object.keys(completed).length, 7);
  await page.locator(".result-summary a[href='/history/']").click();
  await rows.first().waitFor();
  assert.equal(await rows.count(), 1);
  console.log("BROWSER count-in cancellation, discard, completed POST 401/201, history verified");

  await stats.home(20, [completed]);
  await start("walk");
  await ready();
  await button("一時停止").click();
  await page.waitForTimeout(1250);
  await button("練習を再開").click();
  await page.waitForTimeout(150);
  await button("一時停止").click();
  mode = "lose";
  await interrupt();
  await button("同じ記録を再送").click();
  await saved();
  assert.equal(posted[2], posted[3]);
  assert.equal(responses.at(-1), 200);
  const partial = JSON.parse(posted[2]);
  assert.equal(partial.status, "interrupted");
  assert.ok(
    Date.parse(partial.ended_at) - Date.parse(partial.started_at) >
      (partial.duration_seconds + 1) * 1000,
  );
  assert.notEqual(partial.id, completed.id);
  await stats.home(20, [completed, partial]);
  assert.equal(posted.length, 4);
  console.log(
    "BROWSER first-cycle interrupted, pause excluded, committed response dropped, 200 retry",
  );

  await start();
  await switchAccount(b);
  await page.getByText("ログイン状態が変わったため", { exact: false }).first().waitFor();
  await page.locator(".session-controls button:first-child:enabled").waitFor();
  await button("途中で終了して結果を見る").press("Enter");
  await page.waitForURL("**/results/");
  assert.equal(posted.length, 4);
  await switchAccount(a);
  await start();
  await ready();
  const paused = new Promise((resolve) => {
    notify = resolve;
  });
  mode = "hold";
  await interrupt();
  await Promise.race([
    paused,
    new Promise((_, reject) => setTimeout(() => reject(new Error("POST not received")), 8000)),
  ]);
  await switchAccount(b);
  await page.locator(".result-summary").waitFor({ state: "detached" });
  release();
  await page.goto(origin + "/history/");
  await visible("まだ練習記録はありません。");
  await page.goto(origin + "/history/?id=" + completed.id);
  await visible("練習記録が見つかりません。");
  assert.equal(posted.length, 5);
  console.log("BROWSER account changed mid-practice and during POST, B empty, foreign detail 404");

  // Populate additional history via the signed, real API. Equal timestamps
  // exercise the UUID tie-breaker across the 20-row page boundary.
  const expected = new Set(posted.map((body) => JSON.parse(body).id));
  for (let i = 0; i < 21; i++) {
    const id = randomUUID();
    expected.add(id);
    const res = await fetch(path, {
      method: "POST",
      headers: { Authorization: "Bearer " + a.token, "Content-Type": "application/json" },
      body: JSON.stringify({
        id,
        practice_menu_id: "strings",
        status: "completed",
        bpm: 60,
        duration_seconds: 5,
        started_at: "2025-12-01T01:00:00.456Z",
        ended_at: "2025-12-01T01:00:05.456Z",
      }),
    });
    assert.equal(res.status, 201);
    await res.arrayBuffer();
  }
  await page.goto(origin + "/history/");
  await visible("まだ練習記録はありません。");
  await switchAccount(a);
  await button("さらに読み込む").waitFor();
  assert.equal(await rows.count(), 20);
  await button("さらに読み込む").press("Enter");
  await visible("すべての履歴を表示しました。");
  assert.equal(await rows.count(), 24);
  const ids = await rows.evaluateAll((links) =>
    links.map((l) => new URL(l.href).searchParams.get("id")),
  );
  assert.deepEqual(new Set(ids), expected);
  await page.locator(".history-controls select").selectOption("walk");
  await page.locator('.session-row[href*="' + partial.id + '"]').waitFor();
  assert.equal(await rows.count(), 1);
  await rows.first().click();
  await page.locator(".session-detail").waitFor();
  await page.reload();
  await page.locator(".session-detail").waitFor();
  await visible("途中終了");
  console.log("BROWSER history 20 + 4 unique IDs, filter, detail, reload");

  for (const menu of ["scale-round-trip", "scale-thirds"]) {
    await open(menu);
    await page.locator(".practice-fingering").waitFor();
    assert.equal(await page.locator(".note-length-options input").count(), 2);
  }
  await page.goto(origin + "/metronome/");
  await page.getByRole("button", { name: /クリック音/ }).click();
  await button("リズムをスタート").click();
  await button("ストップ").click();
  console.log("BROWSER TAB, scale fingering and metronome controls verified");
}
