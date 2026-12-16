export type SessionInput = Readonly<{
  id: string;
  practice_menu_id: string;
  bpm: number;
  duration_seconds: number;
  status: "completed" | "interrupted";
  started_at: string;
  ended_at: string;
}>;
export type PracticeSession = SessionInput & { created_at: string };
export type SessionPage = { items: PracticeSession[]; next_cursor: string | null };

export function isSessionID(id: string) {
  return /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/.test(id);
}

function moment(value: unknown, registered = false) {
  return (
    typeof value === "string" &&
    /^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(?:\.\d{1,6})?Z$/.test(value) &&
    (registered || value.length <= 24) &&
    Number.isFinite(Date.parse(value))
  );
}

export function isSession(value: unknown): value is PracticeSession {
  if (!value || typeof value !== "object") return false;
  const row = value as Partial<PracticeSession>;
  if (
    typeof row.id !== "string" ||
    !isSessionID(row.id) ||
    typeof row.practice_menu_id !== "string" ||
    row.practice_menu_id.length > 64 ||
    !/^[a-z0-9]+(-[a-z0-9]+)*$/.test(row.practice_menu_id) ||
    typeof row.bpm !== "number" ||
    !Number.isInteger(row.bpm) ||
    row.bpm < 30 ||
    row.bpm > 220 ||
    typeof row.duration_seconds !== "number" ||
    !Number.isInteger(row.duration_seconds) ||
    row.duration_seconds < 1 ||
    row.duration_seconds > 21600 ||
    (row.status !== "completed" && row.status !== "interrupted") ||
    !moment(row.started_at) ||
    !moment(row.ended_at) ||
    !moment(row.created_at, true)
  )
    return false;
  const elapsed = Date.parse(row.ended_at!) - Date.parse(row.started_at!);
  return elapsed >= row.duration_seconds * 1000 && elapsed <= 86400000;
}

export function sameRecording(a: SessionInput, b: SessionInput) {
  return (
    a.id === b.id &&
    a.practice_menu_id === b.practice_menu_id &&
    a.bpm === b.bpm &&
    a.duration_seconds === b.duration_seconds &&
    a.status === b.status &&
    Date.parse(a.started_at) === Date.parse(b.started_at) &&
    Date.parse(a.ended_at) === Date.parse(b.ended_at)
  );
}
