-- +goose Up
CREATE POLICY read_own ON leadbass.users FOR SELECT TO leadbass_api
    USING (id = (SELECT NULLIF(current_setting('leadbass.user_id', true), '')::uuid));
CREATE POLICY insert_own ON leadbass.users FOR INSERT TO leadbass_api
    WITH CHECK (id = (SELECT NULLIF(current_setting('leadbass.user_id', true), '')::uuid));

CREATE POLICY read_own ON leadbass.lesson_progress FOR SELECT TO leadbass_api
    USING (user_id = (SELECT NULLIF(current_setting('leadbass.user_id', true), '')::uuid));
CREATE POLICY insert_own ON leadbass.lesson_progress FOR INSERT TO leadbass_api
    WITH CHECK (user_id = (SELECT NULLIF(current_setting('leadbass.user_id', true), '')::uuid));

CREATE POLICY read_own ON leadbass.practice_sessions FOR SELECT TO leadbass_api
    USING (user_id = (SELECT NULLIF(current_setting('leadbass.user_id', true), '')::uuid));
CREATE POLICY insert_own ON leadbass.practice_sessions FOR INSERT TO leadbass_api
    WITH CHECK (user_id = (SELECT NULLIF(current_setting('leadbass.user_id', true), '')::uuid));

REVOKE ALL ON SCHEMA leadbass FROM PUBLIC;
REVOKE ALL ON ALL TABLES IN SCHEMA leadbass FROM PUBLIC;
GRANT USAGE ON SCHEMA leadbass TO leadbass_api;
GRANT SELECT (id), INSERT (id) ON leadbass.users TO leadbass_api;
GRANT SELECT (id, is_active) ON leadbass.lessons, leadbass.practice_menus TO leadbass_api;
GRANT SELECT, INSERT (user_id, lesson_id) ON leadbass.lesson_progress TO leadbass_api;
GRANT SELECT, INSERT (user_id, id, practice_menu_id, bpm, duration_seconds, status, started_at, ended_at)
    ON leadbass.practice_sessions TO leadbass_api;

-- +goose Down
REVOKE USAGE ON SCHEMA leadbass FROM leadbass_api;
REVOKE ALL ON leadbass.users, leadbass.lessons, leadbass.practice_menus,
    leadbass.lesson_progress, leadbass.practice_sessions FROM leadbass_api;
DROP POLICY read_own ON leadbass.users;
DROP POLICY insert_own ON leadbass.users;
DROP POLICY read_own ON leadbass.lesson_progress;
DROP POLICY insert_own ON leadbass.lesson_progress;
DROP POLICY read_own ON leadbass.practice_sessions;
DROP POLICY insert_own ON leadbass.practice_sessions;
