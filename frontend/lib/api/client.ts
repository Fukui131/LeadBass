import { getSupabaseClient } from "@/lib/supabase/client";

const baseURL = process.env.NEXT_PUBLIC_API_BASE_URL?.trim().replace(/\/+$/, "");

type Access = { userID: string; signal: AbortSignal };

export class APIError extends Error {
  constructor(message: string, readonly status?: number) {
    super(message);
    this.name = "APIError";
  }
}

export async function getJSON<Response>(path: `/${string}`, access: Access, signal?: AbortSignal) {
  const client = getSupabaseClient();
  if (!baseURL) throw new APIError("API の接続先が設定されていません。");
  if (!client) throw new APIError("ログインが必要です。", 401);

  const requestSignal = signal ? AbortSignal.any([access.signal, signal]) : access.signal;
  const auth = client.auth;

  async function request(refresh: boolean) {
    requestSignal.throwIfAborted();
    const { data: { session }, error } = refresh ? await auth.refreshSession() : await auth.getSession();
    requestSignal.throwIfAborted();
    if (error || !session || session.user.is_anonymous || session.user.id !== access.userID) {
      throw new APIError("セッションを確認できませんでした。", 401);
    }

    try {
      return await fetch(baseURL + path, {
        headers: { Accept: "application/json", Authorization: `Bearer ${session.access_token}` },
        cache: "no-store",
        redirect: "error",
        signal: requestSignal,
      });
    } catch {
      requestSignal.throwIfAborted();
      throw new APIError("API に接続できませんでした。");
    }
  }

  let response = await request(false);
  if (response.status === 401) response = await request(true);
  if (!response.ok) {
    const message = response.status === 401
      ? "API がセッションを確認できませんでした。"
      : response.status === 403
        ? "この API を利用する権限がありません。"
        : "API のリクエストに失敗しました。";
    throw new APIError(message, response.status);
  }

  const data: Response = await response.json().catch(() => {
    requestSignal.throwIfAborted();
    throw new APIError("API から有効な JSON を受信できませんでした。");
  });
  requestSignal.throwIfAborted();
  return data;
}

export async function getCurrentUser(access: Access, signal?: AbortSignal) {
  const data = await getJSON<{ id?: unknown; email?: unknown } | null>("/users/me", access, signal);
  if (data?.id !== access.userID || typeof data.email !== "string") {
    throw new APIError("API からユーザー情報を確認できませんでした。");
  }
  return { id: data.id, email: data.email };
}
