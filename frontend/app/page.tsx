"use client";
import Link from "next/link";
import {
  ArrowRight,
  BookOpen,
  Clock3,
  Guitar,
  Lightbulb,
  MoveUpRight,
  Timer,
} from "lucide-react";
import { BassArt } from "@/components/bass-art";
import { HomeStatistics } from "@/features/statistics/home-statistics";
import { RecordsNotice } from "@/features/auth/account-controls";
import { lessons } from "@/lib/content";
export default function Home() {
  const firstLesson = lessons[0];
  return (
    <div className="home-page page-enter">
      <div className="page-heading">
        <div>
          <div className="eyebrow">YOUR BASS JOURNEY</div>
          <h1>
            さあ、今日も音を楽しもう<span className="title-dot">。</span>
          </h1>
          <p>1日5分から。あなたのペースで、一歩ずつ。</p>
        </div>
        <span className="date-pill">
          <span className="tiny-dot" />
          初心者コース
        </span>
      </div>
      <section className="hero">
        <div className="hero-content">
          <span className="hero-tag">
            <span /> HELLO, NEW BASSIST
          </span>
          <h2>
            はじめの一音、
            <br />
            自分のペースで。
          </h2>
          <p>
            弦に触れる。音を出す。少しずつ、できることが増えていく。
            <br className="desktop-break" />
            ベースとの毎日を、ここからはじめよう。
          </p>
          <Link className="button dark" href={`/lessons/${firstLesson.id}/`}>
            最初のレッスンをはじめる
            <ArrowRight size={17} />
          </Link>
          <span className="hero-foot">
            <Clock3 size={13} /> まずは3分。
          </span>
        </div>
        <BassArt className="hero-art" />
        <span className="hero-number">01 / YOUR FIRST NOTE</span>
      </section>
      <div className="dashboard-columns">
        <div>
          <div className="section-heading">
            <h2>今日のレッスン</h2>
            <Link href="/lessons/">
              すべて見る <ArrowRight size={15} />
            </Link>
          </div>
          <Link className="next-lesson" href={`/lessons/${firstLesson.id}/`}>
            <div className="lesson-art">
              <BookOpen size={43} strokeWidth={1.2} />
              <span>
                LESSON {String(firstLesson.id).padStart(2, "0")}
              </span>
              <div className="lesson-art-lines">
                <i />
                <i />
                <i />
              </div>
            </div>
            <div className="next-lesson-content">
              <span className="pill peach">
                ここからはじめよう
              </span>
              <h3>{firstLesson.title}</h3>
              <p>{firstLesson.subtitle}</p>
              <div className="lesson-meta">
                <span>
                  <Clock3 size={14} />
                  {firstLesson.minutes}分
                </span>
                <span>{firstLesson.steps.length}ステップ</span>
                <span className="round-arrow">
                  <ArrowRight size={17} />
                </span>
              </div>
            </div>
          </Link>
          <div className="section-heading explore-heading">
            <h2>気になることから、やってみよう</h2>
          </div>
          <div className="explore-grid">
            <Link href="/practice/" className="explore-card">
              <div className="explore-top">
                <span className="feature-icon sage">
                  <Guitar size={24} />
                </span>
                <MoveUpRight size={17} />
              </div>
              <h3>演奏練習</h3>
              <p>
                指板を道しるべに、
                <br />
                最初のフレーズを弾こう。
              </p>
              <span className="card-link">
                フレーズを選ぶ <ArrowRight size={14} />
              </span>
            </Link>
            <Link href="/metronome/" className="explore-card">
              <div className="explore-top">
                <span className="feature-icon peach">
                  <Timer size={24} />
                </span>
                <MoveUpRight size={17} />
              </div>
              <h3>メトロノーム</h3>
              <p>
                ゆっくり、一定のリズムで。
                <br />
                音の流れを感じよう。
              </p>
              <span className="card-link">
                リズムを刻む <ArrowRight size={14} />
              </span>
            </Link>
          </div>
        </div>
        <aside className="dashboard-right">
          <section className="progress-card">
            <div className="section-heading">
              <h2>学習マップ</h2>
            </div>
            <p className="small muted">
              {lessons.length}のレッスンで、はじめての演奏へ。
            </p>
            <div className="learning-map">
              {[
                {
                  n: 1,
                  title: "ベースと仲よくなろう",
                  sub: "楽器の基本・構え方",
                },
                {
                  n: 3,
                  title: "音と指板を知ろう",
                  sub: "弦・フレット・音の出し方",
                },
                {
                  n: 8,
                  title: "3つの奏法を試そう",
                  sub: "ピック・ツーフィンガー・スラップ",
                },
                {
                  n: 5,
                  title: "譜面とリズムで弾こう",
                  sub: "TAB譜・リズム・フレーズ練習",
                },
              ].map((item, i) => (
                <Link key={item.n} href={`/lessons/${item.n}/`} className="map-step">
                  <span className="map-node">{String(i + 1).padStart(2, "0")}</span>
                  <div>
                    <strong>{item.title}</strong>
                    <span>{item.sub}</span>
                  </div>
                </Link>
              ))}
            </div>
          </section>
          <section className="tip-card">
            <span className="tip-title">
              <Lightbulb size={17} /> ONE LITTLE TIP
            </span>
            <h3>速さよりも、心地よさ。</h3>
            <p>
              最初はゆっくりで大丈夫。
              <br />
              ひとつの音を丁寧に鳴らすことが、
              <br />
              気持ちのいい演奏につながります。
            </p>
            <span className="tip-scribble">one note at a time.</span>
          </section>
        </aside>
      </div>
      <section className="history-section" id="records">
        <div className="section-heading">
          <h2>学習進捗・練習履歴</h2>
        </div>
        <HomeStatistics />
        <RecordsNotice statistics />
      </section>
    </div>
  );
}
