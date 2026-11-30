# LeadBass

LeadBass はベース初心者向けの学習アプリです。基礎や奏法をレッスンで学び、TAB 譜と指板ガイドに合わせて実物のベースで練習できます。ドレミの基本往復、3度インターバル、メトロノームを備え、学習記録をブラウザーの `localStorage`（`leadbass-progress-v1`）に保存します。

## 技術とシステム構成

| コンポーネント | 技術 | ローカルの接続先 |
| --- | --- | --- |
| フロントエンド | Next.js 16.4.6 App Router、React 19、TypeScript、CSS、Lucide、npm | http://127.0.0.1:3000 |
| API | Go 1.27.4、Gin、gin-contrib/cors、GORM | http://localhost:8080/api/v1 |
| データベース | PostgreSQL 18、goose | localhost:5432 |

Docker Compose 内の API は `db:5432` に接続します。ブラウザーから API を呼び出すときは公開ポートの URL を使います。既存画面は静的エクスポートに対応し、教材と練習処理は引き続きフロントエンドで動作します。

```text
LeadBass/
├── frontend/
│   ├── app/               # 画面とスタイル
│   ├── components/        # UI、指板・TAB 譜、練習タイマー、学習記録
│   ├── lib/               # 教材、練習ロジックと既存テスト
│   ├── package.json
│   └── Dockerfile
├── backend/
│   ├── cmd/api/           # HTTP サーバーの起動・終了
│   ├── cmd/migrate/       # goose の実行
│   ├── internal/
│   │   ├── config/        # 環境変数
│   │   ├── database/      # PostgreSQL 接続とプール
│   │   ├── handler/       # ヘルスチェックの JSON レスポンス
│   │   └── router/        # ルーティング、CORS、ログ、Recovery
│   ├── migrations/        # goose の SQL ファイルの配置先
│   ├── go.mod
│   └── Dockerfile
├── compose.yaml
├── Makefile
└── .env.example
```

今後の機能は、ルーティングから Handler、Service、Repository の順に責務を分けます。Model、DTO、共通 Middleware は呼び出し元が必要になった段階で追加します。

## 開発環境の起動

Docker で開発する場合は Git、Make、Docker Engine または Docker Desktop、Docker Compose v2.32 以降が必要です。ホストで直接起動・検証する場合は Node.js 22.18 以降と npm、Go 1.27.4 を使用します。Docker のフロントエンドは Node.js 24 を使用します。

### Docker Compose

リポジトリのルートで実行します。

```sh
make setup
make up
make ps
```

[フロントエンド](http://127.0.0.1:3000)を開きます。別ターミナルで `make watch` を実行すると、Next.js の編集にはホットリロードが働き、Go の編集時は API コンテナで再ビルドと再起動が行われます。npm または Go の依存定義を編集すると対応するイメージが再ビルドされます。[Docker Compose Watch](https://docs.docker.com/compose/how-tos/file-watch/)

`make logs` でログを表示できます。停止は `make down` を使います。PostgreSQL のデータは名前付きボリューム `postgres_data` に保持されます。Go のビルドキャッシュも名前付きボリュームに保持されます。

### ホストでアプリを起動

最初にサンプルの環境変数をコピーし、Docker 上の PostgreSQL と npm の依存関係を用意します。

```sh
make setup
docker compose up -d --wait db
npm --prefix frontend ci
```

別々のターミナルで `make dev-frontend` と `make dev-backend` を実行します。フロントエンドを移行前と同じオリジンで開くと、既存の学習記録を利用できます。移行前の案内は http://127.0.0.1:3000 です。

### 環境変数

`make setup` は次のファイルを各 `.env.example` から作成します。すでに存在するファイルは保持されます。実際の設定ファイルは Git の対象外です。

| ファイル | 適用先 | 主な設定 |
| --- | --- | --- |
| `.env` | Docker Compose | `DB_USER`、`DB_PASSWORD`、`DB_NAME`、`POSTGRES_PORT`、`NEXT_PUBLIC_API_BASE_URL`、`CORS_ALLOWED_ORIGINS` |
| `frontend/.env` | ホストで動かす Next.js | `NEXT_PUBLIC_API_BASE_URL` |
| `backend/.env` | ホストで動かす Go | `APP_ENV`、`PORT`、`DB_HOST`、`DB_PORT`、`DB_USER`、`DB_PASSWORD`、`DB_NAME`、`DB_SSLMODE`、`CORS_ALLOWED_ORIGINS` |

Go はプロセスの環境変数を `backend/.env` より優先します。接続に `DATABASE_URL` を指定すると個別の `DB_*` 設定より優先されます。CORS の許可オリジンはカンマ区切りで指定します。Compose の DB 認証情報を変更した際は、ホストで起動する Go の設定にも反映してください。PostgreSQL コンテナの初期ユーザー・パスワード・DB 名はボリュームの初回初期化時に設定されます。

ホストの 5432 番が使用中の場合は、ルートの `.env` にある `POSTGRES_PORT` に空きポートを指定します。ホストから Go を起動する場合は `backend/.env` の `DB_PORT` も合わせます。Compose 内部では `db:5432` を使います。

`NEXT_PUBLIC_API_BASE_URL` はブラウザーで利用する公開 URL です。静的ビルドで参照する値はビルド時に設定します。

## API とマイグレーション

```sh
curl -i http://localhost:8080/api/v1/health
curl -i http://localhost:8080/api/v1/ready
```

| エンドポイント | HTTP | レスポンス |
| --- | --- | --- |
| `GET /api/v1/health` | 200 | `{"status":"ok"}` |
| `GET /api/v1/ready` | 200 | `{"status":"ok"}` |
| `GET /api/v1/ready`（DB 接続不可） | 503 | `{"status":"unavailable"}` |

`ready` は PostgreSQL の接続を最大2秒で確認します。API は DB が復旧すると接続を再利用できる状態に戻ります。

マイグレーションは `backend/migrations/` に配置します。Compose では `make migrate-status`、`make migrate-up`、`make migrate-down` を実行します。ホストから操作する場合は `cd backend` の後に `go run ./cmd/migrate status`、`up` または `down` を使います。適用・ロールバックは明示したときに実行されます。

## Makefile

| コマンド | 用途 |
| --- | --- |
| `make setup` | ローカルの環境変数ファイルを初期化 |
| `make up` | Compose のイメージをビルドしてバックグラウンドで起動 |
| `make down` | Compose のサービスを停止 |
| `make build` | 開発用 Docker イメージをビルド |
| `make logs` | コンテナログを表示・追跡 |
| `make ps` | コンテナの状態を表示 |
| `make watch` | 起動済みコンテナへソースの変更を反映 |
| `make dev-frontend` | ホストで Next.js を起動 |
| `make dev-backend` | ホストで Go API を起動 |
| `make lint-frontend` | ESLint を実行 |
| `make lint-backend` | `go vet ./...` を実行 |
| `make test-frontend` | 既存の Node.js テストを実行 |
| `make test-backend` | `go test ./...` を実行 |
| `make migrate-up` | 未適用のマイグレーションを適用 |
| `make migrate-down` | 最後に適用したマイグレーションを1つ戻す |
| `make migrate-status` | マイグレーションの状態を表示 |

### テストとビルド

```sh
npm --prefix frontend ci
npm --prefix frontend run typecheck
make lint-frontend test-frontend
npm --prefix frontend run build

make lint-backend test-backend
(cd backend && go mod verify && go build ./...)

docker compose config --quiet
make build
```

Next.js の静的ビルドは `frontend/out/` に出力されます。Go の HTTP テストには標準ライブラリの `testing` と `httptest` を使います。

## 将来のデプロイ構成

- **Vercel** はプロジェクトのルートを `frontend/` に設定します。API を利用するビルドでは `NEXT_PUBLIC_API_BASE_URL` に Render の HTTPS URL を指定します。[Vercel のモノレポ設定](https://vercel.com/docs/monorepos)
- **Render** は `backend/` をルートに、同ディレクトリの Dockerfile の `production` ステージを使う想定です。Render の `PORT`、フロントエンドの公開オリジン、HTTPS で公開する API のヘルスチェックパス `/api/v1/ready` を設定します。[Render のモノレポ設定](https://render.com/docs/monorepo-support)・[Render のヘルスチェック](https://render.com/docs/health-checks)
- **Supabase PostgreSQL** にはサーバー側の `DATABASE_URL` で接続します。`sslmode=verify-full` を設定し、Supabase から取得したルート証明書を `sslrootcert` で参照します。Go API と goose には直接接続かセッションモードのプーラーを使います。[Supabase の PostgreSQL 接続](https://supabase.com/docs/guides/database/connecting-to-postgres#ssl)
