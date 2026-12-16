import {
  APIError,
  completeLesson,
  getLessonProgress,
  type Access,
  type LessonProgressItem,
} from "./api/client.ts";

type Save = "saving" | "saved" | "unknown" | "rejected";
type Snapshot = {
  revision: number;
  status: "idle" | "loading" | "ready" | "error";
  items: ReadonlyMap<number, LessonProgressItem>;
  saves: ReadonlyMap<number, Save>;
};

export const emptyProgress: Snapshot = { revision: 0, status: "idle", items: new Map(), saves: new Map() };

// One in-memory store per authenticated lifetime. Pages share reads and pending writes.
export function createProgressStore(access: Access, api = { getLessonProgress, completeLesson }) {
  let state = emptyProgress;
  const subscribers = new Set<() => void>();
  const { signal, userID } = access;
  const current = () => !signal.aborted && access.userID === userID && access.signal === signal;

  function update(change: Partial<Snapshot>) {
    if (!current()) return;
    state = { ...state, ...change };
    subscribers.forEach((notify) => notify());
  }

  async function load() {
    if (!current() || state.status === "loading") return;
    update({ status: "loading" });
    try {
      const records = await api.getLessonProgress(access);
      if (!current()) return;
      // Completion is permanent. A GET started before a PUT cannot undo it.
      const items = new Map(state.items);
      const saves = new Map(state.saves);
      for (const record of records) {
        items.set(record.lesson_id, record);
        if (saves.get(record.lesson_id) === "unknown") saves.set(record.lesson_id, "saved");
      }
      update({ status: "ready", items, saves });
    } catch {
      update({ status: "error" });
    }
  }

  async function save(id: number) {
    if (!current() || state.saves.get(id) === "saving") return;
    update({ saves: new Map(state.saves).set(id, "saving") });
    try {
      const record = await api.completeLesson(id, access);
      if (!current()) return;
      update({
        revision: state.revision + 1,
        items: new Map(state.items).set(id, record),
        saves: new Map(state.saves).set(id, "saved"),
      });
    } catch (error) {
      const rejected =
        error instanceof APIError && [400, 401, 403, 404, 429].includes(error.status ?? 0);
      update({ saves: new Map(state.saves).set(id, rejected ? "rejected" : "unknown") });
    }
  }

  return {
    load,
    save,
    snapshot: () => (current() ? state : emptyProgress),
    subscribe(notify: () => void) {
      subscribers.add(notify);
      return () => subscribers.delete(notify);
    },
  };
}
