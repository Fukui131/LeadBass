# マイグレーション

SQL ファイルは `YYYYMMDDHHMMSS_description.sql` の形式で追加し、`-- +goose Up` と `-- +goose Down` で適用・ロールバックの処理を記述します。リポジトリのルートから `make migrate-status`、`make migrate-up`、`make migrate-down` を実行できます。
