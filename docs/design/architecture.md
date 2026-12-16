# システム構成と責務

現行の配布・認証経路を維持する。Phase 1 のローカル DB 基盤と Phase 2 の本人管理を実装済み。Phase 3 では進捗 API と画面を接続した。Phase 4 で練習登録・履歴と画面を接続した。Phase 5 で統計2操作をホームに接続した。通信の順序は [シーケンス図](sequence-diagrams.md) を参照。

```text
ブラウザー ← 静的 HTML / JS / CSS ← Next.js export（将来 Vercel）
  ├─ Google OAuth / PKCE・更新 → Supabase Auth
  └─ HTTPS / Bearer → Gin（将来 Render）← 公開 JWKS を使った検証
                        └─ GORM / pgx → 開発 PostgreSQL 18
                                      または Session Pooler → Supabase PostgreSQL 17
移行作業者 → cmd/migrate（goose 専用接続）→ 同じ対象 DB
```

## フロントエンド

- `frontend/app` と `components` は教材、操作、指板・TAB、タイマー、クリック音、結果を担当。`lib/content.ts` を静的配信する。Route Handlers、Server Actions、Supabase Data API は使わない。
- `features/auth` の AuthProvider が同一ログイン期間だけ有効な AbortSignal を管理する。`lib/api/client.ts` の `createAPI` は送信前に本人を照合し、GET / PUT / POST で401を受けたらセッションを再取得する。更新済みトークンを利用できなければ同じ signal 内で [refreshSession](https://supabase.com/docs/reference/javascript/auth-refreshsession) を共有する。再照合のうえ同じ本文を1回だけ再送する。応答待ちの上限は90秒。
- `features/lessons/progress.tsx` の LessonProgressProvider は AuthProvider の内側に置く。本人 ID または signal が変わると `lib/lesson-progress.ts` のストアを作り直す。別人や同じ UUID の再ログインで通信・再試行・描画を引き継がない。練習の保存状態は一時結果と分けて管理する。
- 一覧と詳細の `useLessonProgress` が表示時にまとめて GET し、取得中は重複させない。完了取消がないため、同じ認証世代内だけ GET と PUT の確定行を ID でマージする。保存中は同じ ID の送信を抑止し、保存未確認なら手動再送できる。GET の失敗は空一覧と区別する。
- 詳細を開いた時点の signal を固定し、最終操作まで認証が維持された場合に保存する。ゲストや確認中に開始した回は途中ログインでも送らない。認証状態が変化した場合だけ明示的に最初からやり直せる。Web Storage への記録や後送キューは設けない。

保存要求ごとに開始時のユーザー UUID、AbortSignal、セッションの識別情報をメモリに保持する。同一 UUID への再ログインでも別の認証世代として扱う。トークン更新だけなら同じ世代を維持し、送信・再送前に SDK セッションと突き合わせる。logout 開始時は新規送信を止め、退出・切替時に中止と破棄を行う。中止はサーバー処理の取消を保証しない。送信済み要求の JWT は元の本人に固定され、別人の応答・未送信分を新所有者に引き継がない。永続キューは作らない。

## Phase 1 で実装した境界

- `backend/internal/config/local.go` は Docker 内の移行と統合試験専用。`cmd/migrate` は環境と接続後の DB・バージョン・ロール・履歴配置を検査する。`config.Load` のローカル API は leadbass_api のみ。管理用 db-init、専用 migrate、通常 backend へ Compose が別々に設定する。
- `internal/model/models.go` の5型は全表をスキーマ修飾。外部キー列だけをマップして関連の自動保存を避ける。users は API で id だけを SELECT できるため created_at の自動 RETURNING を要求しない。子表の既定日時は DB から取得する。
- `internal/database/transaction.go` の WithUserTransaction は context、プール、検証済み uuid.UUID、コールバックと必要に応じた sql.TxOptions を受ける。ゼロ UUID と入れ子の本人 tx を拒否。読み取りは ReadOnly、集計は必要に応じて RepeatableRead を指定する。戻された tx を保持しない。

## Phase 2 の本人管理と Phase 3 の学習進捗

`Required` は検証成功時だけ非公開の型付きキーで Gin に User を格納する。既存の `GET /api/v1/users/me` は `auth.CurrentUser(c)` の id と email を返すだけで、DB は使わない。以下は新しい Handler と各業務 Service からの利用手順。Phase 3 から学習進捗に適用した。

- Handler は必ず `actor, err := auth.CurrentUserID(c)` で本人を確定する。未設定・型違い・不正形式・ゼロ UUID なら中断する。body、path、query、独自ヘッダーの user_id、email、user_metadata を本人として渡さない。Service は `ctx := c.Request.Context()` と検証済み `actor uuid.UUID` を受け取る。Gin、JWT、対象ユーザーの別引数は渡さない。
- `service.NewUserService(db)` に API ロールのプールを渡す。`Exists(ctx, actor)` は読み取り専用で、未作成なら false、DB 失敗ならエラー。呼出側で両者を区別する。保存前の存在確認は不要。
- `WithRecordSave(ctx, actor, validate, save)` は `database.WithUserTransaction` を一度だけ呼ぶ。各コールバックは `func(tx *gorm.DB, owner uuid.UUID) error`。同じ tx と owner を使い、元の db への切替、入れ子、個別の commit / rollback を行わない。外側の ctx でキャンセルと期限を引き継ぐ。
- 必要な事前照合は `validate` で行う。`EnsureExists` が今回挿入したときだけ、必須の `save` 成功後に `HasRecords` で本人の子行を確認する。親の新規挿入前には FK により本人の子は存在できない。空の初回保存は `ErrRecordRequired`、ゼロ UUID は `ErrMissingActor`。DB エラーはラップし、`errors.Is` / `errors.As` で識別する。内部エラーを直接 HTTP やログへ出さない。コミット失敗時には成功応答を返さない。

### 学習進捗の実装

`internal/handler/lesson_progress.go` の ProgressHandler が `LessonProgressService.List / Complete` を呼ぶ。`internal/repository/lesson_progress.go` は `List / Find / Active / InsertCompleted` を担当する。HTTP 専用の DTO は Handler に置き、内部の UserID を返さない。

1. **GET /api/v1/lesson-progress** は LessonProgress Service から `database.WithUserTransaction(ctx, db, actor, fn, &sql.TxOptions{ReadOnly:true})` を呼ぶ。Repository で `WHERE user_id = $1 ORDER BY lesson_id` とし、未作成でも `{"items":[]}` を返す。初期化、存在確認の先行クエリとも不要。
2. **PUT /api/v1/lesson-progress/{lessonId}** は正整数 ID と `{"completed":true}` を検証してから `WithRecordSave` を呼ぶ。`validate` で本人と lesson_id の既存完了を優先し、新規時に有効教材を確認する。無効化後の同一再送を拒否しない。初期化後、`save` で [確定した保存手順](api-design.md) に従い本人キーを照合し、有効教材に限定した INSERT … SELECT と複合 PK の競合処理を行う。事前確認と挿入の間の無効化も考慮する。
3. 競合などで挿入できなければ別の文で本人・lesson_id を再検索し、既存なら初回日時を保持、不在ならエラーで全体を取り消す。コミット後に初回201、再送200。未登録かつ無効・不在は404。HTTP エラー変換は handler.businessError に集約。
4. Phase 4 の練習記録も同じ `WithRecordSave` を使い、本人と記録 UUID で再送を照合する。既存6値の比較を新規用の未来時刻・有効メニュー判定より先に行う。履歴・統計の GET は初期化しない。


## Phase 4 の実装

- `app/practice/page.tsx` で `beginPractice` を初回スタート時に作成する。`useTransport` の稼働区間と停止時の値を観測し、終了時点で一度だけ `finish` を実行する。通信はタイマーから独立し、終了ボタンと自動完了が重なっても送信は1回。開始者の ID と signal が一致したときだけ `PracticeResultProvider` が送信する。
- `lib/practice-records.ts` の `practiceSaves` は進行中の ID と直近の固定済みリクエストを管理する。`createPracticeSession` は応答の6値と UUID を確認する。成功時の revision を契機に履歴を再読込する。`practiceHistory` は絞り込みと認証世代ごとに独立し、再取得で古い通信を取り消し、応答反映時にもリクエストを照合する。
- `app/history/page.tsx` は静的出力し、Suspense 内で query の id を解釈する。`getPracticeSessions` は20件ずつ、`getPracticeSession` は本人の詳細1件を取得する。フィルター切替と別アカウントへの変更で以前の履歴やカーソルを持ち越さない。履歴の表示は保存済みの列だけを使用する。
- `PracticeHandler` → `PracticeSessionService` → `PracticeSessionRepository`。読取は本人の読み取り専用 tx。書込は `WithRecordSave` で新規時の親子を原子的に確定する。SQL や通信エラーの詳細を API 応答に含めない。

## Phase 5 の統計

- ホームに限り `features/statistics/home-statistics.tsx` が `lib/statistics.ts` のメモリ上のストアを購読する。共通 API クライアントで2操作を並行取得し、型・値・内訳・区間の連続性を検証する。成功後だけ集計値を表示し、通信失敗・不正応答時には統計だけを再取得できる。
- `useLessonRevision` と `usePracticeResult` の保存成功回数を購読する。201 と再送200の確定で更新し、保存失敗・409では変更しない。ホームに戻ると改めて取得し、表示中の確定にも対応する。カウントを統計値として加算しない。旧データや統計をブラウザーの永続領域に書かない。
- 認証世代は既存の signal で分ける。対象地域・日付・保存成功回数が同じ間は自動の再取得を抑止する。日付変更タイマー、表示復帰、フォーカスで条件を再確認する。世代・条件変更、離脱時には進行中の通信を中止し、遅延した成功・エラーを反映しない。
- `StatisticsHandler` から1回の基準時刻を渡す。`StatisticsService` は地域・期間・単位・メニューを検査し、UserService の本人 tx で既存の読み取り権限だけを使う。詳細は [集計定義](database-design.md) と [SQL と実測](index-design.md) を参照。

## バックエンド

[ルート README](../../README.md) のレイヤー構成を継続。`backend/cmd/api` が接続と依存を組み立てる。以下は `backend/internal/` 配下。機能ごとの独立パッケージ群は今の規模では同じ配線が増えるため、各層内で user、lesson_progress、practice_session、statistics のファイルに分ける。

|場所|責務・変更点|
|---|---|
|config、database、auth|現行の設定、TLS・プール、JWT 検証を維持。database にトランザクション開始と本人 UUID の局所設定を集約|
|router|既存公開ルートと Required グループ、CORS・ログ・Recovery。追加 Handler を注入|
|handler、dto|HTTP の抽出、形式検証、CurrentUserID 取得、エラー変換。入出力専用型を使い、DB モデルへ直接 bind しない|
|service|検証済み UUID を必須引数にする。業務制約、初回作成、所有権、再送比較、集計境界、コミット判断。Gin に依存しない|
|repository、model|同一 tx による GORM クエリと DB 型。本人 UUID なしで個人データを検索する公開メソッドを設けない。静的マスターの検査もここで行う|

依存は router → handler → service → repository → database/model。HTTP 型を内側に渡さず context と型付き入力を渡す。差し替えが必要な Service の呼び出し先、時刻源、トランザクション内の操作だけ利用側で小さい interface または関数にする。汎用 CRUD 層や独自 DI 基盤を設けない。集計は DB でまとめ、DTO 組み立てとゼロ補完は Go。DB 取得行ごとの追加 SQL は発行しない。

本番用の scratch イメージには OS の zoneinfo を期待できない。Phase 5 では [Go 標準の time/tzdata](https://pkg.go.dev/time/tzdata) を API バイナリに組み込んだ。サイズがわずかに増える代わりにシステムファイルの追加が不要。地域名と境界が PostgreSQL の地域データと一致するかリリースごとに確認する。移行は別ジョブで実行する。

管理担当が初期設定を行い、goose は leadbass_migrator で実行する。常駐 API は非所有者 leadbass_api 専用の接続を使用する。各接続の資格情報は別に供給する。

書込は JWT・本人 UUID・入力の確認後に短い tx を開始し、先頭で set_config の局所値と戻り値を検証する。設定失敗時は直ちに rollback。成功時のみ同じ tx でユーザー初期化、対象確認、挿入・再読込を行う。読取も [RLS の本人設定](database-security.md) のため tx を使う。途中失敗は rollback、commit 成功後にのみ成功応答。外部通信やユーザー操作を tx 内で待たない。[GORM のトランザクション](https://gorm.io/docs/transactions.html) に従い tx 内でプール元の db を使わない。
