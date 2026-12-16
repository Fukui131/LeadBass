"use client";
import "./history.css";

import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { Suspense, useEffect, useMemo, useState, useSyncExternalStore } from "react";
import { ArrowLeft, ArrowRight, Clock3 } from "lucide-react";
import { useAuth } from "@/features/auth/auth-provider";
import { RecordsNotice } from "@/features/auth/account-controls";
import { PracticeSaveStatus, usePracticeResult } from "@/components/practice-result-provider";
import { APIError, getPracticeSession, type Access } from "@/lib/api/client";
import { isSessionID, type PracticeSession } from "@/lib/api/session";
import { phrases } from "@/lib/content";
import { emptyHistory, practiceHistory } from "@/lib/practice-records";
import { menuName, durationText, localTime } from "@/lib/practice-display";

export default function History() {
  return (
    <div className="page-enter history-page">
      <div className="page-heading">
        <div>
          <span className="eyebrow">PRACTICE HISTORY</span>
          <h1>練習履歴</h1>
        </div>
        <Link className="technique-link" href="/practice/">
          演奏練習へ <ArrowRight size={15} />
        </Link>
      </div>
      <Suspense fallback={<p role="status">読み込み中…</p>}>
        <Content />
      </Suspense>
    </div>
  );
}

function Content() {
  const params = useSearchParams();
  const { access, revision } = usePracticeResult();
  const { status } = useAuth();
  if (status === "checking") return <p role="status">ログインを確認中…</p>;
  if (!access) return <RecordsNotice />;
  if (params.has("id")) {
    const id = params.get("id")!;
    return (
      <>
        <Link className="back-link" href="/history/">
          <ArrowLeft size={15} />
          履歴一覧へ
        </Link>
        {params.getAll("id").length !== 1 || !isSessionID(id) ? (
          <p role="alert">練習記録の ID が正しくありません。</p>
        ) : (
          <Detail key={id} access={access} id={id} />
        )}
      </>
    );
  }
  return (
    <>
      <PracticeSaveStatus history />
      <Listing access={access} revision={revision} />
    </>
  );
}

function Badge({ row }: { row: PracticeSession }) {
  return row.status === "completed" ? (
    <span className="pill sage">完了</span>
  ) : (
    <span className="pill peach">途中終了</span>
  );
}

function Listing({ access, revision }: { access: Access; revision: number }) {
  const [filter, setFilter] = useState({ access, menu: "" });
  if (filter.access !== access) setFilter({ access, menu: "" });
  const menu = filter.access === access ? filter.menu : "";
  const store = useMemo(() => practiceHistory(access, menu), [access, menu]);
  const { items, status, next } = useSyncExternalStore(
    store.subscribe,
    store.snapshot,
    () => emptyHistory,
  );
  useEffect(() => {
    void store.load();
    return store.cancel;
  }, [store, revision]);

  return (
    <>
      <div className="history-controls">
        <label>
          練習メニュー
          <select value={menu} onChange={(e) => setFilter({ access, menu: e.target.value })}>
            <option value="">すべて</option>
            {phrases.map((p) => (
              <option key={p.id} value={p.id}>
                {p.title}
              </option>
            ))}
          </select>
        </label>
        <button
          className="button secondary"
          disabled={status === "loading"}
          onClick={() => void store.load()}
        >
          {status === "error" ? "再取得" : "更新"}
        </button>
      </div>
      <div role="status">
        {(status === "idle" || status === "loading") && "練習履歴を読み込んでいます…"}
        {status === "error" && "練習履歴を取得できませんでした。"}
        {status === "ready" &&
          items.length === 0 &&
          (menu ? "このメニューの練習記録はありません。" : "まだ練習記録はありません。")}
      </div>
      <ul className="session-list">
        {items.map((row) => (
          <li key={row.id}>
            <Link className="session-row" href={"/history/?id=" + encodeURIComponent(row.id)}>
              <div>
                <time dateTime={row.started_at}>{localTime(row.started_at)}</time>
                <h2>{menuName(row.practice_menu_id)}</h2>
                <span className="session-stats">
                  <Clock3 size={14} aria-hidden />
                  {durationText(row.duration_seconds)} ・ {row.bpm} BPM
                </span>
              </div>
              <Badge row={row} />
              <ArrowRight aria-hidden size={18} />
            </Link>
          </li>
        ))}
      </ul>
      <div className="history-footer">
        <p role="status">
          {status === "more-error"
            ? "追加の履歴を取得できませんでした。"
            : status === "ready" && items.length > 0 && !next
              ? "すべての履歴を表示しました。"
              : ""}
        </p>
        {next && (
          <button
            className="button secondary"
            disabled={status === "more"}
            onClick={() => void store.load(true)}
          >
            {status === "more"
              ? "読み込み中…"
              : status === "more-error"
                ? "もう一度読み込む"
                : "さらに読み込む"}
          </button>
        )}
      </div>
    </>
  );
}

function Detail({ id, access }: { id: string; access: Access }) {
  const [attempt, setAttempt] = useState(0);
  const [response, setResponse] = useState<{
    access: Access;
    attempt: number;
    row?: PracticeSession;
    missing?: boolean;
  }>();
  useEffect(() => {
    const controller = new AbortController();
    const current = () => !controller.signal.aborted && !access.signal.aborted;
    void getPracticeSession(id, access, controller.signal).then(
      (row) => {
        if (current()) setResponse({ access, attempt, row });
      },
      (err) => {
        if (current())
          setResponse({ access, attempt, missing: err instanceof APIError && err.status === 404 });
      },
    );
    return () => controller.abort();
  }, [id, access, attempt]);
  if (response?.access !== access || response.attempt !== attempt)
    return <p role="status">練習記録を読み込んでいます…</p>;
  if (response.missing) return <p role="status">練習記録が見つかりません。</p>;
  const row = response.row;
  if (!row)
    return (
      <div className="progress-status" role="status">
        練習記録を取得できませんでした。
        <button onClick={() => setAttempt((n) => n + 1)}>再取得</button>
      </div>
    );
  return (
    <section className="session-detail">
      <Badge row={row} />
      <h2>{menuName(row.practice_menu_id)}</h2>
      <dl>
        <dt>開始日時</dt>
        <dd>{localTime(row.started_at)}</dd>
        <dt>終了日時</dt>
        <dd>{localTime(row.ended_at)}</dd>
        <dt>正味の練習時間</dt>
        <dd>{durationText(row.duration_seconds)}</dd>
        <dt>テンポ</dt>
        <dd>{row.bpm} BPM</dd>
      </dl>
    </section>
  );
}
