-- +goose Up
CREATE TABLE leadbass.users (
    id uuid PRIMARY KEY CHECK (id <> '00000000-0000-0000-0000-000000000000'),
    created_at timestamptz NOT NULL DEFAULT now() CHECK (isfinite(created_at))
);
ALTER TABLE leadbass.users ENABLE ROW LEVEL SECURITY;

CREATE TABLE leadbass.lessons (
    id integer PRIMARY KEY CHECK (id > 0),
    is_active boolean NOT NULL DEFAULT true
);

CREATE TABLE leadbass.practice_menus (
    id text PRIMARY KEY CHECK (char_length(id) BETWEEN 1 AND 64 AND id COLLATE "C" ~ '^[a-z0-9]+(-[a-z0-9]+)*$'),
    is_active boolean NOT NULL DEFAULT true
);

-- +goose Down
DROP TABLE leadbass.practice_menus, leadbass.lessons, leadbass.users;
