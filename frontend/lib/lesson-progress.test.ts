import assert from "node:assert/strict";
import { test } from "node:test";
import { APIError, createAPI, type LessonProgressItem } from "./api/client.ts";
import { createProgressStore, emptyProgress } from "./lesson-progress.ts";

const item = { lesson_id: 8, completed_at: "2026-12-15T01:00:00.123456Z" };
const base = "https://api.example.test/api/v1";
function scope(userID = "a") {
  const controller = new AbortController();
  return { userID, signal: controller.signal, abort: () => controller.abort() };
}

function fixture() {
  const access = scope();
  const auth = {
    id: "a",
    version: 0,
    async getSession() {
      return {
        data: { session: { user: { id: this.id }, access_token: "test-" + this.version } },
        error: null,
      };
    },
    async refreshSession() {
      this.version++;
      return this.getSession();
    },
  };
  return { access, auth, api: createAPI(base, () => auth) };
}

function deferred<T>() {
  let resolve!: (value: T) => void;
  const promise = new Promise<T>((done) => {
    resolve = done;
  });
  return { promise, resolve };
}

test("GET and PUT use one refreshed session, original body and authenticated no-store requests", async (t) => {
  const { auth, api, access } = fixture();
  const methods: string[] = [];
  t.mock.method(globalThis, "fetch", async (url: string, options: RequestInit) => {
    const headers = new Headers(options.headers);
    const put = options.method === "PUT";
    assert.equal(url, base + "/lesson-progress" + (put ? "/8" : ""));
    assert.equal(options.cache, "no-store");
    assert.equal(options.body, put ? '{"completed":true}' : undefined);
    assert.equal(headers.get("content-type"), put ? "application/json" : null);
    methods.push(options.method!);
    if (headers.get("authorization") === "Bearer test-0")
      return new Response(null, { status: 401 });
    assert.ok(headers.get("authorization") === "Bearer test-1");
    return Response.json(put ? item : { items: [item] }, { status: put ? 201 : 200 });
  });
  assert.deepEqual(
    await Promise.all([api.getLessonProgress(access), api.completeLesson(8, access)]),
    [[item], item],
  );
  assert.equal(auth.version, 1);
  assert.deepEqual(methods.sort(), ["GET", "GET", "PUT", "PUT"]);
});

test("one retry only, no refresh for non-401, validate successful responses", async (t) => {
  const { auth, api, access } = fixture();
  let status = 401;
  const mock = t.mock.method(globalThis, "fetch", async () => Response.json(item, { status }));
  for (status of [401, 403, 400, 404, 503]) {
    await assert.rejects(
      api.completeLesson(8, access),
      (e) => e instanceof APIError && e.status === status,
    );
    assert.equal(auth.version, 1);
  }
  assert.equal(mock.mock.callCount(), 6);
  status = 200;
  assert.deepEqual(await api.completeLesson(8, access), item);
  await assert.rejects(api.completeLesson(2, access), APIError);
  await assert.rejects(api.getLessonProgress(access), APIError);
  mock.mock.mockImplementation(async () => {
    throw new TypeError("network");
  });
  await assert.rejects(api.getLessonProgress(access), APIError);
});

test("abort and account changes while refreshing never replay the old request", async (t) => {
  const mock = t.mock.method(globalThis, "fetch", async () => new Response(null, { status: 401 }));
  for (const mode of ["logout", "switch", "same account re-login"]) {
    const { auth, api, access } = fixture();
    auth.refreshSession = async () => {
      if (mode === "switch") auth.id = "b";
      else access.abort();
      return auth.getSession();
    };
    await assert.rejects(api.completeLesson(8, access));
  }
  assert.equal(mock.mock.callCount(), 3);
});

test("cancellation reaches fetch and late success is ignored", async (t) => {
  const { api, access } = fixture();
  let aborted = false;
  t.mock.method(globalThis, "fetch", async (_: string, options: RequestInit) => {
    access.abort();
    aborted = options.signal?.aborted === true;
    return Response.json(item);
  });
  await assert.rejects(api.completeLesson(8, access), { name: "AbortError" });
  assert.ok(aborted);
});

test("one GET per load, one PUT per lesson, older GET cannot revert success", async () => {
  const read = deferred<LessonProgressItem[]>();
  let gets = 0,
    puts = 0;
  const store = createProgressStore(scope(), {
    async getLessonProgress() {
      gets++;
      return read.promise;
    },
    async completeLesson() {
      puts++;
      return item;
    },
  });
  const pending = store.load();
  await store.load();
  await Promise.all([store.save(8), store.save(8)]);
  read.resolve([]);
  await pending;
  assert.deepEqual([gets, puts], [1, 1]);
  assert.equal(store.snapshot().items.get(8), item);
  assert.equal(store.snapshot().status, "ready");
});

test("read failure, empty list, uncertain save and manual replay stay distinct", async () => {
  let fail = true;
  const store = createProgressStore(scope(), {
    async getLessonProgress() {
      if (fail) throw new Error();
      return [];
    },
    async completeLesson() {
      if (fail) throw new Error();
      return item;
    },
  });
  await store.load();
  assert.equal(store.snapshot().status, "error");
  await store.save(8);
  assert.equal(store.snapshot().saves.get(8), "unknown");
  assert.equal(store.snapshot().items.size, 0);
  fail = false;
  await store.load();
  assert.equal(store.snapshot().status, "ready");
  assert.equal(store.snapshot().items.size, 0);
  await store.save(8);
  assert.equal(store.snapshot().saves.get(8), "saved");
});

test("A → B → A isolates snapshots, cancels retry and ignores late GET/PUT", async () => {
  const old = scope();
  const get = deferred<LessonProgressItem[]>();
  const put = deferred<LessonProgressItem>();
  let sent = 0;
  const api = {
    getLessonProgress: () => get.promise,
    completeLesson: () => {
      sent++;
      return put.promise;
    },
  };
  const a = createProgressStore(old, api);
  const pending = Promise.all([a.load(), a.save(8)]);
  old.abort();
  const b = createProgressStore(scope("b"), api);
  const again = createProgressStore(scope(), api);
  get.resolve([item]);
  put.resolve(item);
  await pending;
  await a.save(8);
  assert.equal(sent, 1);
  for (const store of [a, b, again]) assert.equal(store.snapshot(), emptyProgress);
});
