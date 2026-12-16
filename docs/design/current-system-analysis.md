# 現行システムの調査

2026-12-15 追記。Phase 1 で [移行](migration-plan.md)、[権限と RLS](database-security.md)、[GORM モデルと本人 tx](architecture.md)、[結合テスト](test-plan.md) をローカル実装した。

Phase 2 では `internal/auth.CurrentUserID`、`internal/repository/user.go`、`internal/service/user.go` を追加した。`Required` の確認済み本人だけを渡し、本人の存在確認と初回保存時の初期化を分ける。既存3ルートは UserService を呼ばない。Phase 2 終了時点の記録保存の呼び出し元は結合テストだけで、フロントエンド・JWT 検証条件・HTTP 契約は同じ。

Phase 3 では `cmd/api/main.go` が進捗 Service を注入し、`internal/router/router.go` に GET 一覧と PUT 完了を登録した。Next.js の `app/lessons/page.tsx` と `components/lesson-detail.tsx` は `features/lessons/progress.tsx` を介して進捗を共有する。既存の `advance` の最終ステップだけが保存の起点。教材10件の表示順、ID、指板、TAB、練習処理は変更していない。

2026-12-16 追記。Phase 4 の `app/practice/page.tsx` は通常完了、明示的な途中終了、保存しない中断を区別する。`components/use-transport.ts` の累積稼働時間と `lib/practice-session.ts` がカウントイン後の開始時刻と正味秒数を確定し、`PracticeResultProvider` が保存と一時表示を管理する。`app/history/page.tsx` の一覧と詳細は実際の本人 API を利用する。`cmd/api/main.go` が本人 Service を学習と練習に共有し、既存5操作に練習3操作を追加した。[実装結果と検証範囲](test-plan.md) を参照。

2026-12-16 追記。Phase 5 で GET /statistics/summary と GET /statistics/practice-time を追加し、承認済みの10操作が揃った。ホームの #records で `HomeStatistics` が本人の4指標と直近7暦日を表示する。認証確認中とゲストには `RecordsNotice` を表示する。既存の進捗・練習保存成功通知を使い、画面外では集計通信を行わない。DB 構造、教材、練習タイマー、認証設定の変更はない。[統計処理](architecture.md) と [検証記録](test-plan.md) を参照。

以下は Phase 1 前の調査記録。共通接続と SQL 未作成の記述は当時の状態を示す。

2026-12-14、`feature/#11` の `22f6613` が基準。初回調査の開始時は Git 作業ツリーがクリーンで、ルートに docs と AGENTS.md はなかった。今回の更新開始時には前回の docs/design 配下15ファイルが未追跡。作業指示の RTK.md、[README](../../README.md)、[frontend/AGENTS.md](../../frontend/AGENTS.md)、[マイグレーション規約](../../backend/migrations/README.md) を確認した。以下のファイル名は各節のルートからの相対パス。動作実績は README の12月8日・9日の記録と依頼者の確認結果。今回、実ログインやアプリの起動は行っていない。

## 画面と状態（frontend/）

`next.config.ts` は静的 export、末尾スラッシュあり。`app/layout.tsx` で AuthProvider → PracticeResultProvider → AppShell を配置し、`components/app-shell.tsx` の共通ヘッダーに AccountControls がある。CSS は `app/globals.css` を起点とする。

|画面・ファイル|実装済みの表示とデータ源|未実装部分と接続候補|
|---|---|---|
|`app/page.tsx` Home|「今日のレッスン」は固定の lessons[0]。タイトル・目安分・ステップ数、学習マップのリンク先は 1,3,8,5。練習・メトロノームへのリンクと #records の RecordsNotice|個別のおすすめ選定なし。記録欄は案内のみ。将来は集計と履歴へ|
|`app/lessons/page.tsx` Lessons|初心者コースの一覧、奏法比較。チュートリアルも同じ配列|完了マーク用に本人の完了一覧を一括取得|
|`app/lessons/[id]/page.tsx`、`components/lesson-detail.tsx`|generateStaticParams で各 ID を出力。LessonDetail は配列順で次を決め、advance の最終操作で finished を立てる。step も画面内のみ|最終操作に保存を接続。最終ページの表示だけでは完了しない|
|`components/fretboard.tsx`、`components/technique-diagram.tsx`|Fretboard は弦・フレット・表示フラグ、TabScore はイベント列と active で描画・追従。教材内に固定の TAB 例と指板例、TechniqueDiagram に奏法図|独立した指板シミュレーター画面や演奏履歴はない。埋め込みガイドを維持|
|`app/practice/page.tsx` Practice / Player|一覧は phrases のプレビュー・難度・BPM 等。`?phrase=` で選択可。不明なら一覧。再生中の音、運指、休符、ループ、音価、クリックは一時状態|絶対時刻・保存 UUID・通信は未実装。1周目からの途中保存と保存しない中断を追加予定|
|`app/results/page.tsx` Results|直近1回のタイトル、BPM、秒数、完奏回数、該当時の音価、再練習リンク。空なら RecordsNotice|保存状態も過去一覧もない。結果表示と保存成功を分ける|
|`app/metronome/page.tsx` Metronome|初期60 BPM、4拍、音あり。tap、拍子、音、再生はローカル|練習メニューとの関連や保存はない|
|`app/auth/callback/page.tsx` finishLogin|PKCE の exchangeCodeForSession、成功時ホーム、失敗表示|アプリ用のユーザー行は作らない|

### 静的データの対応表

`lib/content.ts` の Lesson は数値 id、title、subtitle、minutes、theme、任意の technique（level、comparison）、steps（title、text、tip、任意の points、visual）。TechniqueVisual は pick / two-finger / slap。**順序は配列、URLは ID**。並べ替え時に連番を振り直せない。

|配列順の ID|内容|
|---|---|
|1, 2, 3, 4|楽器の概要、構え、弦とフレット、音出し|
|8, 9, 10|ピック、ツーフィンガー、スラップ|
|5, 6, 7|TAB、リズム、最初のフレーズ|

Phrase は文字列 id、title、subtitle、level、bpm、color、notes、任意の loopRest、scaleTip、positionGuide。`lib/music.ts` の TimedEvent は TimedNote（string は弦番号、fret、beats）または TimedRest（rest が true、beats）。Note は任意の fingering（音名、指、移動ヒント）を追加。音価選択 PracticeNoteBeats は 1 または 0.5。

|ID|メニュー|初期 BPM|
|---|---|---:|
|first|はじめての4ビート|60|
|walk|小さなウォーキング|70|
|strings|2本の弦を行ったり来たり|65|
|groove|はじめての8ビート|60|
|scale-round-trip|ドレミ 基本の往復|60|
|scale-thirds|ドレミ 3度インターバル|60|

`cMajorPosition`、`scaleNotes`、`quarterRest` と `lib/practice.test.ts` を照合。往復は上り終端と下り先頭の高いド（1弦5F、小指）を1拍休んで両方弾く。下り後の1拍は次周へ進む場合だけ loopRest で付く。音価を変えても休符は1拍。3度は基本2〜5Fを人差し指から小指で分担し、4〜7Fへ移って1オクターブを超える1弦7Fのレを小指、戻りの5Fのドを中指で押さえる。移動ヒントは添字12〜14。データの再作成は不要。

### 計時と結果の寿命

1. Player は初回 play 時だけ practiceOwner にアカウントの signal または null を固定する。`components/use-transport.ts` の useTransport は performance.now と累積値で elapsed（ms）を更新。Web Audio でクリックを先読みし、音が使えなくても表示は進む。pause と非表示時は計時停止。再開は累積を保持。
2. `timeline` は4拍カウントイン後に位置と周回を返す。非ループの自動終了、またはループで1周以上完奏後の終了ボタンから finish。completedCycles が0、または finished.current が真なら処理しない。seconds は `max(0, round((elapsed - 240000 / bpm) / 1000))`。休符と最後の部分周も経過に含む。clampBpm は30〜220。
3. resetPractice は時間・周回基準・終了ガード・所有者をリセット。停止中のテンポ・音価変更でも呼ぶ。一覧へ戻る、画面破棄、リセットでは結果を確定しない。非表示による一時停止とは異なる。
4. `components/practice-result-provider.tsx` の PracticeResult は phraseId、title、bpm、seconds、cycles、任意の noteBeats。showResult は現在と同じ有効な所有者だけ受け付け、`/results/` でのみ表示。離脱、再読込、所有者変更で消える。永続層に使える状態管理ではない。

### 認証と通信

- `lib/supabase/client.ts` の getSupabaseClient は設定済みブラウザーで共有。PKCE、persistSession、autoRefreshToken を有効化し、URL の自動処理は無効。`features/auth/auth-provider.tsx` の AuthState は checking / guest / unavailable / authenticated。onAuthStateChange が匿名を除外し、UUID 変更・退出時に旧 AbortController を中止。ログアウトは local スコープ。
- `features/auth/account-controls.tsx` の AccountControls は getCurrentUser の結果を signal ごとに表示。full_name は表示用で、メール等にフォールバック。RecordsNotice はゲストにログイン導線、未設定に利用不可案内、認証済みに今後対応の案内。
- `lib/api/client.ts` の getJSON は GET、Bearer、no-store、リダイレクト拒否、signal 合成、SDK の ID 照合、401 で1回更新再試行。getCurrentUser は id 一致と email の文字列型を検査。書き込み・フィールドエラー・保存再送は要拡張。
- README の旧 `leadbass-progress-v1` は frontend ソースに参照なし。読み込み、変更、削除、移行をしない。SDK の認証維持と学習記録の保存は別。

### 承認後の実装との差分（未実装）

現行の finish は完奏回数0を受け付けず、Results は完了を前提に描画する。今後は自動完了と既存のループ完奏終了を維持し、別の明示的な途中終了経路を追加する。途中終了でも1秒以上なら保存でき、ゲストは一時結果のみ。入力連打を両経路共通で防止する。

現行の四捨五入は表示用。例えば実測0.8秒が1秒になるため保存判定には使えない。計測元は useTransport のまま、[保存用の変換](database-design.md) を終了時の同一サンプルに適用する。結果の秒表示も保存対象では保存値にそろえる。今回 UI や既存タイマーは変更していない。

## API と運用（backend/）

|根拠|現状と設計への影響|
|---|---|
|`go.mod`、`cmd/api/main.go` run|github.com/Fukui131/LeadBass/backend。Gin、GORM、pgx、goose v3。起動時 Ping 失敗は警告、終了時プールを閉じる。router.New には現在 origins、ping、verifier を渡し、業務用 DB は未注入|
|`internal/router/router.go` New、`internal/handler/{health,user}.go`|クエリ非記録、Recovery、プロキシ信頼無効、許可元と Authorization の CORS。Health、Ready、Me の GET 3本。Ready は2秒の Ping、Me は auth.CurrentUser をそのまま返す。業務エラー形式なし|
|`internal/auth/auth.go` New、Required、bearerToken|JWT は ES256 と RS256 を許可。署名、kid、iss、aud、exp、iat がある場合の検査、非ゼロの標準形 UUID sub。role と匿名フラグで403。未設定・不正は401。User は ID と Email。JWKS は5分更新、未知 kid は15秒ごとに1回まで更新要求|
|`Dockerfile` production|scratch に CA 群と API バイナリのみコピー。地域別の時刻データ、移行バイナリ、SQL は含めていない。統計と移行ジョブで別途考慮|
|`internal/config/config.go` Load、verifiedDatabaseURL|プロセス環境優先。SUPABASE_URL から issuer、CORS_ALLOWED_ORIGINS を検証。DATABASE_URL が DB_* より優先で production は必須。URL は verify-full、CA ファイル、接続タイムアウト既定5秒|
|`internal/database/postgres.go` Open、Ping、`diagnostics.go` Diagnose|自動 Ping 無効、GORM ログ Silent。最大接続/待機は開発10/5、本番5/2、アイドル5分、寿命30分。接続エラーを分類|
|`cmd/check-supabase-db/main.go` sessionPoolerHost、run|プロジェクトとの対応、Session Pooler 5432、Ping、読み取り専用 SELECT 1 を検査|
|`cmd/migrate/main.go` run、showStatus、`migrations/README.md`|goose Provider とセッションロック。status は読み取り専用で履歴表の有無を調べる。up と1段の down。SQL ファイルなし。実行用と移行用の接続設定は現状共通|

ルート `compose.yaml` は frontend 3000、backend 8080、db は PostgreSQL 18。`compose.supabase.yaml` は別プロジェクトで API のみ、既定18080、CA は読み取り専用。ルート・frontend・backend の `.env.example` と `backend/.env.supabase.example` で設定項目を確認。公開値は NEXT_PUBLIC_API_BASE_URL と Supabase の URL・公開鍵だけ。Makefile の setup、up、watch、lint/test、migrate-*、check-supabase-db の対象を区別する。実構成の調査結果は [DB セキュリティ](database-security.md) に集約。

既存の `frontend/lib/music.test.ts` は拍・ループ・音名・BPM、`practice.test.ts` は運指・休符を検査。`backend/internal/router/{router,auth}_test.go` は httptest とテスト鍵・模擬 JWKS で正常系、認証拒否、鍵更新、CORS 等を検査。config、database、cmd/check-supabase-db に設定・診断・ホスト検査がある。記録系のテスト、画面のアカウント分離試験は [今後の計画](test-plan.md)。
