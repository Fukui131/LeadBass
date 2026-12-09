"use client";

import { useEffect, useState } from "react";
import { LogIn, LogOut } from "lucide-react";
import { APIError, getCurrentUser } from "@/lib/api/client";
import { useAuth } from "./auth-provider";

function GoogleLogin() {
  const { busy, login } = useAuth();
  return (
    <button className="button secondary auth-button" type="button" disabled={busy} onClick={login}>
      <LogIn size={15} />
      {busy ? "ログインを準備中…" : "Google でログイン"}
    </button>
  );
}

export function AccountControls() {
  const { status, account, busy, logout } = useAuth();
  const userID = account?.user.id;
  const signal = account?.signal;
  const [me, setMe] = useState<{ signal: AbortSignal; email?: string; error?: string } | null>(null);

  useEffect(() => {
    if (!userID || !signal) return;
    const controller = new AbortController();
    void getCurrentUser({ userID, signal }, controller.signal).then(
      (user) => {
        if (!controller.signal.aborted && !signal.aborted) {
          setMe({ signal, email: user.email });
        }
      },
      (err: unknown) => {
        if (controller.signal.aborted || signal.aborted) return;
        setMe({ signal, error: err instanceof APIError ? err.message : "API の認証を確認できませんでした。" });
      },
    );
    return () => controller.abort();
  }, [userID, signal]);

  const visibleMe = signal && !signal.aborted && me?.signal === signal ? me : null;
  if (me && visibleMe !== me) setMe(null);
  const name = account?.user.user_metadata.full_name;
  const accountName = typeof name === "string" && name.trim()
    ? name
    : visibleMe?.email || account?.user.email || "ログイン中";

  return (
    <div>
      <div className="account-controls">
        {status === "checking" && <span className="small muted" role="status">ログインを確認中…</span>}
        {status === "guest" && <GoogleLogin />}
        {status === "unavailable" && <span className="small muted">ゲスト利用</span>}
        {status === "authenticated" && (
          <>
            <span className="account-name small" title={accountName}>{accountName}</span>
            <button className="button secondary auth-button" type="button" disabled={busy} onClick={logout}>
              <LogOut size={15} />
              {busy ? "ログアウト中…" : "ログアウト"}
            </button>
          </>
        )}
      </div>
      {visibleMe?.error && (
        <span className="small muted" role="status">{visibleMe.error}</span>
      )}
    </div>
  );
}

export function AuthErrorNotice() {
  const { error } = useAuth();
  return error ? <p className="auth-error small" role="alert">{error}</p> : null;
}

export function RecordsNotice() {
  const { status } = useAuth();
  return (
    <div className="record-access history-empty">
      {status === "checking" ? (
        <p role="status">ログイン状態を確認中です。</p>
      ) : status === "authenticated" ? (
        <p>学習進捗・練習履歴の保存と閲覧は今後対応します。</p>
      ) : (
        <>
          <p>学習進捗・練習履歴の保存と閲覧にはログインが必要です。記録機能は今後対応します。</p>
          {status === "guest" ? <GoogleLogin /> : <p>この環境ではログインを利用できません。</p>}
        </>
      )}
    </div>
  );
}
