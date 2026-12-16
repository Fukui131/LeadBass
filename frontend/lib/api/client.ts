import {
  isSession,
  isSessionID,
  sameRecording,
  type SessionInput,
  type SessionPage,
} from "./session.ts";
import { isSummary, isPracticeTime, type PracticeTimeQuery } from "./statistics.ts";
import { getSupabaseClient } from "../supabase/client.ts";

export type Access = { userID: string; signal: AbortSignal };
export type LessonProgressItem = { lesson_id: number; completed_at: string };

type Session = { user: { id: string; is_anonymous?: boolean }; access_token: string };
type SessionResult = { data: { session: Session | null }; error: unknown };
type Auth = {
  getSession(): Promise<SessionResult>;
  refreshSession(): Promise<SessionResult>;
};

export class APIError extends Error {
  readonly status?: number;

  constructor(message: string, status?: number) {
    super(message);
    this.name = "APIError";
    this.status = status;
  }
}

function isProgress(value: unknown): value is LessonProgressItem {
  if (!value || typeof value !== "object") return false;
  const { lesson_id: id, completed_at: time } = value as Partial<LessonProgressItem>;
  return (
    typeof id === "number" &&
    Number.isInteger(id) &&
    id > 0 &&
    id <= 2147483647 &&
    typeof time === "string" &&
    /^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(?:\.\d{1,6})?Z$/.test(time) &&
    Number.isFinite(Date.parse(time))
  );
}

function apiError(status: number) {
  const messages: Record<number, string> = {
    400: "リクエストの内容を確認してください。",
    401: "API がセッションを確認できませんでした。",
    403: "この API を利用する権限がありません。",
    404: "対象の記録または教材が見つかりません。",
    409: "同じ ID で別の練習が保存されています。",
    429: "時間をおいて再試行してください。",
  };
  return new APIError(messages[status] ?? "API のリクエストに失敗しました。", status);
}

export function createAPI(baseURL: string | undefined, getAuth: () => Auth | undefined) {
  // AuthProvider issues a new signal for every account lifetime, including re-login.
  const refreshing = new WeakMap<AbortSignal, Promise<SessionResult>>();

  async function request(
    path: string,
    access: Access,
    signal?: AbortSignal,
    body?: string,
    method: "GET" | "PUT" | "POST" = body === undefined ? "GET" : "PUT",
  ): Promise<unknown> {
    const auth = getAuth();
    if (!baseURL) throw new APIError("API の接続先が設定されていません。");
    if (!auth) throw apiError(401);
    const signals = [access.signal, AbortSignal.timeout(90000)];
    if (signal) signals.push(signal);
    const pending = AbortSignal.any(signals);

    function token(result: SessionResult) {
      pending.throwIfAborted();
      const session = result.data.session;
      if (
        result.error ||
        !session?.access_token ||
        session.user.is_anonymous ||
        session.user.id !== access.userID
      ) {
        throw apiError(401);
      }
      return session.access_token;
    }

    async function send(jwt: string) {
      pending.throwIfAborted();
      try {
        return await fetch(baseURL + path, {
          method,
          headers: {
            Accept: "application/json",
            Authorization: `Bearer ${jwt}`,
            ...(body === undefined ? {} : { "Content-Type": "application/json" }),
          },
          body,
          cache: "no-store",
          redirect: "error",
          signal: pending,
        });
      } catch {
        pending.throwIfAborted();
        throw new APIError("API に接続できませんでした。");
      }
    }

    pending.throwIfAborted();
    const original = token(await auth.getSession());
    let response = await send(original);
    pending.throwIfAborted();
    if (response.status === 401) {
      // Another request or the SDK may already have replaced this access token.
      let current = token(await auth.getSession());
      if (current === original) {
        let refresh = refreshing.get(access.signal);
        if (!refresh) {
          refresh = auth.refreshSession().finally(() => refreshing.delete(access.signal));
          refreshing.set(access.signal, refresh);
        }
        token(await refresh);
        current = token(await auth.getSession());
      }
      response = await send(current);
    }
    pending.throwIfAborted();
    if (!response.ok) throw apiError(response.status);
    if (response.status !== 200 && !(body !== undefined && response.status === 201)) {
      throw new APIError("API から予期しない応答を受信しました。");
    }
    const data: unknown = await response.json().catch(() => {
      pending.throwIfAborted();
      throw new APIError("API から有効な JSON を受信できませんでした。");
    });
    pending.throwIfAborted();
    return data;
  }

  async function getCurrentUser(access: Access, signal?: AbortSignal) {
    const data = (await request("/users/me", access, signal)) as {
      id?: unknown;
      email?: unknown;
    } | null;
    if (data?.id !== access.userID || typeof data.email !== "string") {
      throw new APIError("API からユーザー情報を確認できませんでした。");
    }
    return { id: data.id, email: data.email };
  }

  async function getLessonProgress(access: Access): Promise<LessonProgressItem[]> {
    const data = (await request("/lesson-progress", access)) as { items?: unknown } | null;
    if (!Array.isArray(data?.items) || !data.items.every(isProgress)) {
      throw new APIError("学習進捗の形式を確認できませんでした。");
    }
    return data.items;
  }

  async function completeLesson(id: number, access: Access) {
    if (!Number.isInteger(id) || id < 1 || id > 2147483647) throw apiError(400);
    const data = await request(
      `/lesson-progress/${id}`,
      access,
      undefined,
      JSON.stringify({ completed: true }),
    );
    if (!isProgress(data) || data.lesson_id !== id) {
      throw new APIError("学習記録の保存結果を確認できませんでした。");
    }
    return data;
  }

  async function createPracticeSession(payload: SessionInput, access: Access) {
    const data = await request(
      "/practice-sessions",
      access,
      undefined,
      JSON.stringify(payload),
      "POST",
    );
    if (!isSession(data) || !sameRecording(data, payload))
      throw new APIError("保存結果を確認できませんでした。");
    return data;
  }

  async function getPracticeSessions(
    access: Access,
    query: { menu?: string; cursor?: string } = {},
    signal?: AbortSignal,
  ): Promise<SessionPage> {
    const params = new URLSearchParams({ limit: "20" });
    if (query.menu) params.set("practice_menu_id", query.menu);
    if (query.cursor) params.set("cursor", query.cursor);
    const data = (await request(
      "/practice-sessions?" + params,
      access,
      signal,
    )) as Partial<SessionPage> | null;
    if (
      !Array.isArray(data?.items) ||
      data.items.length > 20 ||
      !data.items.every(
        (row) => isSession(row) && (!query.menu || row.practice_menu_id === query.menu),
      ) ||
      !(
        data.next_cursor === null ||
        (typeof data.next_cursor === "string" && /^[A-Za-z0-9_-]{1,512}$/.test(data.next_cursor))
      )
    ) {
      throw new APIError("練習履歴の形式を確認できませんでした。");
    }
    return { items: data.items, next_cursor: data.next_cursor };
  }

  async function getPracticeSession(id: string, access: Access, signal?: AbortSignal) {
    if (!isSessionID(id)) throw apiError(400);
    const data = await request("/practice-sessions/" + encodeURIComponent(id), access, signal);
    if (!isSession(data) || data.id !== id) throw new APIError("練習記録を確認できませんでした。");
    return data;
  }

  async function getStatisticsSummary(access: Access, timezone: string, signal?: AbortSignal) {
    const params = new URLSearchParams({ timezone });
    const data = await request("/statistics/summary?" + params, access, signal);
    if (!isSummary(data, timezone)) throw new APIError("統計の形式を確認できませんでした。");
    return data;
  }

  async function getPracticeTime(access: Access, query: PracticeTimeQuery, signal?: AbortSignal) {
    const params = new URLSearchParams(query);
    const data = await request("/statistics/practice-time?" + params, access, signal);
    if (!isPracticeTime(data, query)) throw new APIError("練習時間の形式を確認できませんでした。");
    return data;
  }

  return {
    getStatisticsSummary,
    getPracticeTime,
    getCurrentUser,
    getLessonProgress,
    completeLesson,
    createPracticeSession,
    getPracticeSessions,
    getPracticeSession,
  };
}

export const {
  getStatisticsSummary,
  getPracticeTime,
  getCurrentUser,
  getLessonProgress,
  completeLesson,
  createPracticeSession,
  getPracticeSessions,
  getPracticeSession,
} = createAPI(
  process.env.NEXT_PUBLIC_API_BASE_URL?.trim().replace(/\/+$/, ""),
  () => getSupabaseClient()?.auth,
);
