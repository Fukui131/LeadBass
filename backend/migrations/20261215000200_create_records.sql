-- +goose Up
CREATE TABLE leadbass.lesson_progress (
    user_id uuid NOT NULL REFERENCES leadbass.users(id) ON UPDATE RESTRICT ON DELETE CASCADE,
    lesson_id integer NOT NULL REFERENCES leadbass.lessons(id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    completed_at timestamptz NOT NULL DEFAULT now() CHECK (isfinite(completed_at)),
    PRIMARY KEY (user_id, lesson_id)
);
ALTER TABLE leadbass.lesson_progress ENABLE ROW LEVEL SECURITY;

CREATE TABLE leadbass.practice_sessions (
    user_id uuid NOT NULL REFERENCES leadbass.users(id) ON UPDATE RESTRICT ON DELETE CASCADE,
    id uuid NOT NULL CHECK (id <> '00000000-0000-0000-0000-000000000000'),
    practice_menu_id text NOT NULL REFERENCES leadbass.practice_menus(id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    bpm integer NOT NULL CHECK (bpm BETWEEN 30 AND 220),
    duration_seconds integer NOT NULL CHECK (duration_seconds BETWEEN 1 AND 21600),
    status text NOT NULL CHECK (status IN ('completed','interrupted')),
    started_at timestamptz NOT NULL CHECK (isfinite(started_at)),
    ended_at timestamptz NOT NULL CHECK (isfinite(ended_at)),
    created_at timestamptz NOT NULL DEFAULT now() CHECK (isfinite(created_at)),
    PRIMARY KEY (user_id, id),
    CONSTRAINT session_elapsed CHECK (ended_at > started_at AND ended_at - started_at <= interval '24 hours'),
    CONSTRAINT session_duration CHECK (duration_seconds <= extract(epoch FROM ended_at - started_at))
);
ALTER TABLE leadbass.practice_sessions ENABLE ROW LEVEL SECURITY;

CREATE INDEX practice_sessions_user_time_idx
    ON leadbass.practice_sessions (user_id, started_at DESC, id DESC);
CREATE INDEX practice_sessions_user_menu_time_idx
    ON leadbass.practice_sessions (user_id, practice_menu_id, started_at DESC, id DESC);

-- +goose Down
DROP TABLE leadbass.practice_sessions, leadbass.lesson_progress;
