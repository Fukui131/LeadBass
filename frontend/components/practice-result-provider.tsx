"use client";

import { usePathname } from "next/navigation";
import {
  createContext,
  useContext,
  useMemo,
  useState,
  useSyncExternalStore,
  type ReactNode,
} from "react";
import { useAuth } from "@/features/auth/auth-provider";
import type { PracticeNoteBeats } from "@/lib/content";
import type { Access } from "@/lib/api/client";
import { sameAccess, type PracticeEnd } from "@/lib/practice-session";
import { practiceSaves, noSaves } from "@/lib/practice-records";

type PracticeResult = PracticeEnd & {
  phraseId: string;
  title: string;
  bpm: number;
  cycles: number;
  noteBeats?: PracticeNoteBeats;
};

const Context = createContext<{
  access: Access | null;
  result: PracticeResult | null;
  showResult: (result: PracticeResult, owner: Access | null) => void;
  last: typeof noSaves.last;
  revision: number;
  retry: () => void;
} | null>(null);

const empty = () => noSaves;
const noop = () => () => {};

export function PracticeResultProvider({ children }: { children: ReactNode }) {
  const { account } = useAuth();
  const signal = account?.signal;
  const userID = account?.user.id;
  const access = useMemo(() => (signal && userID ? { signal, userID } : null), [signal, userID]);
  const saves = useMemo(() => (access ? practiceSaves(access) : null), [access]);
  const { last, revision } = useSyncExternalStore(
    saves?.subscribe ?? noop,
    saves?.snapshot ?? empty,
    empty,
  );
  const isResultsPage = usePathname() === "/results/";
  const [wasResultsPage, setWasResultsPage] = useState(isResultsPage);
  const [pending, setPending] = useState<{ result: PracticeResult; owner: Access | null } | null>(
    null,
  );
  const hasCurrentOwner = pending?.owner === access && !signal?.aborted;
  const leftResultsPage = wasResultsPage && !isResultsPage;

  if (wasResultsPage !== isResultsPage) setWasResultsPage(isResultsPage);
  if (pending && (leftResultsPage || !hasCurrentOwner)) setPending(null);

  function showResult(result: PracticeResult, owner: Access | null) {
    if ((owner === null && access === null) || sameAccess(owner, access)) {
      setPending({ result, owner: access });
      if (result.payload && owner) void saves?.save(result.payload);
    }
  }

  function retry() {
    if (last?.status === "unknown") void saves?.save(last.payload);
  }

  return (
    <Context.Provider
      value={{
        access,
        result: isResultsPage && hasCurrentOwner ? pending.result : null,
        showResult,
        last,
        revision,
        retry,
      }}
    >
      {children}
    </Context.Provider>
  );
}

export function usePracticeResult() {
  const result = useContext(Context);
  if (!result) throw new Error("PracticeResultProvider is required");
  return result;
}

export function PracticeSaveStatus({ history = false }: { history?: boolean }) {
  const { result, last, retry } = usePracticeResult();
  if (!history && result?.reason)
    return (
      <p className="progress-status" role="status">
        {result.reason}
      </p>
    );
  if (
    !last ||
    (!history && result?.payload !== last.payload) ||
    (history && last.status === "saved")
  )
    return null;
  return (
    <div className="progress-status" role="status">
      {last.status === "saving" && "練習記録を保存しています…"}
      {last.status === "saved" && "練習記録を保存しました。"}
      {last.status === "unknown" && (
        <>
          練習記録の保存結果を確認できませんでした。
          <button type="button" onClick={retry}>
            同じ記録を再送
          </button>
        </>
      )}
      {last.status === "rejected" &&
        "練習記録を保存できませんでした。ログイン状態と練習内容を確認してください。"}
      {last.status === "conflict" &&
        "同じ ID で異なる練習記録が保存されています。既存の記録は変更していません。"}
    </div>
  );
}
