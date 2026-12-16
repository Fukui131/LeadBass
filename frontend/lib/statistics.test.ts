import assert from "node:assert/strict";
import { test } from "node:test";
import { APIError, createAPI } from "./api/client.ts";
import { isPracticeTime, isSummary, type PracticeTime, type Summary } from "./api/statistics.ts";
import { createProgressStore } from "./lesson-progress.ts";
import { practiceSaves } from "./practice-records.ts";
import { homePeriod, statisticsDisplay, statisticsStore, untilTomorrow } from "./statistics.ts";

const now = new Date("2024-02-29T15:00:00Z");
const query = homePeriod(now, "Asia/Tokyo");
const empty: Summary = {
  timezone: query.timezone, total_seconds: 0, session_count: 0, today_seconds: 0,
  week_seconds: 0, month_seconds: 0, streak_days: 0, completed_lessons: 0,
  active_lessons: 10, completion_percent: 0,
};

const report: PracticeTime = {
  ...query,
  buckets: ["02-24","02-25","02-26","02-27","02-28","02-29","03-01"].map((day, i, days) => ({
    from: "2024-" + day, to: "2024-" + (days[i+1] ?? "03-02"), duration_seconds: 0, session_count: 0,
  })),
  by_menu: [],
};

function account(userID = "a") {
  const c = new AbortController();
  return { userID, signal: c.signal, abort: () => c.abort() };
}

test("local calendar and date labels use leap days, not UTC instants", () => {
  assert.equal(query.to, "2024-03-02");
  assert.equal(homePeriod(now, "UTC").to, "2024-03-01");
  assert.equal(homePeriod(now, "").timezone, "Asia/Tokyo");
  assert.equal(homePeriod(new Date("2025-01-01T00:00:00Z"), "UTC").from, "2024-12-26");
  assert.equal(untilTomorrow(now, query), 86400100);
  const zero = statisticsDisplay(empty, report);
  assert.equal(zero.empty, true);
  assert.equal(zero.today, "0分0秒");
  assert.deepEqual(zero.days[5], { day: "2024-02-29", label: "2/29", duration: "0分0秒", seconds: 0 });
  const view = statisticsDisplay({ ...empty, total_seconds: 9001, session_count: 3,
    streak_days: 2, active_lessons: 11, completed_lessons: 3, completion_percent: 27.3 }, report);
  assert.deepEqual(view.metrics.map((m) => m[1]), ["2時間30分1秒","3回","2日","27.3%"]);
  assert.equal(view.empty,false);
});

test("validate required properties, percentages, buckets, totals, filters and clipped weeks", () => {
  assert.ok(isSummary(empty, query.timezone));
  assert.ok(isPracticeTime(report, query));
  for (const bad of [{ total_seconds: -1 }, { active_lessons: 0.5 }, { completion_percent: 1 },
    { timezone: "UTC" }, { user_id: "a" }, { week_seconds: undefined }, { session_count: 1 }])
    assert.equal(isSummary({ ...empty, ...bad }, query.timezone), false);
  for (const bad of [{ buckets: [] }, { by_menu: null }, { buckets: [null] }, { from: "2024-02-30" },
    { by_menu: [{ practice_menu_id: "x", duration_seconds: 1, session_count: 1 }] },
    { buckets: report.buckets.toReversed() }, { unit: "month" }])
    assert.equal(isPracticeTime({ ...report, ...bad }, query), false);
  const q = { ...query, unit: "week" as const };
  const week = { ...report, ...q, buckets: [
    { ...report.buckets[0], to: "2024-02-26" },
    { ...report.buckets[2], to: q.to, duration_seconds: 7, session_count: 1 },
  ], by_menu: [{ practice_menu_id: "walk", duration_seconds: 7, session_count: 1 }] };
  assert.ok(isPracticeTime(week, q));
  assert.equal(isPracticeTime(week, { ...q, practice_menu_id: "first" }), false);
});

test("statistics use one authenticated retry, reject malformed JSON data and stop on logout", async (t) => {
  const access = account();
  let refresh = 0;
  const auth = {
    async getSession() {
      return { data: { session: { user: { id: "a" }, access_token: "test" + refresh } }, error: null };
    },
    async refreshSession() { refresh++; return this.getSession(); },
  };
  const api = createAPI("https://example.test/api/v1", () => auth);
  let mode = "success";
  let calls = 0;
  t.mock.method(globalThis, "fetch", async (url: string, init: RequestInit) => {
    const target = new URL(url);
    assert.equal(target.searchParams.get("timezone"), query.timezone);
    assert.equal(init.cache, "no-store");
    assert.equal(new Headers(init.headers).get("Authorization"), "Bearer test" + refresh);
    calls++;
    if (mode === "logout") access.abort();
    if (!refresh || mode === "401" || mode === "logout") return new Response(null, { status: 401 });
    if (mode === "malformed") return Response.json({});
    if (target.pathname.endsWith("/summary")) return Response.json(empty);
    assert.deepEqual(Object.fromEntries(target.searchParams), query);
    return Response.json(report);
  });
  assert.deepEqual(await api.getStatisticsSummary(access, query.timezone), empty);
  assert.equal(refresh, 1);
  assert.deepEqual(await api.getPracticeTime(access, query), report);
  mode = "malformed";
  await assert.rejects(api.getPracticeTime(access, query), APIError);
  await assert.rejects(api.getStatisticsSummary(access, query.timezone), APIError);
  mode = "401";
  calls = 0;
  await assert.rejects(api.getStatisticsSummary(access, query.timezone), APIError);
  assert.equal(calls, 2);
  mode = "logout";
  await assert.rejects(api.getPracticeTime(access, query));
  assert.equal(calls, 3);
  assert.equal(refresh, 2);
});

test("home deduplicates reads and discards older dates, saves, errors and authentication generations", async () => {
  const pending: { done: (s: Summary) => void; fail: () => void; signal?: AbortSignal }[] = [];
  const api = {
    getStatisticsSummary(_a: unknown, _z: string, signal?: AbortSignal) {
      return new Promise<Summary>((done, fail) => pending.push({ done, fail, signal }));
    },
    async getPracticeTime() { return report; },
  };
  const a = account();
  await statisticsStore(null, api).load(query, "0");
  assert.equal(pending.length, 0);
  const store = statisticsStore(a, api);
  const old = store.load(query, "0");
  await store.load(query, "0");
  assert.equal(store.snapshot().status, "loading");
  assert.equal(pending.length, 1);
  const late = store.load(query, "1");
  assert.equal(pending[0].signal?.aborted, true);
  const latest = store.load(homePeriod(now, "UTC"), "1");
  assert.equal(store.snapshot().status, "refreshing");
  pending[2].done({ ...empty, timezone: "UTC" });
  await latest;
  const current = store.snapshot();
  assert.equal(current.status, "ready");
  pending[0].done(empty);
  pending[1].fail();
  await Promise.all([old,late]);
  assert.equal(store.snapshot(), current);
  const fail = store.load(query, "2");
  pending[3].fail();
  await fail;
  assert.equal(store.snapshot().status, "error");
  const retry = store.load(query, "2", true);
  a.abort();
  for (const id of ["b","a"]) {
    const next = statisticsStore(account(id),api);
    const loaded = next.load(query,"0");
    pending.at(-1)!.done(empty);
    await loaded;
    assert.equal(next.snapshot().status,"ready");
  }
  pending[4].done(empty);
  await retry;
  await store.load(query,"3",true);
  assert.equal(pending.length,7);
  assert.equal(store.snapshot().status,"idle");
});

test("only committed saves invalidate statistics, including replay, never conflict or rejection", async () => {
  const access = account();
  let fail = true;
  const progress = createProgressStore(access, {
    async getLessonProgress() { return []; },
    async completeLesson(id) {
      if (fail) throw new APIError("bad", 400);
      return { lesson_id: id, completed_at: now.toISOString() };
    },
  });
  const practice = practiceSaves(access, async (payload) => {
    if (fail) throw new APIError("conflict", 409);
    return { ...payload, created_at: now.toISOString() };
  });
  const payload = { id: "one", started_at: now.toISOString(), ended_at: new Date(+now+1000).toISOString(),
    practice_menu_id: "first", duration_seconds: 1, status: "completed" as const, bpm: 60 };
  let reads = 0;
  const store = statisticsStore(access, {
    async getStatisticsSummary() { reads++; return empty; },
    async getPracticeTime() { return report; },
  });
  const load = () => store.load(query, progress.snapshot().revision + "/" + practice.snapshot().revision);
  await load();
  await progress.save(1);
  await practice.save(payload);
  await load();
  assert.equal(reads,1);
  fail = false;
  await progress.save(1);
  await load();
  await progress.save(1);
  await load();
  await practice.save({ ...payload, id: "two" });
  await load();
  assert.equal(reads,4);
});
