"use client";
import Link from "next/link";
import { useRef, useState } from "react";
import {
  ArrowLeft,
  ArrowRight,
  Check,
  Lightbulb,
  Hand,
  BookOpen,
} from "lucide-react";
import { lessons } from "@/lib/content";
import { useAuth } from "@/features/auth/auth-provider";
import { ProgressStatus, SaveStatus, useLessonProgress } from "@/features/lessons/progress";
import { BassArt } from "./bass-art";
import { Fretboard, TabScore } from "./fretboard";
import { TechniqueDiagram } from "./technique-diagram";
export function LessonDetail({ id }: { id: number }) {
  const index = lessons.findIndex((l) => l.id === id);
  const lesson = lessons[index];
  const nextLesson = lessons[index + 1];
  const [step, setStep] = useState(0);
  const progress = useLessonProgress();
  const { account } = useAuth();
  const scope = account?.signal ?? null;
  const [startedWith, setStartedWith] = useState(scope);
  const [finishedFor, setFinishedFor] = useState<AbortSignal | null | undefined>();
  const finished = finishedFor === scope;
  const canSave = !!scope && scope === startedWith && !scope.aborted;
  const saving = progress.saves.get(id) === "saving";
  if (finishedFor !== undefined && !finished) setFinishedFor(undefined);
  const readingTop = useRef<HTMLDivElement>(null);
  const lastStep = lesson.steps.length - 1;
  const current = lesson.steps[step];
  function moveToStep(nextStep: number) {
    setStep(nextStep);
    readingTop.current?.focus();
  }
  function advance() {
    if (step === lastStep) {
      if (finished || saving) return;
      setFinishedFor(scope);
      if (canSave) void progress.store?.save(id);
    } else {
      moveToStep(step + 1);
    }
  }
  return (
    <div className="lesson-detail page-enter">
      <Link className="back-link" href="/lessons/">
        <ArrowLeft size={15} /> レッスン一覧へ
      </Link>
      <div className="page-heading">
        <div>
          <span className="eyebrow">
            LESSON {String(index + 1).padStart(2, "0")} /{" "}
            {String(lessons.length).padStart(2, "0")}
            {lesson.technique && ` · ${lesson.technique.level}`}
          </span>
          <h1>{lesson.title}</h1>
          <p>{lesson.subtitle}</p>
        </div>
        <span className="pill peach">約{lesson.minutes}分</span>
      </div>
      {!finished && <ProgressStatus progress={progress} />}
      {scope && !canSave && (
        <div className="progress-status">
          この回は保存されません。今のアカウントで記録するには、
          <button type="button" onClick={() => {
            setStartedWith(scope);
            setFinishedFor(undefined);
            moveToStep(0);
          }}>最初から始め直す</button>
        </div>
      )}
      {!finished && progress.items.has(id) && (
        <p className="progress-status"><Check size={15} aria-hidden />完了済みのレッスンです。</p>
      )}
      {finished ? (
        <section className="completion-panel">
          <span className="completion-icon">
            <Check size={35} />
          </span>
          <span className="eyebrow">ONE STEP FORWARD</span>
          <h2>またひとつ、できることが増えた。</h2>
          <p>「{lesson.title}」を完了しました。</p>
          {canSave && <SaveStatus progress={progress} id={id} />}
          <div className="button-row">
            <Link
              className="button primary"
              href={nextLesson ? `/lessons/${nextLesson.id}/` : "/practice/"}
            >
              {nextLesson ? "次のレッスンへ" : "演奏練習へ"}
              <ArrowRight size={16} />
            </Link>
            <Link className="button secondary" href="/">
              ホームへ戻る
            </Link>
          </div>
        </section>
      ) : (
        <div className="lesson-reading">
          <div className="reading-top" ref={readingTop} tabIndex={-1}>
            <span aria-live="polite">
              <BookOpen size={17} /> STEP {step + 1} / {lesson.steps.length}
            </span>
            <div className="step-bars" aria-hidden="true">
              {lesson.steps.map((section, i) => (
                <i key={section.title} className={i <= step ? "filled" : ""} />
              ))}
            </div>
          </div>
          {current.visual && (
            <div className={`lesson-visual ${lesson.theme}`}>
              {current.visual === "bass" ? (
                <>
                  <BassArt />
                  <div className="part-labels">
                    <span>01 ヘッド</span>
                    <span>02 ネック・指板</span>
                    <span>03 ボディ</span>
                  </div>
                </>
              ) : current.visual === "tab" ? (
                <TabScore
                  compact
                  notes={[
                    { string: 4, fret: 0, beats: 1 },
                    { string: 4, fret: 2, beats: 1 },
                    { string: 4, fret: 3, beats: 1 },
                    { string: 3, fret: 0, beats: 1 },
                  ]}
                  active={2}
                />
              ) : current.visual === "strings" ? (
                <Fretboard string={4} fret={3} />
              ) : current.visual === "rhythm" ? (
                <div className="rhythm-visual">
                  {[1, 2, 3, 4].map((n) => (
                    <div key={n}>
                      <span>♩</span>
                      <strong>{n}</strong>
                    </div>
                  ))}
                  <p>1 · 2 · 3 · 4　/　ゆっくり、一定のリズムで</p>
                </div>
              ) : current.visual === "hand" ? (
                <div className="hand-visual">
                  <Hand size={86} strokeWidth={1} />
                  <div>
                    <strong>リラックスして、やさしく。</strong>
                    <span>肩の力を抜く → 手首を自然に → 指先で触れる</span>
                  </div>
                </div>
              ) : (
                <TechniqueDiagram visual={current.visual} />
              )}
            </div>
          )}
          <article>
            <h2>{current.title}</h2>
            <p>{current.text}</p>
            {current.points && (
              <ol className="lesson-points">
                {current.points.map((point) => (
                  <li key={point}>{point}</li>
                ))}
              </ol>
            )}
            <div className="lesson-tip">
              <Lightbulb size={21} />
              <div>
                <strong>やってみよう</strong>
                <p>{current.tip}</p>
              </div>
            </div>
            {lesson.technique && step === 0 && (
              <Link
                className="technique-link"
                href="/lessons/#technique-comparison"
              >
                3つの奏法を比べる <ArrowRight size={15} />
              </Link>
            )}
          </article>
          <div className="reading-controls">
            <button
              className="button secondary"
              disabled={step === 0}
              onClick={() => moveToStep(step - 1)}
            >
              <ArrowLeft size={16} />
              前へ
            </button>
            <span className="small muted">
              {step + 1} / {lesson.steps.length} ステップ
            </span>
            <button className="button primary" disabled={step === lastStep && saving} onClick={advance}>
              {step === lastStep ? "レッスンを完了" : "次のステップ"}
              {step === lastStep ? <Check size={17} /> : <ArrowRight size={17} />}
            </button>
          </div>
        </div>
      )}
    </div>
  );
}
