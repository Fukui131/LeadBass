"use client";
import Link from "next/link";
import { ArrowRight, BookOpen, Check, Clock3 } from "lucide-react";
import { ProgressStatus, SaveStatus, useLessonProgress } from "@/features/lessons/progress";
import { lessons } from "@/lib/content";
export default function Lessons() {
  const progress = useLessonProgress();
  return (
    <div className="page-enter">
      <div className="page-heading">
        <div>
          <span className="eyebrow">LEARN THE BASICS</span>
          <h1>ベースと、仲よくなろう。</h1>
          <p>知る、試す、弾いてみる。{lessons.length}のレッスン。</p>
        </div>
      </div>
      <div className="course-banner">
        <BookOpen size={29} />
        <div>
          <h3>はじめてのベースコース</h3>
          <p>
            楽器のことから最初のフレーズまで。好きなレッスンから復習もできます。
          </p>
          <a className="technique-link" href="#technique-comparison">
            3つの奏法を比べる <ArrowRight size={15} />
          </a>
        </div>
      </div>
      <ProgressStatus progress={progress} />
      <div className="lesson-list">
        {lessons.map((l, i) => (
          <div key={l.id}>
            <Link className="lesson-row" href={`/lessons/${l.id}/`}>
              <div className={`lesson-number ${l.theme}`}>
                {String(i + 1).padStart(2, "0")}
              </div>
              <div className="lesson-row-text">
                <span className="eyebrow">
                  LESSON {String(i + 1).padStart(2, "0")}
                  {l.technique && ` · ${l.technique.level}`}
                </span>
                {progress.items.has(l.id) ? (
                  <span className="lesson-state complete"><Check size={13} aria-hidden />完了済み</span>
                ) : progress.status === "ready" && !progress.saves.has(l.id) ? (
                  <span className="lesson-state">未完了</span>
                ) : null}
                <h2>{l.title}</h2>
                <p>{l.subtitle}</p>
              </div>
              <span className="lesson-duration">
                <Clock3 size={14} />
                {l.minutes}分
              </span>
              <ArrowRight size={20} />
            </Link>
            {progress.saves.has(l.id) && progress.saves.get(l.id) !== "saved" && (
              <SaveStatus progress={progress} id={l.id} />
            )}
          </div>
        ))}
      </div>
      <section
        className="technique-comparison"
        id="technique-comparison"
        aria-labelledby="technique-comparison-title"
      >
        <h2 id="technique-comparison-title">3つの奏法の違い</h2>
        <table aria-labelledby="technique-comparison-title">
          <thead>
            <tr>
              <th scope="col">奏法</th>
              <th scope="col">弾き方と音の特徴</th>
            </tr>
          </thead>
          <tbody>
            {lessons.map((lesson) => (
              lesson.technique && (
                <tr key={lesson.id}>
                  <th scope="row">
                    <Link href={`/lessons/${lesson.id}/`}>{lesson.title}</Link>
                    <span className={`pill ${lesson.theme}`}>
                      {lesson.technique.level}
                    </span>
                  </th>
                  <td>{lesson.technique.comparison}</td>
                </tr>
              )
            ))}
          </tbody>
        </table>
      </section>
      <div className="notice">
        <BookOpen size={18} />{" "}
        楽器がなくても学べます。演奏練習に進むときに、ベースを用意してください。
      </div>
    </div>
  );
}
