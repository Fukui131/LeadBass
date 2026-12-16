"use client";

import {
  createContext,
  useContext,
  useEffect,
  useMemo,
  useSyncExternalStore,
  type ReactNode,
} from "react";
import { useAuth } from "@/features/auth/auth-provider";
import { createProgressStore, emptyProgress } from "@/lib/lesson-progress";

type Store = ReturnType<typeof createProgressStore>;
const ProgressContext = createContext<Store | null>(null);
const empty = () => emptyProgress;
const noopSubscribe = () => () => {};

export function LessonProgressProvider({ children }: { children: ReactNode }) {
  const { account } = useAuth();
  const userID = account?.user.id;
  const signal = account?.signal;
  const store = useMemo(
    () => (userID && signal ? createProgressStore({ userID, signal }) : null),
    [userID, signal],
  );
  return <ProgressContext.Provider value={store}>{children}</ProgressContext.Provider>;
}

// Subscribe to successful PUTs without triggering a progress GET on the home page.
export function useLessonRevision() {
  const store = useContext(ProgressContext);
  return useSyncExternalStore(
    store?.subscribe ?? noopSubscribe,
    () => store?.snapshot().revision ?? 0,
    () => 0,
  );
}

export function useLessonProgress() {
  const { status } = useAuth();
  const store = useContext(ProgressContext);
  const state = useSyncExternalStore(
    store?.subscribe ?? noopSubscribe,
    store?.snapshot ?? empty,
    empty,
  );
  useEffect(() => {
    void store?.load();
  }, [store]);
  return { ...state, store, checking: status === "checking" };
}

export function ProgressStatus({ progress }: { progress: ReturnType<typeof useLessonProgress> }) {
  const { store, checking, status } = progress;
  if (checking)
    return (
      <p className="progress-status" role="status">
        ログインを確認中…
      </p>
    );
  if (!store) return null;
  if (status === "error") {
    return (
      <div className="progress-status" role="status">
        学習進捗を取得できませんでした。
        <button type="button" onClick={() => void store.load()}>
          再取得
        </button>
      </div>
    );
  }
  if (status !== "ready")
    return (
      <p className="progress-status" role="status">
        学習進捗を読み込み中…
      </p>
    );
  return null;
}

export function SaveStatus({
  progress,
  id,
}: {
  progress: ReturnType<typeof useLessonProgress>;
  id: number;
}) {
  const { store, saves } = progress;
  const status = saves.get(id);
  if (!store || !status) return null;
  const retry = status === "unknown" || status === "rejected";
  return (
    <div className="progress-status" role="status">
      {status === "saving" && "学習記録を保存しています…"}
      {status === "saved" && "学習記録を保存しました。"}
      {status === "unknown" && "学習記録の保存結果を確認できませんでした。"}
      {status === "rejected" && "学習記録を保存できませんでした。"}
      {retry && (
        <button type="button" onClick={() => void store.save(id)}>
          もう一度保存
        </button>
      )}
    </div>
  );
}
