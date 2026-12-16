"use client";

import { useEffect, useMemo, useSyncExternalStore } from "react";
import { usePracticeResult } from "@/components/practice-result-provider";
import { useLessonRevision } from "@/features/lessons/progress";
import { homePeriod, statisticsDisplay, statisticsStore, untilTomorrow } from "@/lib/statistics";
import "./statistics.css";

export function HomeStatistics() {
  const { access, revision } = usePracticeResult();
  const version = useLessonRevision() + "/" + revision;
  const store = useMemo(() => statisticsStore(access), [access]);
  const state = useSyncExternalStore(store.subscribe, store.snapshot, store.snapshot);

  useEffect(() => {
    if (!access) return;
    let timer: number;
    function update() {
      window.clearTimeout(timer);
      const now = new Date();
      const period = homePeriod(now);
      void store.load(period, version);
      timer = window.setTimeout(update, untilTomorrow(now, period));
    }
    update();
    window.addEventListener("focus", update);
    window.addEventListener("pageshow", update);
    document.addEventListener("visibilitychange", update);
    return () => {
      window.clearTimeout(timer);
      window.removeEventListener("focus", update);
      window.removeEventListener("pageshow", update);
      document.removeEventListener("visibilitychange", update);
      store.cancel();
    };
  }, [access, store, version]);

  if (!access || access.signal.aborted) return null;
  if (state.status === "error")
    return (
      <div className="progress-status" role="status">
        統計を取得できませんでした。
        <button type="button" onClick={() => void store.load(homePeriod(), version, true)}>
          再取得
        </button>
      </div>
    );
  if (state.status !== "ready")
    return (
      <p role="status" className="progress-status">
        {state.status === "refreshing" ? "統計を更新中…" : "統計を読み込み中…"}
      </p>
    );

  const { summary, report } = state;
  const { empty, metrics, days, today } = statisticsDisplay(summary, report);
  const max = Math.max(1, ...days.map((d) => d.seconds));
  return (
    <div className="home-statistics">
      {empty && <p className="small muted">まだ学習・練習の記録はありません。</p>}
      <dl className="stat-metrics">
        {metrics.map(([label, value]) => (
          <div key={label}>
            <dt>{label}</dt>
            <dd>{value}</dd>
            {label === "学習完了率" && (
              <>
                <div className="progress-track" aria-hidden="true">
                  <div style={{ width: value }} />
                </div>
                <small>{summary.completed_lessons} / {summary.active_lessons} レッスン</small>
              </>
            )}
          </div>
        ))}
      </dl>
      <div className="stat-heading">
        <h3>直近7日間の練習時間</h3>
        <small>今日 {today}</small>
        <span>{report.timezone}</span>
      </div>
      <ol className="stat-days">
        {days.map(({day, label, duration, seconds}) => (
          <li key={day}>
            <time dateTime={day}>{label}</time>
            <div className="progress-track" aria-hidden="true">
              <div style={{ width: (100 * seconds / max) + "%" }} />
            </div>
            <span>{duration}</span>
          </li>
        ))}
      </ol>
    </div>
  );
}
