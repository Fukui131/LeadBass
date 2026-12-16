export type Summary = {
  timezone: string;
  total_seconds: number;
  session_count: number;
  today_seconds: number;
  week_seconds: number;
  month_seconds: number;
  streak_days: number;
  completed_lessons: number;
  active_lessons: number;
  completion_percent: number;
};

type Range = { from: string; to: string; timezone: string; unit: "day" | "week" | "month" };
export type PracticeTimeQuery = Range & { practice_menu_id?: string };
type Total = { duration_seconds: number; session_count: number };
export type PracticeTime = Range & {
  buckets: (Total & { from: string; to: string })[];
  by_menu: (Total & { practice_menu_id: string })[];
};

function fields(value: unknown, count: number) {
  return value !== null && typeof value === "object" && Object.keys(value).length === count;
}

function count(n: unknown): n is number {
  return typeof n === "number" && Number.isSafeInteger(n) && n >= 0;
}

function total(seconds: number, sessions: number) {
  return count(seconds) && count(sessions) && seconds >= sessions && seconds <= sessions * 21600;
}

export function isSummary(value: unknown, zone: string): value is Summary {
  if (!fields(value, 10)) return false;
  const r = value as Summary;
  return (
    r.timezone === zone &&
    total(r.total_seconds, r.session_count) &&
    count(r.streak_days) && r.streak_days <= r.session_count &&
    count(r.completed_lessons) && count(r.active_lessons) &&
    r.completed_lessons <= r.active_lessons &&
    r.completion_percent === (r.active_lessons ? Math.round(1000 * r.completed_lessons / r.active_lessons) / 10 : 0) &&
    [r.today_seconds, r.week_seconds, r.month_seconds].every((n) => count(n) && n <= r.total_seconds) &&
    r.today_seconds <= Math.min(r.week_seconds, r.month_seconds)
  );
}

// UTC arithmetic on date labels only. Never convert a bucket into the browser zone.
export function moveDay(day: string, offset: number) {
  const date = new Date(day + "T00:00:00Z");
  date.setUTCDate(date.getUTCDate() + offset);
  return date.toISOString().slice(0, 10);
}

function validDay(day: string) {
  return /^\d{4}-\d\d-\d\d$/.test(day) && !day.startsWith("0000") &&
    Number.isFinite(Date.parse(day)) && moveDay(day, 0) === day;
}

export function isPracticeTime(value: unknown, q: PracticeTimeQuery): value is PracticeTime {
  if (!fields(value, 6)) return false;
  const r = value as PracticeTime;
  if (
    r.timezone !== q.timezone || r.from !== q.from || r.to !== q.to || r.unit !== q.unit ||
    !validDay(r.from) || !validDay(r.to) || r.to <= r.from ||
    Date.parse(r.to) - Date.parse(r.from) > 366 * 86400000 ||
    !Array.isArray(r.buckets) || !Array.isArray(r.by_menu)
  ) return false;

  let day = r.from;
  let seconds = 0;
  let sessions = 0;
  for (const b of r.buckets) {
    if (!fields(b, 4) || b.from !== day || day >= r.to || !total(b.duration_seconds, b.session_count)) return false;
    do {
      day = moveDay(day, 1);
    } while (day < r.to && (
      (q.unit === "week" && new Date(day).getUTCDay() !== 1) ||
      (q.unit === "month" && !day.endsWith("-01"))
    ));
    if (b.to !== day) return false;
    seconds += b.duration_seconds;
    sessions += b.session_count;
  }

  let previous = "";
  for (const m of r.by_menu) {
    if (!fields(m, 3) || !total(m.duration_seconds, m.session_count) || !m.session_count ||
      typeof m.practice_menu_id !== "string" || m.practice_menu_id.length > 64 ||
      !/^[a-z0-9]+(-[a-z0-9]+)*$/.test(m.practice_menu_id) || m.practice_menu_id <= previous ||
      (q.practice_menu_id && m.practice_menu_id !== q.practice_menu_id)) return false;
    previous = m.practice_menu_id;
    seconds -= m.duration_seconds;
    sessions -= m.session_count;
  }
  return day === r.to && seconds === 0 && sessions === 0;
}
