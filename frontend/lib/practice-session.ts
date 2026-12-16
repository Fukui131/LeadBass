import type { Access } from "./api/client.ts";
import type { SessionInput } from "./api/session.ts";

export type TransportSample = { elapsed: number; now: number; wall: number };
export type PracticeEnd = {
  status: SessionInput["status"];
  seconds: number;
  payload?: SessionInput;
  reason?: string;
};

export function sameAccess(before: Access | null, current: Access | null) {
  return (
    !!before &&
    !!current &&
    !before.signal.aborted &&
    before.signal === current.signal &&
    before.userID === current.userID
  );
}

// Observe the existing transport. Its elapsed value includes four beats and
// score rests, but never paused time. No timer runs here.
export function beginPractice(menu: string, bpm: number, owner: Access | null) {
  const countIn = 240000 / bpm;
  let id: string | undefined;
  try {
    id = globalThis.crypto?.randomUUID?.();
  } catch {
    // The exercise still works when a secure identifier is unavailable.
  }
  let anchor: TransportSample | undefined;
  let lastRunning: number | undefined;
  let started: number | undefined;
  let uncertain = false;
  let closed = false;

  function observe(sample: TransportSample, running: boolean) {
    if (closed) return;
    anchor ??= sample;
    const { elapsed, now, wall } = sample;
    // Refuse to infer activity during sleep or a long stall. Ignore the gap
    // between pause and resume, which is intentionally excluded by transport.
    if (lastRunning !== undefined && now - lastRunning > 2000) uncertain = true;
    if (Math.abs(wall - anchor.wall - (now - anchor.now)) > 1000) uncertain = true;
    lastRunning = running ? now : undefined;
    if (started === undefined && elapsed >= countIn) started = now - (elapsed - countIn);
  }

  function finish(
    sample: TransportSample,
    status: SessionInput["status"],
    current: Access | null,
  ): PracticeEnd | null {
    if (closed) return null;
    observe(sample, false);
    closed = true;
    const net = Math.max(0, sample.elapsed - countIn);
    const display = { status, seconds: Math.round(net / 1000) };
    if (!sameAccess(owner, current)) {
      return {
        ...display,
        reason:
          owner || current
            ? "ログイン状態が変わったため、この回は保存されません。"
            : "ゲストの練習結果はこの画面だけに表示されます。",
      };
    }
    if (!id) return { ...display, reason: "安全な練習 ID を生成できないため保存できません。" };
    if (net < 1000 || net > 21600000 || started === undefined || !anchor) {
      return { ...display, reason: "正味の練習時間が1秒以上、6時間以内のときに保存できます。" };
    }
    const elapsed = sample.now - started;
    // Use the same wall/monotonic anchor for both instants to avoid Date.now
    // jitter at whole seconds. Check the unrounded durations before encoding.
    const startMs = Math.floor(anchor.wall + (started - anchor.now));
    const endMs = Math.floor(anchor.wall + (sample.now - anchor.now));
    if (
      uncertain ||
      elapsed > 86400000 ||
      net - elapsed > 0.000001 ||
      endMs - startMs < Math.floor(net / 1000) * 1000 ||
      endMs - startMs > 86400000
    ) {
      return {
        ...display,
        reason:
          "練習時間を確認できません。端末の時計やスリープ、経過時間（24時間以内）を確認してください。",
      };
    }
    return {
      ...display,
      payload: Object.freeze({
        id,
        practice_menu_id: menu,
        bpm,
        duration_seconds: Math.floor(net / 1000),
        status,
        started_at: new Date(startMs).toISOString(),
        ended_at: new Date(endMs).toISOString(),
      }),
    };
  }

  return { owner, observe, finish };
}
