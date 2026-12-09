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
│   │   ├── database/      # PostgreSQL 接続とプール
│   │   ├── handler/       # ヘルスチェックと認証確認のレスポンス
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

別々のターミナルで `make dev-frontend` と `make dev-backend` を実行します。フロントエンドは http://127.0.0.1:3000 で開きます。Supabase の設定が空の環境でも、ホームからゲストとして利用できます。

### 環境変数

`make setup` は次のファイルを各 `.env.example` から作成します。すでに存在するファイルは保持されます。実際の設定ファイルは Git の対象外です。

| ファイル | 適用先 | 主な設定 |
| --- | --- | --- |
| `.env` | Docker Compose | `DB_USER`、`DB_PASSWORD`、`DB_NAME`、`POSTGRES_PORT`、`NEXT_PUBLIC_API_BASE_URL`、`NEXT_PUBLIC_SUPABASE_URL`、`NEXT_PUBLIC_SUPABASE_PUBLISHABLE_KEY`、`SUPABASE_URL`、`CORS_ALLOWED_ORIGINS` |
| `frontend/.env` | ホストで動かす Next.js | `NEXT_PUBLIC_API_BASE_URL`、`NEXT_PUBLIC_SUPABASE_URL`、`NEXT_PUBLIC_SUPABASE_PUBLISHABLE_KEY` |
| `backend/.env` | ホストで動かす Go | `APP_ENV`、`PORT`、`DB_HOST`、`DB_PORT`、`DB_USER`、`DB_PASSWORD`、`DB_NAME`、`DB_SSLMODE`、`DATABASE_URL`、`SUPABASE_URL`、`CORS_ALLOWED_ORIGINS` |

Go はプロセスの環境変数を `backend/.env` より優先します。接続に `DATABASE_URL` を指定すると個別の `DB_*` 設定より優先されます。CORS の許可オリジンはカンマ区切りで指定します。Compose の DB 認証情報を変更した際は、ホストで起動する Go の設定にも反映してください。PostgreSQL コンテナの初期ユーザー・パスワード・DB 名はボリュームの初回初期化時に設定されます。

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

学習進捗・練習履歴の保存と閲覧は今後対応します。旧 `localStorage` キー `leadbass-progress-v1` のデータはそのまま残り、現行アプリからは読み込み・更新・移行を行いません。Supabase SDK は PKCE とセッション維持に必要な認証情報をブラウザーに保存し、トークンを更新します。[Supabase の PKCE フロー](https://supabase.com/docs/guides/auth/sessions/pkce-flow)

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

チェックコマンドは設定されたプロジェクトの Session Pooler URL を確認し、GORM のプールで `PingContext` と読み取り専用トランザクションでの `SELECT 1` を実行します。API の期待値は順に 200、200、401 です。Supabase 用 API の公開ポートは `SUPABASE_API_PORT` で変更できます。ホストの Go API で同じ確認をする場合は、上のサブシェル内の `go run ./cmd/check-supabase-db` を `PORT=18080 go run ./cmd/api` に置き換えます。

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

`ready` は PostgreSQL の接続を最大2秒で確認します。API は DB が復旧すると接続を再利用できる状態に戻ります。

`users/me` には `Authorization: Bearer <access_token>` を送ります。JWT の署名・発行元・対象者・期限・ユーザー UUID を検証し、認証済みロールかつ匿名ユーザー以外に限って、検証済みトークンの情報を返します。Go は JWKS をキャッシュし、定期更新のほか未知の鍵 ID でも更新を試みます。クライアントから受け取った ID や変更可能な `user_metadata` を認可には使いません。GORM には Supabase Auth のユーザー権限が自動で引き継がれないため、今後のデータ操作では検証済み UUID で所有権を確認します。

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

マイグレーションは `backend/migrations/` に配置します。Compose では `make migrate-status`、`make migrate-up`、`make migrate-down` を実行します。ホストから操作する場合は `cd backend` の後に `go run ./cmd/migrate status`、`up` または `down` を使います。状態確認は読み取り専用で、履歴テーブルが未作成のときは未適用として表示します。適用・ロールバックは明示したときに実行されます。マイグレーションは goose で一元管理します。本番ではアプリ実行用とマイグレーション用の DB ロールを分け、それぞれ必要な権限だけを与えます。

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

docker compose config --quiet
make build
```

Next.js の静的ビルドは `frontend/out/` に出力されます。Go の HTTP テストには標準ライブラリの `testing` と `httptest` を使います。

## 将来のデプロイ構成

- **Vercel Hobby** のルートを `frontend/` に設定し、`npm run build` で静的エクスポートを `out/` に出力します。Vercel のビルド環境に `NEXT_PUBLIC_API_BASE_URL`（Render の HTTPS URL + `/api/v1`）と Supabase の公開設定を入れます。公開オリジンとコールバック URL を Supabase の URL 設定と合わせます。[Vercel Hobby](https://vercel.com/docs/plans/hobby)、[モノレポ設定](https://vercel.com/docs/monorepos)
- **Render Free** の Web Service はルートを `backend/` に設定し、同ディレクトリの Dockerfile の `production` ステージを使います。Render 側の `PORT`、`APP_ENV=production`、`SUPABASE_URL`、`DATABASE_URL`、`CORS_ALLOWED_ORIGINS`（Vercel の公開オリジン）を設定します。ルート証明書を Secret File に置いた場合は接続文字列の `sslrootcert` から `/etc/secrets/<filename>` を参照します。ヘルスチェックパスは `/api/v1/ready` です。[Render Free](https://render.com/docs/free)、[環境変数と Secret Files](https://render.com/docs/configure-environment-variables)、[ヘルスチェック](https://render.com/docs/health-checks)
