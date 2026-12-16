"use client";
import Link from "next/link";
import { ArrowRight, Check, Repeat2, Star } from "lucide-react";
import { PracticeSaveStatus, usePracticeResult } from "@/components/practice-result-provider";
import { RecordsNotice } from "@/features/auth/account-controls";
export default function Results() {
  const { result: r, access } = usePracticeResult();
  if (!r)
    return (
      <div className="completion-panel">
        <span className="eyebrow">YOUR FIRST SESSION</span>
        <h1>練習の結果</h1>
        <p>演奏練習を完了すると、その回の結果を確認できます。</p>
        <RecordsNotice />
        <Link className="button primary" href="/practice/">
          フレーズを選ぶ
          <ArrowRight size={16} />
        </Link>
      </div>
    );
  const interrupted = r.status === "interrupted";
  return (
    <div className="result-page page-enter">
      <div className="result-celebration">
        <span className="completion-icon">
          <Check size={37} />
        </span>
        <span className="eyebrow">{interrupted ? "PRACTICE SESSION" : "NICE SESSION!"}</span>
        <h1>{interrupted ? "今回は、ここまで。" : "今日も、一歩前へ。"}</h1>
        <p>{interrupted ? "途中で終了した練習の結果です。" : "最後まで取り組んだ自分に、小さな拍手を。"}</p>
      </div>
      <section className="result-summary">
        <span className={interrupted ? "pill peach" : "pill sage"}>
          <Check size={13} />
          {interrupted ? "途中終了" : "練習完了"}
        </span>
        <h2>{r.title}</h2>
        {(r.noteBeats === 1 || r.noteBeats === 0.5) && (
          <p className="small result-note-length">
            {r.noteBeats === 1 ? "4分音符" : "8分音符"}
          </p>
        )}
        <div className="result-stats">
          <div>
            <span>テンポ</span>
            <strong>
              {r.bpm}
              <small>BPM</small>
            </strong>
          </div>
          <div>
            <span>練習時間</span>
            <strong>
              {Math.floor(r.seconds / 60)}
              <small>分</small>
              {r.seconds % 60}
              <small>秒</small>
            </strong>
          </div>
          <div>
            <span>完奏回数</span>
            <strong>
              {r.cycles}
              <small>回</small>
            </strong>
          </div>
        </div>
        <PracticeSaveStatus />
        {access && <Link className="technique-link" href="/history/">練習履歴を見る <ArrowRight size={15}/></Link>}
      </section>
      <div className="result-encouragement">
        <Star size={21} />
        <p>
          次は少しテンポを落として、一音ずつ丁寧に。
          <br />
          <strong>「昨日より少しできた」を、積み重ねよう。</strong>
        </p>
      </div>
      <div className="button-row">
        <Link
          className="button primary"
          href={`/practice/?phrase=${r.phraseId}`}
        >
          <Repeat2 size={17} />
          もう一度練習する
        </Link>
        <Link className="button secondary" href="/">
          ホームへ戻る
          <ArrowRight size={17} />
        </Link>
      </div>
    </div>
  );
}
