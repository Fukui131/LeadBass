# goose マイグレーション

`YYYYMMDDHHMMSS_description.sql` ごとに `-- +goose Up` と `-- +goose Down` を記述する。適用済みの版は編集しない。

|適用順|内容|
|---|---|
|[20261215000100](20261215000100_create_owners_and_catalog.sql)|users と台帳2表|
|[20261215000200](20261215000200_create_records.sql)|子2表、FK、制約、履歴索引|
|[20261215000300](20261215000300_seed_catalog.sql)|レッスン10件と練習メニュー6件の ID|
|[20261215000400](20261215000400_api_access.sql)|RLS ポリシーと API の列権限|

前提は [ローカル初期設定](../scripts/roles.sql) が作成するロールと専用スキーマ。ルートで `make setup` → `make db-init` → `make migrate-status` → `make migrate-up`。起動時の自動適用なし。移行用の leadbass_migrator が `leadbass.goose_db_version` を所有する。status は未作成時にも読み取りだけで動く。

全段の Down・再適用は `make test-db-all` の一時 Docker DB で試験する。通常の `make migrate-down` は安全のため既定で拒否する。記録を失う可能性があるため [復旧方針](../../docs/design/migration-plan.md) を参照。ローカルのコマンドは Supabase に使用しない。
