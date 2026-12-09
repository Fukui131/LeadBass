"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useState } from "react";
import { getSupabaseClient } from "@/lib/supabase/client";

let callback: Promise<string | null> | undefined;

function finishLogin() {
  callback ??= (async () => {
    const url = new URL(window.location.href);
    const fragment = new URLSearchParams(url.hash.slice(1));
    window.history.replaceState(window.history.state, "", url.pathname);

    if ([url.searchParams, fragment].some((params) => params.get("error") === "access_denied")) {
      return "Google ログインがキャンセルされました。";
    }
    if ([url.searchParams, fragment].some((params) =>
      ["error", "error_code", "error_description"].some((key) => params.has(key)),
    )) {
      return "Google 認証に失敗しました。ホームから再試行してください。";
    }

    const client = getSupabaseClient();
    if (!client) return "この環境ではログインを利用できません。";
    const code = url.searchParams.get("code");
    if (!code) return "ログインの認可コードがありません。ホームから再試行してください。";

    const flowId = url.searchParams.get("sb_flow_id");
    const { data, error } = await client.auth.exchangeCodeForSession(code, flowId ? { flowId } : undefined);
    return error || !data.session ? "ログインを完了できませんでした。ホームから再試行してください。" : null;
  })().catch(() => "ログインを完了できませんでした。ホームから再試行してください。");

  return callback;
}

export default function AuthCallback() {
  const router = useRouter();
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    let active = true;
    void finishLogin().then((message) => {
      if (!active) return;
      if (message) setError(message);
      else router.replace("/");
    });
    return () => { active = false; };
  }, [router]);

  return (
    <section className="completion-panel">
      <h1>{error ? "ログインを完了できませんでした" : "ログインを確認中…"}</h1>
      {error && (
        <>
          <p role="alert">{error}</p>
          <Link className="button secondary" href="/">ホームへ戻る</Link>
        </>
      )}
    </section>
  );
}
