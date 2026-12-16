-- Local, single-application Docker database only. Run via init-local.sh.
SELECT current_database() = :'target' AND current_user = 'leadbass'
   AND inet_server_port() = 5432
   AND CASE WHEN :'cluster' = 'development'
            THEN current_database() = 'leadbass' AND current_setting('cluster_name') = ''
                 AND current_setting('server_version_num')::int / 10000 = 18
            ELSE current_database() = 'leadbass_test' AND current_setting('cluster_name') = :'cluster'
                 AND current_setting('server_version_num')::int / 10000 = right(:'cluster', 2)::int
       END AS safe_target \gset
\if :safe_target
\else
    \echo 'Unexpected PostgreSQL target'
    DO $$ BEGIN RAISE EXCEPTION 'Unsafe target'; END $$;
\endif

BEGIN;
SET LOCAL search_path = pg_catalog;
SET LOCAL password_encryption = 'scram-sha-256';
SELECT pg_advisory_xact_lock(17482026) AS locked \gset
DO $$
BEGIN
    IF EXISTS (SELECT FROM pg_class WHERE relname = 'goose_db_version'
               AND relnamespace <> coalesce(to_regnamespace('leadbass'), 0)) THEN
        RAISE EXCEPTION 'Unexpected migration history outside leadbass';
    END IF;
    -- Do not change shared PUBLIC privileges on an unrelated cluster.
    IF EXISTS (SELECT FROM pg_roles WHERE rolcanlogin AND rolname NOT IN
               ('leadbass', 'leadbass_migrator', 'leadbass_api')) THEN
        RAISE EXCEPTION 'Review other logins before changing local database privileges';
    END IF;
    IF EXISTS (SELECT FROM pg_roles WHERE rolname IN ('leadbass_api','leadbass_migrator'))
       AND (NOT EXISTS (SELECT FROM pg_namespace WHERE nspname = 'leadbass'
                       AND nspowner = to_regrole('leadbass_migrator'))
            OR to_regrole('leadbass_api') IS NULL OR to_regrole('leadbass_migrator') IS NULL)
    THEN RAISE EXCEPTION 'Partial or unmanaged local roles'; END IF;
    IF EXISTS (SELECT FROM pg_namespace WHERE nspname = 'leadbass'
               AND nspowner IS DISTINCT FROM to_regrole('leadbass_migrator')) THEN
        RAISE EXCEPTION 'Unexpected schema owner';
    END IF;
END $$;

SELECT to_regrole('leadbass_migrator') IS NULL AS fresh \gset
\if :fresh
    CREATE ROLE leadbass_migrator LOGIN NOINHERIT;
    CREATE ROLE leadbass_api LOGIN NOINHERIT;
    \password leadbass_migrator
    \password leadbass_api
    CREATE SCHEMA leadbass AUTHORIZATION leadbass_migrator;
    ALTER ROLE leadbass_migrator IN DATABASE :"target" SET search_path = leadbass;
    ALTER ROLE leadbass_api IN DATABASE :"target" SET search_path = pg_catalog;
    ALTER ROLE leadbass_migrator IN DATABASE :"target" SET timezone = 'UTC';
    ALTER ROLE leadbass_api IN DATABASE :"target" SET timezone = 'UTC';
    REVOKE ALL ON DATABASE :"target" FROM PUBLIC;
    GRANT CONNECT ON DATABASE :"target" TO leadbass_api, leadbass_migrator;
    REVOKE ALL ON SCHEMA public FROM PUBLIC;
    REVOKE ALL ON SCHEMA leadbass FROM PUBLIC;
    ALTER DEFAULT PRIVILEGES FOR ROLE leadbass_migrator REVOKE ALL ON TABLES FROM PUBLIC;
    ALTER DEFAULT PRIVILEGES FOR ROLE leadbass_migrator REVOKE ALL ON SEQUENCES FROM PUBLIC;
    ALTER DEFAULT PRIVILEGES FOR ROLE leadbass_migrator REVOKE EXECUTE ON FUNCTIONS FROM PUBLIC;
\endif

DO $$
DECLARE r record;
BEGIN
    FOR r IN SELECT * FROM pg_roles WHERE rolname IN ('leadbass_api','leadbass_migrator') LOOP
        IF r.rolsuper OR r.rolbypassrls OR r.rolcreatedb OR r.rolcreaterole
           OR r.rolreplication OR r.rolinherit OR NOT r.rolcanlogin
           OR EXISTS (SELECT FROM pg_auth_members WHERE member = r.oid)
           OR NOT has_database_privilege(r.oid,current_database(),'CONNECT')
           OR has_database_privilege(r.oid,current_database(),'CREATE,TEMP')
           OR has_schema_privilege(r.oid,'public','USAGE,CREATE')
        THEN RAISE EXCEPTION 'Unsafe local role attributes or grants'; END IF;
    END LOOP;
    IF EXISTS (SELECT FROM pg_db_role_setting s, unnest(s.setconfig) AS v
               WHERE s.setrole='leadbass_api'::regrole AND v LIKE 'leadbass.user_id=%')
       OR EXISTS (SELECT FROM pg_class c WHERE c.relnamespace='leadbass'::regnamespace AND c.relkind='r'
                  AND (has_table_privilege('leadbass_api',c.oid,'UPDATE,DELETE,TRUNCATE,REFERENCES,TRIGGER')
                    OR has_any_column_privilege('leadbass_api',c.oid,'UPDATE,REFERENCES')
                    OR (c.relname IN ('lessons','practice_menus')
                        AND has_any_column_privilege('leadbass_api',c.oid,'INSERT'))
                    OR (c.relname='goose_db_version'
                        AND has_any_column_privilege('leadbass_api',c.oid,'SELECT,INSERT'))))
    THEN RAISE EXCEPTION 'Unsafe local API privileges or persistent user context'; END IF;
    IF EXISTS (SELECT FROM pg_namespace WHERE nspowner = 'leadbass_api'::regrole
                  OR has_schema_privilege('leadbass_api',oid,'CREATE'))
       OR EXISTS (SELECT FROM pg_class WHERE relowner = 'leadbass_api'::regrole)
       OR EXISTS (SELECT FROM pg_class WHERE relnamespace = 'leadbass'::regnamespace
                  AND relowner <> 'leadbass_migrator'::regrole)
       OR EXISTS (SELECT FROM pg_default_acl a, aclexplode(a.defaclacl) p
                  WHERE a.defaclrole = 'leadbass_migrator'::regrole AND p.grantee <> a.defaclrole)
    THEN RAISE EXCEPTION 'Unsafe object ownership or default privileges'; END IF;
END $$;
COMMIT;
