import { APIError, createPracticeSession, getPracticeSessions, type Access } from "./api/client.ts";
import type { PracticeSession, SessionInput } from "./api/session.ts";

type Save = {
  payload: SessionInput;
  status: "saving" | "saved" | "unknown" | "conflict" | "rejected";
};
type Saves = { last: Save | null; revision: number };
export const noSaves: Saves = { last: null, revision: 0 };

export function practiceSaves(access: Access, post = createPracticeSession) {
  let state = noSaves;
  const listeners = new Set<() => void>();
  const pending = new Set<string>();
  function publish(last: Save | null, revision = state.revision) {
    if (access.signal.aborted) return;
    state = { last, revision };
    listeners.forEach((notify) => notify());
  }

  async function save(payload: SessionInput) {
    if (access.signal.aborted || pending.has(payload.id)) return;
    if (
      state.last?.payload.id === payload.id &&
      (state.last.payload !== payload || state.last.status !== "unknown")
    )
      return;
    pending.add(payload.id);
    publish({ payload, status: "saving" });
    try {
      await post(payload, access);
      publish(
        state.last?.payload === payload ? { payload, status: "saved" } : state.last,
        state.revision + 1,
      );
    } catch (error) {
      if (state.last?.payload !== payload) return;
      const code = error instanceof APIError ? error.status : undefined;
      publish({
        payload,
        status:
          code === 409 ? "conflict" : code && code < 500 && code !== 429 ? "rejected" : "unknown",
      });
    } finally {
      pending.delete(payload.id);
    }
  }

  return {
    save,
    snapshot: () => (access.signal.aborted ? noSaves : state),
    subscribe(fn: () => void) {
      listeners.add(fn);
      return () => listeners.delete(fn);
    },
  };
}

type History = {
  items: PracticeSession[];
  next: string | null;
  status: "idle" | "loading" | "ready" | "error" | "more" | "more-error";
};
export const emptyHistory: History = { items: [], next: null, status: "idle" };

// Each filter, authenticated lifetime and successful POST has its own listing.
export function practiceHistory(access: Access, menu: string, get = getPracticeSessions) {
  let state = emptyHistory;
  const listeners = new Set<() => void>();
  let pending: AbortController | undefined;
  function publish(next: History) {
    if (access.signal.aborted) return;
    state = next;
    listeners.forEach((fn) => fn());
  }

  async function load(more = false) {
    if (access.signal.aborted || (more && (!state.next || pending))) return;
    pending?.abort();
    const controller = new AbortController();
    pending = controller;
    const cursor = more ? (state.next ?? undefined) : undefined;
    publish(more ? { ...state, status: "more" } : { ...emptyHistory, status: "loading" });
    try {
      const page = await get(access, { menu, cursor }, controller.signal);
      if (pending !== controller || access.signal.aborted) return;
      const items = new Map(state.items.map((item) => [item.id, item]));
      for (const item of page.items) items.set(item.id, item);
      publish({ items: [...items.values()], next: page.next_cursor, status: "ready" });
    } catch {
      if (pending === controller) publish({ ...state, status: more ? "more-error" : "error" });
    } finally {
      if (pending === controller) pending = undefined;
    }
  }

  return {
    load,
    cancel() {
      pending?.abort();
      pending = undefined;
    },
    snapshot: () => (access.signal.aborted ? emptyHistory : state),
    subscribe(fn: () => void) {
      listeners.add(fn);
      return () => listeners.delete(fn);
    },
  };
}
