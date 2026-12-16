import { getStatisticsSummary, getPracticeTime, type Access } from "./api/client.ts";
import { moveDay, type PracticeTime, type PracticeTimeQuery, type Summary } from "./api/statistics.ts";
import { deviceZone, durationText } from "./practice-display.ts";

export function homePeriod(now = new Date(), zone = deviceZone()): PracticeTimeQuery {
  const timezone = zone === "UTC" || (zone.includes("/") && !zone.startsWith("Etc/GMT"))
    ? zone : "Asia/Tokyo";
  const parts = new Intl.DateTimeFormat("en-US", {
    timeZone: timezone, year: "numeric", month: "2-digit", day: "2-digit",
  }).formatToParts(now);
  const field = (name: string) => parts.find((p) => p.type === name)!.value;
  const today = [field("year"), field("month"), field("day")].join("-");
  return { timezone, from: moveDay(today, -6), to: moveDay(today, 1), unit: "day" };
}

export function untilTomorrow(now: Date, query: PracticeTimeQuery) {
  const next = query.timezone === "Asia/Tokyo"
    ? new Date(query.to + "T00:00:00+09:00")
    : new Date(now.getFullYear(), now.getMonth(), now.getDate() + 1);
  return Math.max(1000, next.getTime() - now.getTime() + 100);
}

type Snapshot =
  | { status: "idle" | "loading" | "refreshing" | "error" }
  | { status: "ready"; summary: Summary; report: PracticeTime };

const empty: Snapshot = { status: "idle" };

export function statisticsStore(access: Access | null, api = { getStatisticsSummary, getPracticeTime }) {
  let state: Snapshot = empty;
  let key: string | undefined;
  let pending: AbortController | undefined;
  const listeners = new Set<() => void>();
  function publish(next: Snapshot) {
    state = next;
    listeners.forEach((fn) => fn());
  }
  function cancel() {
    pending?.abort();
    pending = undefined;
    key = undefined;
  }

  async function load(query: PracticeTimeQuery, revision: string, retry = false) {
    if (!access || access.signal.aborted) return;
    const next = JSON.stringify([query, revision]);
    if (key === next && (pending || !retry)) return;
    cancel();
    key = next;
    const request = new AbortController();
    pending = request;
    const current = () => pending === request && !access.signal.aborted;
    publish({ status: state.status === "idle" ? "loading" : "refreshing" });
    try {
      const [summary, report] = await Promise.all([
        api.getStatisticsSummary(access, query.timezone, request.signal),
        api.getPracticeTime(access, query, request.signal),
      ]);
      if (current()) publish({ status: "ready", summary, report });
    } catch {
      request.abort();
      if (current()) publish({ status: "error" });
    } finally {
      if (pending === request) pending = undefined;
    }
  }

  return {
    load, cancel,
    snapshot: () => access?.signal.aborted ? empty : state,
    subscribe(notify: () => void) {
      listeners.add(notify);
      return () => listeners.delete(notify);
    },
  };
}

export function statisticsDisplay(summary: Summary, report: PracticeTime) {
  return {
    today: durationText(summary.today_seconds),
    empty: !summary.session_count && !summary.completed_lessons,
    metrics: [
      ["総練習時間", durationText(summary.total_seconds)],
      ["総練習回数", summary.session_count + "回"],
      ["継続練習日数", summary.streak_days + "日"],
      ["学習完了率", summary.completion_percent + "%"],
    ],
    days: report.buckets.map((bucket) => ({
      day: bucket.from,
      label: Number(bucket.from.slice(5, 7)) + "/" + Number(bucket.from.slice(8)),
      duration: durationText(bucket.duration_seconds),
      seconds: bucket.duration_seconds,
    })),
  };
}
