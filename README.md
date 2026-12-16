# LeadBass

LeadBass はベース初心者向けの学習アプリです。基礎や奏法をレッスンで学び、TAB 譜と指板ガイドに合わせて実物のベースで練習できます。ドレミの基本往復、3度インターバル、メトロノームを備えています。学習と練習はゲストでも利用でき、Google ログインはホームのヘッダーから開始できます。

## 技術とシステム構成

| コンポーネント | 技術 | ローカルの接続先 |
| --- | --- | --- |
| フロントエンド | Next.js 16.4.6 App Router、React 19、TypeScript、CSS、Lucide、Supabase Auth（Google OAuth） | http://127.0.0.1:3000 |
| API | Go 1.27.4、Gin、gin-contrib/cors、GORM | http://localhost:8080/api/v1 |
| データベース | ローカル PostgreSQL 18・Supabase PostgreSQL、goose | localhost:5432 |

Docker Compose 内の API は `db:5432` に接続します。ブラウザーから API を呼び出すときは公開ポートの URL を使います。既存画面は静的エクスポートに対応し、教材と練習処理は引き続きフロントエンドで動作します。

```text
LeadBass/
├── frontend/
│   ├── app/               # 画面とスタイル
│   ├── components/        # UI、指板・TAB 譜、練習タイマー、直近の練習結果
│   ├── features/auth/     # Google 認証の状態と UI
│   ├── lib/               # 教材、練習ロジック、Supabase・Go API クライアント
│   ├── package.json
│   └── Dockerfile
├── backend/
│   ├── cmd/api/           # HTTP サーバーの起動・終了
│   ├── cmd/migrate/       # goose の実行
│   ├── internal/
│   │   ├── auth/          # JWT 検証と Gin Middleware
│   │   ├── config/        # 環境変数
│   │   ├── database/      # PostgreSQL 接続・本人 tx・結合テスト
│   │   ├── model/         # 業務5表の GORM モデル
│   │   ├── repository/    # 本人条件付きのユーザー・進捗・練習操作と集計
│   │   ├── service/       # 読み取りと初回記録保存のトランザクション管理
│   │   ├── handler/       # 疎通・認証確認と進捗・練習・統計 API の HTTP 処理
│   │   └── router/        # ルーティング、CORS、ログ、Recovery
│   ├── migrations/        # goose の業務 SQL
│   ├── scripts/           # Docker 専用の初期設定と DB 検証
│   ├── go.mod
│   └── Dockerfile
├── compose.yaml
├── Makefile
└── .env.example
```

今後の機能は、ルーティングから Handler、Service、Repository の順に責務を分けます。DTO、共通 Middleware は呼び出し元が必要になった段階で追加します。

## 開発環境の起動

Docker で開発する場合は Git、Make、Docker Engine または Docker Desktop、Docker Compose v2.32 以降と OpenSSL が必要です。DB 結合テストでは教材 ID の読取にホストの Node.js 22.18 以降も使用します。ホストで直接起動・検証する場合は Node.js 22.18 以降と npm、Go 1.27.4 を使用します。Docker のフロントエンドは Node.js 24 を使用します。

### Docker Compose

リポジトリのルートで実行します。

```sh
make setup
make db-init
make migrate-status
make migrate-up
make migrate-status
make up
make ps
```

[フロントエンド](http://127.0.0.1:3000)を開きます。別ターミナルで `make watch` を実行すると、Next.js の編集にはホットリロードが働き、Go の編集時は API コンテナで再ビルドと再起動が行われます。npm または Go の依存定義を編集すると対応するイメージが再ビルドされます。[Docker Compose Watch](https://docs.docker.com/compose/how-tos/file-watch/)

`make logs` でログを表示できます。停止は `make down` を使います。PostgreSQL のデータは名前付きボリューム `postgres_data` に保持されます。Go のビルドキャッシュも名前付きボリュームに保持されます。

### ホストでアプリを起動

最初にサンプルの環境変数をコピーし、Docker 上の PostgreSQL と npm の依存関係を用意します。

```sh
make setup
make db-init
make migrate-up
npm --prefix frontend ci
```

別々のターミナルで `make dev-frontend` と `make dev-backend` を実行します。フロントエンドは http://127.0.0.1:3000 で開きます。Supabase の設定が空の環境でも、ホームからゲストとして利用できます。

### 環境変数

`make setup` は次のファイルを各 `.env.example` から作成します。すでに存在するファイルは保持されます。実際の設定ファイルは Git の対象外です。

| ファイル | 適用先 | 主な設定 |
| --- | --- | --- |
| `.env` | Docker Compose | `DB_USER`、`DB_PASSWORD`、`DB_NAME`、`POSTGRES_PORT`、`NEXT_PUBLIC_API_BASE_URL`、`NEXT_PUBLIC_SUPABASE_URL`、`NEXT_PUBLIC_SUPABASE_PUBLISHABLE_KEY`、`SUPABASE_URL`、`CORS_ALLOWED_ORIGINS` |
| `.env.roles` | ローカル専用の資格情報 | `DB_API_PASSWORD`、`DB_MIGRATOR_PASSWORD`。make setup が新規生成 |
| `frontend/.env` | ホストで動かす Next.js | `NEXT_PUBLIC_API_BASE_URL`、`NEXT_PUBLIC_SUPABASE_URL`、`NEXT_PUBLIC_SUPABASE_PUBLISHABLE_KEY` |
| `backend/.env` | ホストで動かす Go | `APP_ENV`、`PORT`、`DB_HOST`、`DB_PORT`、`DB_USER`、`DB_PASSWORD`、`DB_NAME`、`DB_SSLMODE`、`DATABASE_URL`、`SUPABASE_URL`、`CORS_ALLOWED_ORIGINS` |

`make setup` は新規の場合だけ管理用 DB_PASSWORD と専用ロールのパスワードを個別の乱数で生成します。ルートの DB_USER と DB_NAME は共に `leadbass` 固定。既存ボリュームの初期管理者とパスワードは変更しません。`.env.roles` は復元できるよう安全に保管してください。秘密の表示を避けるため Compose 設定の確認には `config --quiet` を使います。

Go はプロセス環境を優先します。ローカルでは DB_USER=leadbass_api と専用 DB_PASSWORD が必須で、DATABASE_URL の混在を拒否します。`make dev-backend` は既存 backend/.env の管理用値を使わず API 用の2値だけを上書きして起動します。本番モードは引き続き DATABASE_URL 必須で verify-full と CA の検証を維持します。CORS の許可オリジンはカンマ区切りです。

ホストの 5432 番が使用中の場合は、ルートの `.env` にある `POSTGRES_PORT` に空きポートを指定します。ホストから Go を起動する場合は `backend/.env` の `DB_PORT` も合わせます。Compose 内部では `db:5432` を使います。

`NEXT_PUBLIC_API_BASE_URL` はブラウザーから到達できる Go API の URL です。静的エクスポートの `NEXT_PUBLIC_*` はビルド時に設定します。開発用の環境変数を変更した場合は Next.js を再起動してください。Compose を使用する場合はルートの `.env` を更新して `make up` を再実行します。

## Supabase Auth の設定

1. [Supabase Dashboard](https://supabase.com/dashboard) で既存の LeadBass プロジェクトを選びます。新しく作る環境では New project から Free の組織を選び、プロジェクト名を `LeadBass`、リージョンを東京（`ap-northeast-1`）か日本に近い利用可能なリージョンに設定します。既存環境のプロジェクトは再利用します。[料金とプラン](https://supabase.com/pricing)、[リージョン](https://supabase.com/docs/guides/platform/regions)
2. [Google Cloud Console](https://console.cloud.google.com/) で Google Cloud プロジェクトを選択または作成します。Google Auth Platform の Branding・Audience を設定し、Testing で使うアカウントをテストユーザーに追加します。Data Access で `openid`、`email`、`profile` を設定し、Clients で種類が Web application の OAuth クライアントを作成します。承認済み JavaScript 生成元には、利用するフロントエンドのオリジンを登録します。ローカルでは `http://localhost:3000` または `http://127.0.0.1:3000` です。承認済みリダイレクト URI には、Supabase の Google プロバイダー設定に表示されるコールバック URL（形式は `https://<project-ref>.supabase.co/auth/v1/callback`）を登録します。[Google ログイン設定](https://supabase.com/docs/guides/auth/social-sign-in/auth-google)
3. Supabase Dashboard の Authentication → Sign In / Providers で Google を有効にし、Google の Client ID と Client Secret を登録します。Google 専用のプロジェクトでは Email などの未使用プロバイダーと匿名サインインを無効にします。Client Secret は Google と Supabase の設定画面で管理します。
4. Authentication → URL Configuration で Site URL に利用するサイトのオリジンを設定します。Redirect URLs には利用する開発オリジンごとに `http://localhost:3000/auth/callback/` または `http://127.0.0.1:3000/auth/callback/` を登録します。末尾のスラッシュを含め、実際にブラウザーで開いたオリジンでログイン操作を始めてください。本番では Site URL を Vercel の公開オリジンとし、Redirect URLs には `https://<Vercel の公開ホスト>/auth/callback/` など必要な URL を完全一致で登録します。[Redirect URLs](https://supabase.com/docs/guides/auth/redirect-urls)
5. Authentication → JWT Signing Keys で ECC P-256（ES256）または RSA（RS256）の署名鍵を確認します。旧 HS256 のプロジェクトは非対称鍵へ移行します。ローテーション時は新しいキーを事前公開し、既存トークンの期限と Supabase 側の JWKS キャッシュを考慮して旧キーを失効させます。[JWT Signing Keys](https://supabase.com/docs/guides/auth/signing-keys)
6. Dashboard の Connect または Settings → API Keys で Project URL と Publishable key を取得します。両方をフロントエンドの `NEXT_PUBLIC_SUPABASE_URL` と `NEXT_PUBLIC_SUPABASE_PUBLISHABLE_KEY` に設定します。Go の `SUPABASE_URL` にも同じ Project URL を指定します。Go はそこから発行元 `/auth/v1` と JWKS の URL を導出し、audience に `authenticated` を要求します。公開環境変数には Publishable key のみを使います。[Supabase API keys](https://supabase.com/docs/guides/getting-started/api-keys)
7. アプリのデータは Go API 経由で扱うため、Dashboard の Integrations → Data API → Settings で Enable Data API を無効にします。将来 Data API に公開するテーブルを追加するときは、必要な GRANT と RLS を設定します。[Data API の保護](https://supabase.com/docs/guides/api/securing-your-api)

### ゲスト利用と学習・練習記録

ホーム、レッスン、奏法解説、指板、TAB 譜、演奏練習、メトロノームはゲスト・ログイン済みのどちらでも利用できます。セッション確認中や Supabase 未設定の環境でも、教材と練習を開けます。Google ログインに成功したときとログアウトしたときはホームに戻ります。

ホームの「学習進捗・練習履歴」と、結果がないときの練習結果画面で、認証状態に対応した案内を表示します。レッスンのページ位置、BPM、TAB 譜と指板の位置は画面内の一時状態です。完了した練習の結果はその回の結果画面で確認でき、画面を離れるか再読み込みすると消えます。アカウントが切り替わると結果と認証済み API の取得状態を破棄します。ゲストとして始めた練習はログイン後の記録に引き継ぎません。

ログイン後に開始して同じアカウントで完了したレッスンは、学習進捗を保存できます。同じ認証状態で練習を開始し、完了または明示的に途中保存すると、練習履歴から確認できます。旧 `localStorage` キー `leadbass-progress-v1` のデータはそのまま残り、現行アプリからは読み込み・更新・移行を行いません。Supabase SDK は PKCE とセッション維持に必要な認証情報をブラウザーに保存し、トークンを更新します。[Supabase の PKCE フロー](https://supabase.com/docs/guides/auth/sessions/pkce-flow)

## Supabase PostgreSQL の接続確認

通常の `make up` と既存のマイグレーション用 Make ターゲットは、Compose の `db:5432` を使用します。ホストで起動する Go も、`DATABASE_URL` が空なら `DB_*` を使います。Supabase の確認では専用の `backend/.env.supabase` を明示的に読み込みます。本番モードで接続 URL が空の場合は設定エラーになり、接続エラーは指定した DB のエラーとして扱います。

### Session Pooler と CA の設定

1. 既存の LeadBass プロジェクトを開き、**Connect → Session pooler** の URI をコピーします。Session Pooler は Free プランで IPv4 から接続でき、長時間稼働する Go API とセッションを使う goose に対応します。ホスト、ユーザー名、データベース名は Connect の値を使用します。Session Pooler のポートは `5432` です。[LeadBass の Dashboard](https://supabase.com/dashboard/project/wwkpanxtzlicsvhkqkaa) · [Supabase PostgreSQL 接続方式](https://supabase.com/docs/guides/database/connecting-to-postgres)
2. **Database Settings → SSL Configuration** からルート証明書を取得し、`backend/certs/supabase-ca.crt` に配置します。このリポジトリには Supabase が公式に配布する共有プーラー対応の公開 CA が入っています。更新時は同じ公式配布元を使います。[Database Settings](https://supabase.com/dashboard/project/wwkpanxtzlicsvhkqkaa/database/settings) · [SSL Enforcement](https://supabase.com/docs/guides/platform/ssl-enforcement) · [Supabase CA の公式配布先](https://supabase-downloads.s3-ap-southeast-1.amazonaws.com/prod/ssl/prod-ca-2021.crt)
3. `backend/.env.supabase` を開き、`APP_ENV=production`、対象プロジェクトの `SUPABASE_URL`、Session Pooler の `DATABASE_URL` を設定します。ファイルがなければ `cp -n backend/.env.supabase.example backend/.env.supabase` と `chmod 600 backend/.env.supabase` を実行します。Connect のパスワード欄にはプロジェクト作成時に設定した既存の DB パスワードを使います。パスワード部分だけを URI のパーセントエンコードに変換し、たとえば `@` は `%40`、`#` は `%23`、`%` は `%25` とします。接続文字列全体はシングルクォートで囲みます。

```dotenv
DATABASE_URL='postgresql://<user>:<encoded-password>@<host>:5432/postgres?sslmode=verify-full&sslrootcert=certs/supabase-ca.crt&connect_timeout=5'
```

接続 URI に既存のクエリがある場合は `&` でパラメーターを追加します。 `verify-full` が CA とホスト名を検証し、`connect_timeout` の既定値は 5 秒です。GORM のプール上限はローカルで最大10・アイドル5、本番モードで最大5・アイドル2です。DB パスワードと URI は Git 管理外のサーバー設定で管理します。フロントエンド向け公開変数には Supabase の Publishable key を使用します。

| 実行環境 | `sslrootcert` |
| --- | --- |
| ホスト（`backend/` を作業ディレクトリにする） | `certs/supabase-ca.crt` またはホスト上の絶対パス |
| Docker（作業ディレクトリは `/app`） | `certs/supabase-ca.crt` または `/app/certs/supabase-ca.crt`。CA は読み取り専用のバインドマウント |
| Render | Secret File を使用し、例として `/etc/secrets/supabase-ca.crt` |

### ホストと Docker から確認する

```sh
# リポジトリルートから。専用 env はサブシェル内で読み込む
(cd backend && set -a && . ./.env.supabase && set +a && go run ./cmd/check-supabase-db)
make check-supabase-db

# Supabase 用 API。通常のローカル Compose プロジェクトとは別に起動する
docker compose -f compose.supabase.yaml up --build -d
curl -i http://127.0.0.1:18080/api/v1/health
curl -i http://127.0.0.1:18080/api/v1/ready
curl -i http://127.0.0.1:18080/api/v1/users/me
docker compose -f compose.supabase.yaml down
```

チェックコマンドは設定されたプロジェクトの Session Pooler URL を確認し、GORM のプールで `PingContext` と読み取り専用トランザクションでの `SELECT 1` を実行します。API の期待値は順に 200、200、401 です。Supabase 用 API の公開ポートは `SUPABASE_API_PORT` で変更できます。現在の Supabase 接続確認手順は過去の認証・疎通確認用です。Phase 1 の通常 API にはローカル専用の接続を使います。

### 実接続の確認結果（2026年12月8日）

Supabase 専用 Compose で Gin API を起動し、Gin プロセスの接続先が Session Pooler のポート `5432` であることを確認しました。同じコンテナから `sslmode=verify-full` で GORM の `PingContext` と読み取り専用の `SELECT 1` が成功しました。本番モードで `DATABASE_URL` を空にした別プロセスは、設定エラーで起動を停止しました。

| 確認環境 | `GET /api/v1/health` | `GET /api/v1/ready` | 未認証の `GET /api/v1/users/me` |
| --- | --- | --- | --- |
| Supabase PostgreSQL（Session Pooler） | 200 | 200 | 401 |
| 通常の `make up`（既存 Docker PostgreSQL） | 200 | 200 | 401 |

通常の `make up` では、既存ボリュームを使う `db:5432` への接続と読み取り専用の `SELECT 1` を確認しました。設定済みの各 `.env` が Git 管理外で、確認対象の資格情報がインデックスと Git から見える作業ファイルに含まれていないことも確認しました。

### 接続エラーを調べる

`ready` が 503 のときは `make check-supabase-db` を実行します。診断にはエラーの種類と、サーバーから返された場合は SQLSTATE が表示されます。接続 URI、パスワード、元のドライバーのエラーメッセージは診断に出力されません。

| 診断 | 確認する項目 |
| --- | --- |
| パスワード認証エラー（SQLSTATE `28P01`） | Connect に表示されたユーザー名と、対象 DB ロールの現在のパスワードを確認します。元のパスワードから URI のパーセントエンコードを一度行います。すでにエンコードした値の再エンコードはパスワードを変えます。[Supabase の認証エラー対処](https://supabase.com/kb/troubleshooting/fatal-password-authentication-failed) |
| ユーザー名またはプロジェクト不一致 | 同じプロジェクトの **Connect → Session pooler** からホストとプロジェクト付きユーザー名をコピーします。ポートは `5432` です。[Supabase の Pooler 接続エラー対処](https://supabase.com/kb/troubleshooting/tenant-or-user-not-found) |
| URI 解析エラー・パスワード欄が未入力 | Dashboard のパスワード用プレースホルダーを実際の値で置き換え、URI 全体を `.env.supabase` にシングルクォートで設定します。 |
| DNS・TCP・タイムアウト | Docker コンテナから Pooler ホストの DNS 解決とポート `5432` への到達性を確認します。 |
| CA 読み込み・TLS 証明書・ホスト名の検証エラー | コンテナ内の `sslrootcert` のパス、CA の PEM 形式と有効期限、Connect に表示されたホスト名を確認します。PEM と期限は `openssl x509 -in backend/certs/supabase-ca.crt -noout -subject -dates -checkend 0` で確認できます。 |
| PostgreSQL サーバーエラー | 表示された SQLSTATE と Dashboard の PostgreSQL Logs・Pooler Logs を照合します。[Supavisor ログ](https://supabase.com/docs/guides/database/supavisor) |

既存パスワードを取得できない場合はプロジェクト管理者に確認します。既定の `postgres` ロールで再設定が必要なら、管理者が Dashboard の **Database → Settings** から行い、同じ資格情報を使う各接続先も更新します。Supavisor は変更直後に旧認証情報を一時的にキャッシュしている場合があります。[パスワード再設定](https://supabase.com/kb/troubleshooting/how-do-i-reset-my-supabase-database-password-oTs5sB) · [Pooler のパスワード変更反映](https://supabase.com/kb/troubleshooting/supavisor-error-password-authentication-failed-after-password-rotation)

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
| `GET /api/v1/users/me` | 200 | `{"id":"<UUID>","email":"<email>"}` |
| `GET /api/v1/users/me`（トークン未指定・無効・期限切れ、または認証未設定） | 401 | `{"error":"unauthorized"}` |
| `GET /api/v1/users/me`（JWT が示す権限で利用不可） | 403 | `{"error":"forbidden"}` |
| `GET /api/v1/lesson-progress` | 200 | `{"items":[]}` または完了済みの配列 |
| `PUT /api/v1/lesson-progress/{lessonId}` | 201 / 200 | `{"lesson_id":8,"completed_at":"2026-12-15T01:00:00.123456Z"}`（例） |
| `POST /api/v1/practice-sessions` | 201 / 200 | 保存した練習。異なる内容の同一 UUID は409 |
| `GET /api/v1/practice-sessions` | 200 | 本人の履歴と次のカーソル |
| `GET /api/v1/practice-sessions/{sessionId}` | 200 | 本人の指定した練習1件 |
| `GET /api/v1/statistics/summary` | 200 | 期間別秒数、総回数、連続日数、学習完了率など |
| `GET /api/v1/statistics/practice-time` | 200 | 範囲内の区間別・メニュー別秒数と回数 |

`ready` は PostgreSQL の接続を最大2秒で確認します。API は DB が復旧すると接続を再利用できる状態に戻ります。

`users/me` には `Authorization: Bearer <access_token>` を送ります。JWT の署名・発行元・対象者・期限・ユーザー UUID を検証し、認証済みロールかつ匿名ユーザー以外に限って、検証済みトークンの情報を返します。Go は JWKS をキャッシュし、定期更新のほか未知の鍵 ID でも更新を試みます。クライアントから受け取った ID や変更可能な `user_metadata` を認可には使いません。GORM には Supabase Auth のユーザー権限が自動で引き継がれないため、進捗操作では検証済み UUID で所有権を確認します。

### 認証の確認手順

1. ホームが表示され、レッスンと練習を開けることを確認します。未ログインで `curl -i http://localhost:8080/api/v1/users/me` を実行すると 401 になります。ヘルスチェックは未ログインで利用できます。
2. ホーム右上の「Google でログイン」を選びます。Google から `/auth/callback/` に戻るとブラウザーで認可コードをセッションに交換します。ホームに戻り、名前とログアウト操作が表示されること、再読み込み後もログイン表示が維持されることを確認します。
3. ブラウザーの開発者ツールの Network で、ログイン直後と再読み込み後の `GET /api/v1/users/me` が 200 を返すことを確認します。レスポンスの UUID とメールアドレスを Supabase Authentication の Users に表示される同じユーザーと照合します。トークン、認証ヘッダー、個人情報はログや共有資料に記載しません。Go API が 401 を返した場合、クライアントはセッション更新後に一度だけ取得を再試行します。
4. ログアウトして、ユーザー名が消え、ホームからゲスト利用できることを確認します。ログアウト後は画面から認証付きの `users/me` 呼び出しが発生せず、認証ヘッダーを付けない直接アクセスは 401 を返します。レッスン完了・練習終了後に、開発者ツールのストレージで学習・練習記録の新規作成や旧キーの更新がないことを確認します。

ログインを開始できないときは Google プロバイダーと実際に開いたオリジンのコールバック URL を確認します。ログイン後に `users/me` が失敗するときは、フロントエンドの API URL、CORS の許可オリジン、Go とフロントエンドが参照する Supabase プロジェクト、公開 JWKS とトークンの有効期限を確認します。

### Google ログインと実 JWT の検証結果（2026年12月9日）

Google ログイン後にホームへ戻り、アカウント名が表示されました。Supabase Auth のログで PKCE のトークン交換、更新、ログアウトの成功を確認しました。既存のフロントエンド API クライアントが Supabase の実アクセストークンを Bearer として送り、Gin のレスポンスに含まれる UUID とメールアドレスが、Supabase Auth の同じユーザーおよび JWT のクレームと一致しました。Gin の JWKS による ES256 署名検証、発行元、`authenticated` の対象者とロール、有効期限、`sub` の UUID 検証を通過しています。

| 確認項目 | ローカル PostgreSQL | Supabase PostgreSQL |
| --- | --- | --- |
| Google ログイン直後の `GET /api/v1/users/me` | 200 | 200 |
| 再読み込み後の `GET /api/v1/users/me` | 200 | 200 |
| 検証用の 401 を一度受け、トークン更新後に再試行 | 200 | 200 |
| ログアウト後の認証ヘッダーなしのアクセス | 401 | 401 |

トークン更新時の再試行は1回でした。ログアウト後はアカウント表示が消え、再読み込み後もゲスト状態で、認証付きの API 呼び出しは発生しませんでした。Go 側では署名済み JWT の有効期限に従って検証します。

両環境で `health`・`ready` は 200、CORS のプリフライトは 204、不正な認証形式と不正 JWT は 401 でした。Supabase 環境では Gin プロセスの Session Pooler 接続と、`sslmode=verify-full` での読み取り専用 `SELECT 1` を確認しました。ゲストでレッスン、指板・TAB 譜付きの練習、メトロノームを利用できました。別のローカルオリジンで旧形式のテスト記録と設定が保持され、新しい学習・練習記録が LocalStorage、SessionStorage、IndexedDB に作られないことを確認しました。

Go の vet・テスト・ビルド、フロントエンドの型チェック・既存テスト・静的ビルドが成功しました。Lint は既存の警告1件です。実設定ファイルは Git 管理外で、資格情報を記録せずに確認しました。

## Phase 1 のローカル DB 基盤

業務表は [非公開 leadbass スキーマの5表](docs/design/table-definitions.md)。認証用の auth.users はローカルに不要です。テーブル、複合 PK、外部キー4本、CHECK、履歴用索引2本、教材 ID 16件、RLS と列権限を goose の4版で適用します。教材本体は TypeScript に残します。**本番 Supabase には未適用**です。Phase 5 で [OpenAPI](docs/design/openapi.yaml) の全10操作を実装しました。

|実行主体|利用する資格情報と責務|
|---|---|
|db / db-init|初期管理者 leadbass。初期設定専用の db-init だけが管理・移行・実行の3資格情報を受け取り、ロールとスキーマを準備|
|migrate|leadbass_migrator 専用。業務表と leadbass.goose_db_version を所有。SQL は backend/migrations 配下|
|backend|leadbass_api 専用。台帳の読取、本人の許可列の SELECT / INSERT。UPDATE・DELETE・DDL・履歴表アクセス不可|

### 既存の開発 DB に導入する

1. 既存ボリュームを残したまま対象 DB とバックアップを確認します。既定の単独開発 DB を前提に、対象 DB の PUBLIC の CONNECT / TEMP と public スキーマの PUBLIC 権限を取り消します。他のアプリと共有している場合は変更の影響を調べてください。想定外のログインロール、スキーマ所有者、別の goose 履歴があれば停止します。
2. 上の Docker Compose 手順どおり `make setup`、`make db-init` でロールとスキーマを準備します。既存 DB でも明示的に実行でき、再実行では既存のパスワードを変更しません。PSQL のパスワード入力表示にはスクリプトが自動で応答します。
3. `make migrate-status` で未適用の版を確認し、`make migrate-up` 後に再確認します。status は読み取り専用。既存履歴が別スキーマなら手動で状況を調査し、重複初期化を避けます。`make up` だけでもロールを準備して既存 API を起動できます。業務マイグレーションの自動適用はありません。
4. `make ps` で backend と db が healthy になることを確認します。終了は `make down`。ボリューム削除オプションは使用しません。

通常のロールバック試験は **`make test-db-all` の一時 DB のみ**で行います。`make migrate-down` は通常 DB で既定拒否です。復元手段と対象版を確認した場合に限り ALLOW_LOCAL_DOWN=yes を明示すると1版だけ戻せます。権限喪失、教材削除、テーブルと記録の消失を伴うため、データがある場合は修正版の Up を優先してください。履歴表とロールは残ります。

### 独立した結合試験

```sh
make test-db-all
```

個別実行は `make test-db-pg17` と `make test-db-pg18`。`make test-db` は18を対象にします。通常の .env を読み込まず、テストごとに別プロジェクト、一時資格情報、内部ネットワーク、tmpfs の leadbass_test を使い、ポートは公開しません。Go ビルドキャッシュだけは再利用します。試験に Supabase への接続は不要です。

- `backend/scripts/test-db.sh` が `frontend/lib/content.ts` を直接読み、教材 ID 集合と奏法 ID を検査します。スキーマ・最小権限・RLS・CASCADE・競合・接続再利用・実行計画は `integration` タグの DB 結合テストで検証します。設定がない場合にスキップしません。
- 2026-12-15 の検証では Docker PostgreSQL 17.12 と18.7、Go 1.27.4 を使用。テスト鍵と模擬 JWKS の結果は過去の Google ログイン実績と区別します。[検証範囲](docs/design/test-plan.md) と [将来の Supabase 適用前確認](docs/design/migration-plan.md) を参照してください。
- Phase 2 の検査では起動前後と HTTP・認証試験後に users が空であること、実際のバックエンド接続が leadbass_api であることも確認します。

### 起動・移行に失敗した場合

|症状|確認方法|
|---|---|
|.env.roles 不在、認証失敗|新規は make setup。既存ロールでは以前の .env.roles と初期管理者の設定を復元。ファイル再生成だけでは DB パスワードは変わらない|
|Unsafe target / Unexpected migration history|DB 名、専用ロール、クラスター、既存履歴の配置、他ロールの有無を照合。URL で代替接続しない|
|未設定の本人コンテキスト、権限拒否|本人 tx と DB ロール、列指定を確認。users は Select("id") が必要。管理ロールに切り替えて回避しない|
|テストで教材不一致|TS の ID と有効台帳を比較。新規教材は新しい goose 版で追加し、既存 ID を再利用しない|

## Phase 2 の業務ユーザー管理と所有者制御

ログインと読み取りでは `leadbass.users` を作りません。`GET /api/v1/users/me` は引き続き JWT の id と email だけを返します。以下の共通処理はローカルで検証済みです。Phase 3 の学習進捗と Phase 4 の練習記録で共通利用しています。本番 Supabase は未適用です。

1. 記録 API の Handler は `Required` 成功後に `auth.CurrentUserID(c)` から非ゼロの `uuid.UUID` を取得します。取得失敗なら停止し、成功時だけ `c.Request.Context()` と本人 UUID を Service に渡します。本人を決める値は検証済みの `sub` に限定します。
2. `service.NewUserService(db).Exists(ctx, actor)` は `database.WithUserTransaction` を読み取り専用で使用します。`UserRepository.Exists` は `SELECT id … WHERE id = $1` で未作成を `false, nil` として返します。
3. 保存時は入力検証後に `UserService.WithRecordSave(ctx, actor, validate, save)` を呼びます。本人をローカル設定した同じ tx と UUID が両コールバックに渡ります。必要な DB 検証後、`UserRepository.EnsureExists` が `INSERT INTO leadbass.users (id) VALUES ($1) ON CONFLICT (id) DO NOTHING` を実行します。列権限は id のみで、UPDATE も RETURNING も使いません。
4. `save` が本人の記録を保存します。新規ユーザーの場合だけ `HasRecords` が本人の進捗か練習記録を確認します。空の初回保存、処理エラー、確定前のキャンセルはロールバックします。コミット失敗時も成功を返しません。

Go の本人条件と PostgreSQL の RLS を併用します。API ロールは本人設定を変更できるため、RLS は JWT を独立検証できません。[Phase 3 の呼び出し手順](docs/design/architecture.md) と [権限の境界](docs/design/database-security.md) を参照してください。

### Docker での再検証

リポジトリ直下で実行します。最初の2行は DB 接続不要です。`make test-db-all` は 17・18 の両方で既存 API を一時起動し、初回移行と再適用後に DB 結合テストを実施して環境を片付けます。個別には `make test-db-pg17` または `make test-db-pg18` を使います。

```sh
docker build --target development -t leadbass-phase2-tools backend
docker run --rm --network none -v leadbass_phase1_build_cache:/root/.cache/go-build leadbass-phase2-tools sh -ec 'go vet ./...; go vet -tags=integration ./...; go test ./...; go build ./...; go test -race ./...'
make test-db-all
```

## Phase 3 の学習進捗

[API 契約](docs/design/openapi.yaml) のうち、レッスン進捗の2操作を追加しました。いずれも Supabase Auth の Bearer JWT が必要です。許可した Origin から GET / PUT、Authorization、Content-Type を利用できます。認証付き応答は `Cache-Control: no-store` です。

- 一覧と詳細を表示すると、ログイン中だけ `GET /api/v1/lesson-progress` で本人の完了を一括取得します。lesson_id 昇順で、未作成でも空配列です。表示順と ID は異なるため、静的教材の ID と照合します。履歴には無効化前の完了も含まれます。
- 詳細の最終ステップで「レッスンを完了」を選ぶと、同じ認証状態で開始した回だけ `PUT /api/v1/lesson-progress/8`（ID 8 の例）に `Content-Type: application/json`、本文 `{"completed":true}` を送ります。ゲストや認証確認中に開いた回は一時表示だけです。認証が変わった場合は「最初から始め直す」で新しい回を開始できます。
- 初回は201、再送は200で最初の DB 完了日時を返します。`WithRecordSave` が users 作成と記録を同時に確定します。既存完了を先に確認し、新規は有効教材に限定した INSERT … SELECT と複合主キーの ON CONFLICT DO NOTHING を使用します。エラー時は全体を取り消します。
- 不正入力400、認証失敗401、権限不許可403、未知・無効教材の新規登録404、内部障害500、一時障害503。例は `{"error":"not_found"}`。`frontend/lib/api/client.ts` は同じ認証世代の401だけトークンを確認・更新して1回再送します。
- `LessonProgressProvider` が本人ごとにメモリ上で状態を共有します。取得中、取得失敗、未完了、完了済みを分け、保存中の連打を抑止します。通信断で確定結果が不明なら「もう一度保存」で同じ内容を送れます。再読み込み後は DB から復元します。未送信内容は残りません。ログアウト・切替後は以前の応答や再送を破棄します。

### 進捗 API と画面の検証

リポジトリ直下で、Docker Desktop と frontend の npm 依存関係を用意して実行します。通常の開発用 DB に移行を適用する必要はありません。

```sh
npm --prefix frontend run typecheck
make test-frontend
make lint-frontend
make test-db-pg17
make test-db-pg18
make test-db-all
```

最後の一括実行は直前の2つと同じ試験です。DB の検証には `internal/database/lesson_progress_test.go` の認証から DB までの HTTP 試験が含まれます。初回201、再送200、本人分離と初回日時の維持を自動照合します。

Playwright 1.60.0 は `tests/browser` の開発依存として固定しています。アプリの実行依存には含めていません。初回は Node.js 24、npm、Docker Compose、frontend の依存関係を用意し、次の順で実行します。

```sh
make setup-browser
make test-browser-all
```

`make setup-browser` は専用ロックファイルから npm ci を実行し、Chromium Headless Shell を `PLAYWRIGHT_BROWSERS_PATH=0` でそのパッケージ内に入れます。グローバル版、個人の npm キャッシュ、NODE_PATH の設定は不要です。CI では Chromium の OS 依存も用意してください。[Playwright のブラウザ導入手順](https://playwright.dev/docs/browsers) を参照してください。

`make test-browser-all` は両バージョンを順番に起動します。`backend/scripts/test-db.sh` が `progress-browser.mjs`、`practice-browser.mjs`、`statistics-browser.mjs` を使います。実 env を除外した一時コピーで `npm run build` を実行し、127.0.0.1 の 43817 で静的出力を配信、43818 でテスト用 Gin への HTTP 通信を中継します。Docker の内部ネットワークを維持し、DB ポートを公開しません。署名鍵・認証セッションは試験用です。通常の API に認証を省略するルートはありません。終了時に試験用データ、サーバー、一時ファイルを片付けます。

開発画面での確認は、移行済みローカル DB と認証設定がある場合に、ホームからログインしてレッスン一覧を開きます。レッスンの最終ステップで完了し、一覧へ戻って再読み込みします。「完了済み」が維持され、同じレッスンを再完了しても初回日時が変わらないことを確認します。実際の Google ログインは今回の自動試験に含めていません。

[実装と試験の詳細](docs/design/test-plan.md) も参照してください。**本番 Supabase への適用は行っていません。**

## Phase 4 の練習記録と履歴

認証済みの本人だけが利用できる3操作を実装しました。練習開始時の DB 書き込みはありません。[API 契約](docs/design/openapi.yaml) と [テスト結果](docs/design/test-plan.md) も参照してください。

|操作|動作|
|---|---|
|`POST /api/v1/practice-sessions`|新規201、同じ UUID・同じ内容の再送200、同じ UUID・異なる内容は409。応答は投稿7項目と DB の created_at|
|`GET /api/v1/practice-sessions`|本人の履歴を開始日時と ID の降順で返します。初期値は `{"items":[],"next_cursor":null}`|
|`GET /api/v1/practice-sessions/{sessionId}`|本人の指定 UUID の1件。存在しない場合と別の本人の記録はどちらも404|

POST 本文の例です。実際には開始時に UUID v4 を生成し、終了時に次の内容を確定します。

```json
{
  "id": "11111111-1111-4111-8111-111111111111",
  "practice_menu_id": "first",
  "bpm": 60,
  "duration_seconds": 12,
  "status": "interrupted",
  "started_at": "2026-12-16T01:00:04.000Z",
  "ended_at": "2026-12-16T01:00:19.500Z"
}
```

- スタート時の認証世代、本人、BPM を固定します。BPM は30〜220。停止中に BPM や音価を変更すると従来どおり先頭に戻り、次のスタートが新しい練習になります。
- 4拍後から終了確定まで、`useTransport` の累積稼働時間からカウントインを除きます。停止・非表示は含めず、譜面上と周回間の休符は含めます。正味1〜21,600秒と経過24時間以内を端数処理前に確認し、保存する正味秒は切り捨て、結果表示は四捨五入します。時計の矛盾や長い描画停止があれば保存を見送ります。
- 自動完了と既存のループ完奏終了は `completed`。1周目でも正味1秒以上で「保存して終了」を選ぶと `interrupted` になります。「保存せずに中断」、カウント中の取消、単なる離脱は送信しません。完奏回数・音価は一時表示専用です。
- 初回 users と記録を `WithRecordSave` で同時に確定します。同じ本人・UUID の既存6値を照合し、無効化後の同一再送でも初回日時を維持します。新規だけ未来5分と有効メニューを検査します。400 は入力不正、401 は認証失敗、403 は認可拒否、404 は対象なし、500 / 503 は内部・一時障害です。
- 保存結果が不明なら結果画面または履歴の「同じ記録を再送」で同一 UUID・本文を再利用します。401 は同じ認証世代で1回だけ更新・再送します。409 は上書きせず停止します。再試行用の直近の内容はメモリのみで、再読み込みや認証変更後には残りません。
- ゲストや認証確認中に始めた練習は途中ログインでも保存しません。途中でアカウントが変わった回も保存対象外です。開始済み通信の取消はサーバーでの取消を保証しません。別の本人への再送や古い応答の表示は抑止します。
- ホーム・演奏練習・結果のリンクから `/history/` を開けます。詳細は `/history/?id=練習UUID` で静的配信にも対応します。表示は端末地域、取得不可時は Asia/Tokyo です。メニュー名は静的教材と照合します。
- 一覧の `limit` は既定20、範囲1〜100。`practice_menu_id` で絞り込み、`next_cursor` がある場合のみ同じ条件で `cursor` を渡します。「さらに読み込む」は既存行を維持し、「更新」は先頭から取得します。新しい先頭行は再取得時に見えます。ページ間の全履歴を同一時点には固定しません。

## Phase 5 の統計とホーム

ログインするとホームの「学習進捗・練習履歴」に総練習時間、総回数、継続練習日数、学習完了率と今日までの7日分の練習時間が表示されます。ゲストにはログインの案内だけを表示し、統計の取得や記録の保存は行いません。

- `GET /api/v1/statistics/summary?timezone=Asia%2FTokyo` は累計と今日・今週・今月の正味秒数を返します。継続は今日、今日が空なら昨日から空白日まで数えます。完了率は有効レッスンだけで計算し、小数第1位に丸めます。母数0なら0%です。
- `GET /api/v1/statistics/practice-time?from=2026-12-10&to=2026-12-17&unit=day` は開始日を含み終了日を除く1〜366暦日が対象です。日・月曜始まりの週・暦月を選べます。範囲外は切り、空区間は0、`by_menu` は記録のあるメニューのみです。`practice_menu_id` で両方を絞れます。
- 地域は端末の IANA 名、取得不能・省略時は Asia/Tokyo です。完了・途中終了とも保存済みの正味秒数を現地開始日にまとめて計上します。未来の開始は基準時刻まで除外します。非公開になったメニューの過去記録も対象です。
- 各操作は JWT 本人の条件、RLS、読み取り専用の REPEATABLE READ を使います。集計結果は永続化せず、初回保存前でも有効な教材数を返します。201・再送200のあと、ホーム表示中または次回訪問時に再取得します。認証世代が変われば先の応答を破棄します。取得失敗時の「再取得」は記録を再送しません。
- [リクエストと JSON 例](docs/design/api-design.md)、[集計 SQL と計測](docs/design/index-design.md)、[試験結果](docs/design/test-plan.md) を参照してください。再現には `make test-db-all` と、`make setup-browser` 後の `make test-browser-all` を使います。本番 Supabase は未適用です。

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
| `make db-init` | 開発 DB の起動と専用ロールの初期化・再検査 |
| `make test-db-all` | PG 17・18 の独立結合試験、ロールバックと再適用 |
| `make setup-browser` | 固定版 Playwright と Chromium の準備 |
| `make test-browser-all` | 17・18 の DB・HTTP・実ブラウザ試験 |
| `make migrate-up` | 未適用のマイグレーションを適用 |
| `make migrate-down` | 最後に適用したマイグレーションを1つ戻す |
| `make migrate-status` | ローカル DB のマイグレーション状態を読み取り専用で表示 |
| `make check-supabase-db` | 専用 Compose 設定で Supabase への TLS 接続と読み取り専用クエリを確認 |

### テストとビルド

```sh
npm --prefix frontend ci
npm --prefix frontend run typecheck
make lint-frontend test-frontend
npm --prefix frontend run build

make lint-backend test-backend
(cd backend && go mod verify && go build ./...)

docker compose --env-file .env --env-file .env.roles -f compose.yaml config --quiet
make build
```

Next.js の静的ビルドは `frontend/out/` に出力されます。Go の HTTP テストには標準ライブラリの `testing` と `httptest` を使います。

## 将来のデプロイ構成

- **Vercel Hobby** のルートを `frontend/` に設定し、`npm run build` で静的エクスポートを `out/` に出力します。Vercel のビルド環境に `NEXT_PUBLIC_API_BASE_URL`（Render の HTTPS URL + `/api/v1`）と Supabase の公開設定を入れます。公開オリジンとコールバック URL を Supabase の URL 設定と合わせます。[Vercel Hobby](https://vercel.com/docs/plans/hobby)、[モノレポ設定](https://vercel.com/docs/monorepos)
- **Render Free** の Web Service はルートを `backend/` に設定し、同ディレクトリの Dockerfile の `production` ステージを使います。Render 側の `PORT`、`APP_ENV=production`、`SUPABASE_URL`、`DATABASE_URL`、`CORS_ALLOWED_ORIGINS`（Vercel の公開オリジン）を設定します。ルート証明書を Secret File に置いた場合は接続文字列の `sslrootcert` から `/etc/secrets/<filename>` を参照します。ヘルスチェックパスは `/api/v1/ready` です。[Render Free](https://render.com/docs/free)、[環境変数と Secret Files](https://render.com/docs/configure-environment-variables)、[ヘルスチェック](https://render.com/docs/health-checks)
