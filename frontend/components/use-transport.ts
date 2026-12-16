"use client";
import { useCallback, useEffect, useRef, useState } from "react";
import type { TransportSample } from "@/lib/practice-session";
/** One elapsed-time clock drives both the visual guide and Web Audio look-ahead scheduler. */
export function useTransport(bpm: number, sound: boolean, meter = 4,
  observe?: (sample: TransportSample, running: boolean) => void,
) {
  const [running, setRunning] = useState(false),
    [elapsed, setElapsed] = useState(0),
    [audioError, setAudioError] = useState(false);
  const accumulated = useRef(0),
    epoch = useRef(0),
    audio = useRef<AudioContext | null>(null),
    soundRef = useRef(sound),
    nodes = useRef(new Set<OscillatorNode>()),
    alive = useRef(true),
    starting = useRef(false),
    revision = useRef(0);
  soundRef.current = sound;
  const pause = useCallback(() => {
    revision.current++;
    const now = performance.now();
    if (epoch.current) {
      accumulated.current += now - epoch.current;
      epoch.current = 0;
      setElapsed(accumulated.current);
    }
    const sample = { elapsed: accumulated.current, now, wall: Date.now() };
    observe?.(sample, false);
    setRunning(false);
    return sample;
  }, [observe]);
  const reset = useCallback(() => {
    revision.current++;
    setRunning(false);
    epoch.current = 0;
    accumulated.current = 0;
    setElapsed(0);
  }, []);
  const play = useCallback(async () => {
    if (starting.current || epoch.current) return;
    starting.current = true;
    const attempt = revision.current;
    try {
      if (!audio.current) audio.current = new AudioContext();
      await audio.current.resume();
      setAudioError(false);
    } catch {
      setAudioError(true);
    } finally {
      starting.current = false;
      if (alive.current && attempt === revision.current && !document.hidden) setRunning(true);
    }
  }, []);
  useEffect(() => {
    if (!running) return;
    epoch.current = performance.now();
    observe?.({elapsed: accumulated.current, now: epoch.current, wall: Date.now()}, true);
    let raf = 0;
    const step = 60000 / bpm;
    let nextBeat = Math.ceil(accumulated.current / step);
    const frame = () => {
      if (!epoch.current) return;
      const now = performance.now();
      const elapsed = accumulated.current + (now - epoch.current);
      observe?.({elapsed, now, wall: Date.now()}, true);
      setElapsed(elapsed);
      raf = requestAnimationFrame(frame);
    };
    raf = requestAnimationFrame(frame);
    const schedule = () => {
      const position = accumulated.current + performance.now() - epoch.current;
      while (nextBeat * step < position + 100) {
        const delay = nextBeat * step - position;
        if (
          soundRef.current &&
          audio.current &&
          audio.current.state === "running" &&
          delay >= -30
        ) {
          const ctx = audio.current;
          const at = ctx.currentTime + Math.max(0, delay / 1000);
          const osc = ctx.createOscillator(),
            gain = ctx.createGain();
          osc.type = "sine";
          osc.frequency.value = nextBeat % meter === 0 ? 1100 : 760;
          gain.gain.setValueAtTime(0, at);
          gain.gain.linearRampToValueAtTime(0.18, at + 0.002);
          gain.gain.exponentialRampToValueAtTime(0.001, at + 0.055);
          osc.connect(gain);
          gain.connect(ctx.destination);
          osc.start(at);
          osc.stop(at + 0.06);
          nodes.current.add(osc);
          osc.onended = () => {
            nodes.current.delete(osc);
            osc.disconnect();
            gain.disconnect();
          };
        }
        nextBeat++;
      }
    };
    schedule();
    const timer = setInterval(schedule, 25);
    return () => {
      cancelAnimationFrame(raf);
      clearInterval(timer);
      for (const node of nodes.current) {
        try {
          node.stop();
        } catch {}
      }
      nodes.current.clear();
    };
  }, [running, bpm, meter, observe]);
  useEffect(() => {
    const hide = () => {
      if (document.hidden) pause();
    };
    document.addEventListener("visibilitychange", hide);
    return () => document.removeEventListener("visibilitychange", hide);
  }, [pause]);
  useEffect(() => {
    alive.current = true;
    return () => {
      alive.current = false;
      audio.current?.close().catch(() => {});
      audio.current = null;
    };
  }, []);
  return { running, elapsed, play, pause, reset, audioError };
}
