import assert from "node:assert/strict";
import { test } from "node:test";
import { beginPractice, sameAccess } from "./practice-session.ts";
import { APIError, createAPI } from "./api/client.ts";
import {
  isSessionID,
  type SessionInput,
  type PracticeSession,
  type SessionPage,
} from "./api/session.ts";
import { practiceSaves, practiceHistory } from "./practice-records.ts";
import { durationText, menuName } from "./practice-display.ts";

function scope(userID = "a") {
  const ctrl = new AbortController();
  return { userID, signal: ctrl.signal, abort: () => ctrl.abort() };
}
const epoch = Date.parse("2026-01-01T23:59:55Z");
function sample(elapsed: number, now = elapsed, drift = 0) {
  return { elapsed, now, wall: epoch + now + drift };
}
function timed(ms: number, elapsed = ms) {
  const access = scope();
  const run = beginPractice("first", 60, access);
  run.observe(sample(0), true);
  run.observe(sample(2000), true);
  run.observe(sample(4000), false);
  run.observe(sample(4000, 4000 + elapsed - ms), true);
  // Model regular frames; no wall time is spent waiting.
  for (let i = 1000; i < ms; i += 1000)
    run.observe(sample(4000 + i, 4000 + elapsed - ms + i), true);
  return run.finish(sample(4000 + ms, 4000 + elapsed), "interrupted", access)!;
}
test("raw net and elapsed bounds before flooring, display remains rounded", () => {
  for (const [ms, want] of [
    [0, undefined],
    [800, undefined],
    [999, undefined],
    [1000, 1],
    [1900, 1],
    [21599900, 21599],
    [21600000, 21600],
    [21600001, undefined],
    [21600100, undefined],
  ] as const) {
    const end = timed(ms);
    assert.equal(end.payload?.duration_seconds, want);
    assert.equal(end.seconds, Math.round(ms / 1000));
  }
  assert.equal(timed(1000, 86400000).payload?.duration_seconds, 1);
  assert.equal(timed(1000, 86400001).payload, undefined);
});

test("four active beats, pauses before and after start, delayed boundary frame and score rests", () => {
  const access = scope();
  const run = beginPractice("walk", 60, access);
  run.observe(sample(0), true);
  run.observe(sample(2000), false);
  run.observe(sample(2000, 5000), true);
  run.observe(sample(3500, 6500), true);
  run.observe(sample(4100, 7100), true);
  run.observe(sample(5000, 8000), false);
  run.observe(sample(5000, 11000), true);
  run.observe(sample(6000, 12000), false);
  // Explicit end while paused includes no extra active time.
  const result = run.finish(sample(6000, 16000), "interrupted", access)!;
  const p = result.payload!;
  assert.equal(Date.parse(p.started_at), epoch + 7000);
  assert.equal(Date.parse(p.ended_at), epoch + 16000);
  assert.equal(p.duration_seconds, 2);
  assert.equal(p.bpm, 60);
  assert.equal(p.status, "interrupted");
  assert.ok(Object.isFrozen(p) && isSessionID(p.id));
  assert.notEqual(p.id, timed(2000).payload!.id);
  assert.equal(run.finish(sample(20000), "completed", access), null);
});

test("clock discontinuity, stalled transport and impossible duration block saving", () => {
  const owner = scope();
  for (const last of [
    sample(5000, 5000, 10000),
    sample(5000, 5000, -10000),
    sample(8000),
    sample(6000, 5100),
  ]) {
    const run = beginPractice("first", 60, owner);
    run.observe(sample(0), true);
    run.observe(sample(2000), true);
    run.observe(sample(4000), true);
    assert.equal(run.finish(last, "completed", owner)?.payload, undefined);
  }
});

test("guest or checking start, switch, logout and re-login never transfer a recording", () => {
  const a = scope(),
    b = scope("b"),
    again = scope();
  assert.equal(sameAccess(a, again), false);
  for (const [initial, current] of [
    [null, null],
    [null, a],
    [a, null],
    [a, b],
    [a, again],
  ] as const) {
    const run = beginPractice("first", 60, initial);
    run.observe(sample(4000), true);
    assert.equal(run.finish(sample(5000), "completed", current)?.payload, undefined);
  }
  const run = beginPractice("first", 60, a);
  run.observe(sample(4000), true);
  a.abort();
  assert.equal(run.finish(sample(5000), "completed", a)?.payload, undefined);
});

function row(): PracticeSession {
  return { ...timed(1900).payload!, created_at: "2026-01-02T00:00:10.123456Z" };
}
function gate<T>() {
  let resolve!: (v: T) => void;
  const promise = new Promise<T>((done) => {
    resolve = done;
  });
  return { promise, resolve };
}
function testAPI() {
  const auth = {
    id: "a",
    version: 0,
    async getSession() {
      return {
        data: { session: { user: { id: this.id }, access_token: "fake-" + this.version } },
        error: null,
      };
    },
    async refreshSession() {
      this.version++;
      return this.getSession();
    },
  };
  return { auth, api: createAPI("https://local.example.test/api/v1", () => auth) };
}
test("POST 401 refreshes once with identical body, replay 200 and initial 201", async (t) => {
  const { auth, api } = testAPI();
  const owner = scope(),
    input = timed(1900).payload!;
  const bodies: string[] = [];
  t.mock.method(globalThis, "fetch", async (url: string, init: RequestInit) => {
    assert.equal(init.method, "POST");
    assert.ok(url.endsWith("/practice-sessions"));
    assert.equal(new Headers(init.headers).get("authorization"), "Bearer fake-" + auth.version);
    bodies.push(String(init.body));
    if (bodies.length === 1) return new Response(null, { status: 401 });
    return Response.json(
      { ...input, created_at: "2026-01-02T00:00:10Z" },
      { status: bodies.length === 2 ? 201 : 200 },
    );
  });
  await api.createPracticeSession(input, owner);
  await api.createPracticeSession(input, owner);
  assert.equal(auth.version, 1);
  assert.deepEqual(bodies, Array(3).fill(JSON.stringify(input)));
});

test("POST stops on changed account during refresh or conflict", async (t) => {
  const { auth, api } = testAPI();
  const owner = scope();
  let calls = 0;
  t.mock.method(
    globalThis,
    "fetch",
    async () => new Response(null, { status: ++calls === 1 ? 409 : 401 }),
  );
  await assert.rejects(api.createPracticeSession(timed(1000).payload!, owner), { status: 409 });
  assert.equal(auth.version, 0);
  auth.refreshSession = async () => {
    auth.id = "b";
    return auth.getSession();
  };
  await assert.rejects(api.createPracticeSession(timed(1000).payload!, owner), { status: 401 });
  assert.equal(calls, 2);
});

test("unknown POST outcome permits only the same immutable input, conflict stops retry", async () => {
  const payload = timed(1400).payload!,
    saved = row();
  const sent: SessionInput[] = [];
  const s = practiceSaves(scope(), async (p) => {
    sent.push(p);
    if (sent.length === 1) throw new APIError("unknown");
    if (sent.length === 2) throw new APIError("conflict", 409);
    return saved;
  });
  await Promise.all([s.save(payload), s.save(payload)]);
  assert.equal(s.snapshot().last?.status, "unknown");
  await s.save({ ...payload, bpm: 110 });
  assert.equal(sent.length, 1);
  await s.save(payload);
  assert.equal(s.snapshot().last?.status, "conflict");
  await s.save(payload);
  assert.deepEqual(sent, [payload, payload]);
});
test("late POST cannot change another generation; confirmed POST invalidates history", async () => {
  const a = scope();
  const wait = gate<PracticeSession>();
  const old = practiceSaves(a, () => wait.promise);
  const save = old.save(timed(1000).payload!);
  a.abort();
  wait.resolve(row());
  await save;
  assert.equal(old.snapshot().last, null);
  const current = practiceSaves(scope(), async () => row());
  await current.save(timed(1000).payload!);
  assert.equal(current.snapshot().revision, 1);
});
test("list and detail enforce response types, menu, UUID and 404", async (t) => {
  const { api } = testAPI();
  const owner = scope(),
    session = row();
  t.mock.method(globalThis, "fetch", async (url: string) => {
    if (url.endsWith(session.id)) return Response.json(session);
    if (!url.includes("?")) return new Response(null, { status: 404 });
    assert.equal(new URL(url).searchParams.get("cursor"), "a_B-1");
    return Response.json({ items: [session], next_cursor: null });
  });
  const page = await api.getPracticeSessions(owner, { menu: "first", cursor: "a_B-1" });
  assert.equal(page.items[0].id, session.id);
  assert.deepEqual(await api.getPracticeSession(session.id, owner), session);
  await assert.rejects(api.getPracticeSession(crypto.randomUUID(), owner), { status: 404 });
  await assert.rejects(api.getPracticeSession("invalid", owner), { status: 400 });
  assert.equal(menuName("retired"), "公開終了 · retired");
  assert.equal(durationText(3601), "1時間0分1秒");
});

test("additional page failure retains rows, duplicate clicks and repeated IDs suppressed", async () => {
  let calls = 0;
  const a = row(),
    b = row();
  const store = practiceHistory(scope(), "first", async (_access, query) => {
    calls++;
    assert.equal(query?.menu, "first");
    if (!query.cursor) return { items: [a], next_cursor: "next" };
    if (calls === 2) throw new Error();
    return { items: [a, b], next_cursor: null };
  });
  await store.load();
  await Promise.all([store.load(true), store.load(true)]);
  assert.equal(store.snapshot().status, "more-error");
  assert.deepEqual(store.snapshot().items, [a]);
  await store.load(true);
  await store.load(true);
  assert.deepEqual(store.snapshot().items, [a, b]);
  assert.equal(calls, 3);
});
test("refresh, filter changes, and logout discard stale pages", async () => {
  const access = scope();
  const wait = gate<SessionPage>();
  let calls = 0;
  const history = practiceHistory(access, "", async () => {
    if (++calls === 1) throw new Error();
    if (calls === 2) return wait.promise;
    return { items: [], next_cursor: null };
  });
  await history.load();
  assert.equal(history.snapshot().status, "error");
  const old = history.load();
  await history.load();
  wait.resolve({ items: [row()], next_cursor: "old" });
  await old;
  assert.deepEqual(history.snapshot(), { items: [], status: "ready", next: null });
  const filtered = practiceHistory(access, "walk", async () => ({
    items: [row()],
    next_cursor: "new",
  }));
  await filtered.load();
  assert.equal(filtered.snapshot().items.length, 1);
  access.abort();
  assert.equal(filtered.snapshot().next, null);
  assert.equal(filtered.snapshot().items.length, 0);
});
