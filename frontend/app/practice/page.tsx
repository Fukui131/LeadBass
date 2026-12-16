"use client";
import { useCallback, useEffect, useEffectEvent, useMemo, useRef, useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import {
  ArrowLeft,
  ArrowRight,
  Check,
  Clock3,
  Guitar,
  Info,
  Pause,
  Play,
  Repeat2,
  RotateCcw,
  Volume2,
  VolumeX,
} from "lucide-react";
import { phrases, type Phrase, type PracticeNoteBeats } from "@/lib/content";
import { clampBpm, phraseBeats, timeline } from "@/lib/music";
import { Fretboard, TabScore } from "@/components/fretboard";
import { usePracticeResult } from "@/components/practice-result-provider";
import { beginPractice, type TransportSample } from "@/lib/practice-session";
import { useTransport } from "@/components/use-transport";
import { TempoInput } from "@/components/tempo-input";
export default function Practice() {
  const [selected, setSelected] = useState<Phrase | null>(null);
  useEffect(() => {
    const id = new URLSearchParams(window.location.search).get("phrase");
    if (id) setSelected(phrases.find((p) => p.id === id) ?? null);
  }, []);
  return (
    <div className="page-enter">
      {selected ? (
        <Player phrase={selected} onBack={() => setSelected(null)} />
      ) : (
        <>
          <div className="page-heading">
            <div>
              <span className="eyebrow">MAKE YOUR FIRST GROOVE</span>
              <h1>ベースを持って、弾いてみよう。</h1>
              <p>光るTAB譜と指板をガイドに。あせらず、あなたのテンポで。</p>
            </div>
            <div className="practice-links">
              <span className="date-pill"><Guitar size={16} />実物のベースで練習</span>
              <Link href="/history/" className="technique-link">練習履歴を見る <ArrowRight size={15}/></Link>
            </div>
          </div>
          <div className="practice-intro">
            <div className="intro-icon">
              <Guitar size={37} strokeWidth={1.4} />
            </div>
            <div>
              <h3>見る → 押さえる → 音にする。</h3>
              <p>
                TAB譜と指板のハイライトが、次の一音を教えてくれます。
                <br />
                4拍のカウントに続いて、演奏をはじめましょう。
              </p>
            </div>
            <span className="practice-intro-note">YOUR FIRST SESSION</span>
          </div>
          <div className="section-heading">
            <h2>今日は、どのフレーズにする？</h2>
            <span className="small muted">{phrases.length}つの練習メニュー</span>
          </div>
          <div className="phrase-grid">
            {phrases.map((p, i) => (
              <button
                className="phrase-card"
                key={p.id}
                onClick={() => {
                  setSelected(p);
                  window.scrollTo({ top: 0, behavior: "instant" });
                }}
              >
                <div className={`phrase-preview ${p.color}`}>
                  <span className="eyebrow">
                    PHRASE {String(i + 1).padStart(2, "0")}
                  </span>
                  <div className="mini-tab">
                    {p.notes
                      .filter((note) => !note.rest)
                      .slice(0, 8)
                      .map((n, j) => (
                        <span key={j}>{n.fret}</span>
                      ))}
                  </div>
                  <span className="phrase-play">
                    <Play size={19} fill="currentColor" />
                  </span>
                </div>
                <div className="phrase-info">
                  <span className={`pill ${p.color}`}>{p.level}</span>
                  <h2>{p.title}</h2>
                  <p>{p.subtitle}</p>
                  <div>
                    <span>
                      <Clock3 size={14} />
                      {p.bpm} BPM
                    </span>
                    <span>
                      {p.scaleTip
                        ? `${p.notes.filter((note) => !note.rest).length}音`
                        : `${phraseBeats(p.notes) / 4}小節`}
                      ・4/4拍子
                    </span>
                    <ArrowRight size={18} />
                  </div>
                </div>
              </button>
            ))}
          </div>
          <div className="notice">
            <Info size={18} />
            ガイドに合わせて実物のベースを弾く練習です。音声の取得や演奏の自動判定は行いません。
          </div>
        </>
      )}
    </div>
  );
}
function Player({ phrase, onBack }: { phrase: Phrase; onBack: () => void }) {
  const [bpm, setBpm] = useState(phrase.bpm),
    [sound, setSound] = useState(true),
    [loop, setLoop] = useState(false),
    [lastCycle, setLastCycle] = useState(0),
    [noteBeats, setNoteBeats] = useState<PracticeNoteBeats>(1);
  const attempt = useRef<ReturnType<typeof beginPractice> | null>(null);
  const observe = useCallback((sample: TransportSample, running: boolean) => {
    attempt.current?.observe(sample, running);
  }, []);
  const transport = useTransport(bpm, sound, 4, observe);
  const { showResult, access } = usePracticeResult();
  const [startedWith, setStartedWith] = useState<AbortSignal | null | undefined>();
  const activeOwner = access?.signal ?? null;
  const changed = startedWith !== undefined && startedWith !== activeOwner;
  const net = transport.elapsed - 240000 / bpm;
  const router = useRouter();
  const finished = useRef(false);
  const notes = useMemo(
    () =>
      noteBeats === 1
        ? phrase.notes
        : phrase.notes.map((note) =>
            note.rest ? note : { ...note, beats: noteBeats },
          ),
    [phrase.notes, noteBeats],
  );
  const loopRest = phrase.loopRest;
  const score = useMemo(
    () => (loop && loopRest ? [...notes, loopRest] : notes),
    [notes, loop, loopRest],
  );
  const frame = timeline(
    notes,
    transport.elapsed,
    bpm,
    loop,
    loopRest && { rest: loopRest, lastCycle },
  );
  const event = score[frame.index];
  const note = event.rest ? undefined : event;
  const showNote = !event.rest && (transport.elapsed === 0 || !frame.countdown);
  const completedCycles = frame.cycle + Number(frame.index === notes.length);
  const noteCount = notes.filter((event) => !event.rest).length;
  const noteNumber = notes
    .slice(0, frame.index + 1)
    .filter((event) => !event.rest).length;
  function finish(status: "completed" | "interrupted" = "completed") {
    if (finished.current || !attempt.current || (status === "completed" && completedCycles === 0)) return;
    finished.current = true;
    const end = attempt.current.finish(transport.pause(), status, access);
    if (!end) return;
    showResult({
        ...end,
        phraseId: phrase.id,
        title: phrase.title,
        bpm,
        cycles: completedCycles,
        noteBeats: phrase.scaleTip ? noteBeats : undefined,
      }, attempt.current.owner);
    router.push("/results/");
  }
  const finishOnLastNote = useEffectEvent(finish);
  useEffect(() => {
    if (frame.finished) finishOnLastNote();
  }, [frame.finished]);
  function resetPractice() {
    transport.reset();
    setLastCycle(0);
    finished.current = false;
    attempt.current = null;
    setStartedWith(undefined);
  }
  function changeBpm(value: number) {
    resetPractice();
    setBpm(clampBpm(value));
  }
  return (
    <>
      <button className="back-link" onClick={onBack}>
        <ArrowLeft size={15} /> フレーズ一覧へ
      </button>
      <div className="page-heading">
        <div>
          <span className="eyebrow">PRACTICE STUDIO</span>
          <h1>{phrase.title}</h1>
          <p>{phrase.subtitle}</p>
        </div>
        <span className={`pill ${phrase.color}`}>{phrase.level}</span>
      </div>
      <div className="player-layout">
        <section className={`player-main${phrase.scaleTip ? " scale-practice" : ""}`}>
          <div className="score-panel">
            <div className="section-heading">
              <h2>TAB譜</h2>
              <span className="small muted">
                {phrase.scaleTip
                  ? `${noteCount}音`
                  : `${phraseBeats(notes) / 4}小節`}{" "}
                / 4拍子
              </span>
            </div>
            <div className="player-status" aria-live="polite">
              {transport.elapsed === 0 ? (
                "準備ができたら、練習スタート。"
              ) : frame.countdown ? (
                <>
                  カウントイン <strong>{frame.countdown}</strong>
                </>
              ) : event.rest ? (
                <span className="practice-rest-status">{event.beats}拍休み</span>
              ) : transport.running ? (
                "ハイライトに合わせて、弾いてみよう。"
              ) : (
                "一時停止中。指の位置を確認しよう。"
              )}
            </div>
            {phrase.scaleTip && (
              <dl className="practice-fingering">
                <div>
                  <dt>音名</dt>
                  <dd>{(showNote && note?.fingering?.name) || "—"}</dd>
                </div>
                <div>
                  <dt>推奨する指</dt>
                  <dd>{(showNote && note?.fingering?.finger) || "—"}</dd>
                </div>
              </dl>
            )}
            {phrase.positionGuide && (
              <p className="position-hint">
                {(showNote && note?.fingering?.positionHint) ||
                  "左手は2〜5Fの基本ポジション。"}
              </p>
            )}
            <TabScore notes={score} active={showNote ? frame.index : -1} />
            <div className="score-progress">
              <div style={{ width: `${frame.progress * 100}%` }} />
            </div>
            <div className="score-footer">
              <span>
                <span className="active-dot" />
                いま弾く音
              </span>
              <span>
                {loop ? `${frame.cycle + 1}回目` : "1フレーズ"} ·{" "}
                {frame.countdown
                  ? transport.elapsed === 0
                    ? "準備中"
                    : "カウント中"
                  : `${noteNumber} / ${noteCount} 音`}
              </span>
            </div>
          </div>
          <div className="board-panel">
            <div className="section-heading">
              <h2>指板ガイド</h2>
              <span className="small muted">左がヘッド側</span>
            </div>
            <Fretboard
              string={note?.string}
              fret={note?.fret}
              showActive={showNote}
            />
            <p className="small muted board-help">
              {phrase.scaleTip
                ? "1フレット1フィンガー。2〜5フレットを、人差し指・中指・薬指・小指の順で担当します。"
                : "数字の位置のフレットを押さえよう。「0」は開放弦です。"}
            </p>
            {phrase.positionGuide && (
              <p className="board-help">{phrase.positionGuide}</p>
            )}
          </div>
          <div className="player-controls">
            <button
              className="icon-button"
              aria-label="最初に戻す"
              onClick={resetPractice}
            >
              <RotateCcw size={20} />
            </button>
            <button
              className="button primary play-button"
              onClick={() => {
                if (transport.running) {
                  transport.pause();
                } else {
                  if (!attempt.current) {
                    attempt.current = beginPractice(phrase.id, bpm, access);
                    setStartedWith(activeOwner);
                  }
                  transport.play();
                }
              }}
            >
              {transport.running ? (
                <Pause size={20} fill="currentColor" />
              ) : (
                <Play size={20} fill="currentColor" />
              )}
              {transport.running
                ? "一時停止"
                : transport.elapsed > 0
                  ? "練習を再開"
                  : "練習スタート"}
            </button>
            <button
              className={`icon-button ${loop ? "on" : ""}`}
              aria-label="繰り返し"
              aria-pressed={loop}
              onClick={() => {
                if (loop && loopRest) setLastCycle(frame.cycle);
                setLoop(!loop);
              }}
            >
              <Repeat2 size={21} />
            </button>
          </div>
          {loop && completedCycles > 0 && (
            <button className="finish-loop button secondary" onClick={() => finish()}>
              <Check size={17} />
              練習を終えて結果を見る（{completedCycles}回完奏）
            </button>
          )}
          {startedWith !== undefined && !frame.finished && (
            <div className="session-controls">
              {changed && <p role="status">ログイン状態が変わったため、この回は保存されません。記録するには最初から始めてください。</p>}
              <div>
                <button type="button" disabled={net < 1000} onClick={() => finish("interrupted")}>
                  {access && !changed ? "保存して終了" : "途中で終了して結果を見る"}
                </button>
                <button type="button" onClick={resetPractice}>保存せずに中断</button>
              </div>
              {net < 1000 && <p>カウントイン後、1秒以上練習すると途中終了できます。</p>}
            </div>
          )}
          <p className="center small muted">
            {loop
              ? "繰り返し ON · 1回弾き終わると終了ボタンが表示されます。"
              : "最後まで弾くと、自動で結果画面に進みます。"}
          </p>
        </section>
        <aside className="practice-settings">
          <span className="eyebrow">YOUR PACE</span>
          <h2>テンポを決めよう</h2>
          <div className="bpm-adjust">
            <button
              aria-label="BPMを5下げる"
              disabled={transport.running}
              onClick={() => changeBpm(bpm - 5)}
            >
              −
            </button>
            <label>
              <TempoInput
                label="練習BPM"
                value={bpm}
                disabled={transport.running}
                onCommit={changeBpm}
              />
              <span>BPM</span>
            </label>
            <button
              aria-label="BPMを5上げる"
              disabled={transport.running}
              onClick={() => changeBpm(bpm + 5)}
            >
              ＋
            </button>
          </div>
          <input
            className="tempo-range"
            aria-label="練習テンポ"
            type="range"
            min="30"
            max="220"
            value={bpm}
            disabled={transport.running}
            onChange={(e) => changeBpm(Number(e.target.value))}
          />
          <div className="range-labels">
            <span>30</span>
            <span>220</span>
          </div>
          <div className="beat-dots">
            {[0, 1, 2, 3].map((n) => (
              <span
                key={n}
                className={
                  transport.running && frame.beat === n ? "active" : ""
                }
              >
                {n + 1}
              </span>
            ))}
          </div>
          <button
            className="sound-toggle"
            onClick={() => setSound((v) => !v)}
            aria-pressed={sound}
          >
            {sound ? <Volume2 size={19} /> : <VolumeX size={19} />}クリック音
            <span className={`toggle ${sound ? "enabled" : ""}`} />
          </button>
          {phrase.scaleTip && (
            <fieldset
              className="note-length-options"
              disabled={transport.running}
            >
              <legend>音符の長さ</legend>
              {([1, 0.5] as const).map((beats) => (
                <label key={beats}>
                  <input
                    type="radio"
                    name="practice-note-length"
                    checked={noteBeats === beats}
                    onChange={() => {
                      resetPractice();
                      setNoteBeats(beats);
                    }}
                  />
                  {beats === 1 ? "4分音符" : "8分音符"}
                </label>
              ))}
            </fieldset>
          )}
          <div className="settings-tip">
            <strong>まずは、ゆっくり。</strong>
            <p>
              {phrase.scaleTip ??
                "弾きにくいときはBPMを下げてみよう。テンポを変えると、最初から練習できます。"}
            </p>
            {phrase.scaleTip && (
              <p>BPMや音符の長さを変えると、先頭に戻ります。</p>
            )}
          </div>
          {transport.audioError && (
            <p className="small">
              クリック音を利用できません。拍の表示に合わせて練習できます。
            </p>
          )}
          <p className="small muted">画面を離れると自動で一時停止します。</p>
        </aside>
      </div>
    </>
  );
}
