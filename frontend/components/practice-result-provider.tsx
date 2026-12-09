"use client";

import { usePathname } from "next/navigation";
import { createContext, useContext, useState, type ReactNode } from "react";
import { useAuth } from "@/features/auth/auth-provider";
import type { PracticeNoteBeats } from "@/lib/content";

type PracticeResult = {
  phraseId: string;
  title: string;
  bpm: number;
  seconds: number;
  cycles: number;
  noteBeats?: PracticeNoteBeats;
};

const Context = createContext<{
  result: PracticeResult | null;
  showResult: (result: PracticeResult, owner: AbortSignal | null) => void;
} | null>(null);

export function PracticeResultProvider({ children }: { children: ReactNode }) {
  const { account } = useAuth();
  const scope = account?.signal ?? null;
  const isResultsPage = usePathname() === "/results/";
  const [wasResultsPage, setWasResultsPage] = useState(isResultsPage);
  const [pending, setPending] = useState<{ result: PracticeResult; owner: AbortSignal | null } | null>(null);
  const hasCurrentOwner = pending?.owner === scope && !scope?.aborted;
  const leftResultsPage = wasResultsPage && !isResultsPage;

  if (wasResultsPage !== isResultsPage) setWasResultsPage(isResultsPage);
  if (pending && (leftResultsPage || !hasCurrentOwner)) setPending(null);

  function showResult(result: PracticeResult, owner: AbortSignal | null) {
    if (owner === scope && !owner?.aborted) setPending({ result, owner });
  }

  return (
    <Context.Provider value={{ result: isResultsPage && hasCurrentOwner ? pending.result : null, showResult }}>
      {children}
    </Context.Provider>
  );
}

export function usePracticeResult() {
  const result = useContext(Context);
  if (!result) throw new Error("PracticeResultProvider is required");
  return result;
}
