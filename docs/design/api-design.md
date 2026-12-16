# REST API 設計

ベースは `/api/v1`。承認済み10操作（既存3、進捗2、練習記録・履歴3、統計2）をローカル実装した。全 DTO、必須項目、エラーの適用先は [OpenAPI](openapi.yaml) を正とする。[OpenAPI 3.0.4](https://spec.openapis.org/oas/v3.0.4.html) は既存の 3.0 系検証・生成ツールとの互換性を優先。3.1 以降の JSON Schema 機能は不要。

## 操作一覧

以下のパスはベースからの相対表記。指定がない限り path 変数、query、本文、ページングなし。GET は安全・冪等。保護対象は本人のみ。

|状態・認証|操作|入力 → 成功応答|利用箇所・処理・表|
|---|---|---|---|
|既存・公開|GET /health|なし → 200 Health|稼働確認。DB なし|
|既存・公開|GET /ready|なし → 200 Health|運用監視。接続プール Ping、失敗は503 UnavailableStatus。表の存在・権限は保証しない|
|既存・必要|GET /users/me|なし → 200 CurrentUser|AccountControls。検証済み id と email を返す。DB 初期化なし。既存クライアントの型検査を維持|
|実装済み・必要|GET /lesson-progress|なし → 200 ProgressList|一覧と詳細。lesson_progress を本人で絞り lesson_id 昇順。完了行だけを返し、非公開分は画面の教材集合で除外。総数は教材数で制限|
|実装済み・必要|PUT /lesson-progress/{lessonId}|正整数 ID、Completion → 201 初回 / 200 再送 Progress|LessonDetail.advance。users、lessons、lesson_progress。完了状態を指定。初回日時を保持|
|実装済み・必要|POST /practice-sessions|SessionInput → 201 初回 / 200 再送 Session|Player 終了時。users、practice_menus、practice_sessions。同じキー・別内容は409|
|実装済み・必要|GET /practice-sessions|任意 limit、cursor、practice_menu_id → 200 SessionPage|履歴。本人の practice_sessions を開始日時の降順で限定取得。メニュー絞り込み可|
|実装済み・必要|GET /practice-sessions/{sessionId}|UUID v4 → 200 Session|履歴の1件表示。practice_sessions の本人 + id、不在・別人は404|
|実装済み・必要|GET /statistics/summary|任意 timezone → 200 Summary|ホーム記録欄。practice_sessions を日別集計し、lessons と lesson_progress で進捗算出|
|実装済み・必要|GET /statistics/practice-time|必須 from、to、任意 unit、timezone、practice_menu_id → 200 PracticeTime|推移表示。practice_sessions の期間集計とメニュー内訳。期間制限あり|

教材一覧・詳細は静的出力と重なるため4操作とも不要。ログイン専用初期化、プロフィール編集、履歴修正・削除、退会、進捗取消の公開 API も初期対象外。管理者向け API も設けない。途中終了は既存練習画面への追加要件で、同じ POST を利用する。

## 応答の読み方

すべて JSON。下表の列は必須で、追加操作は所有者 ID を返さない。個別の型・数値範囲と null 許可は OpenAPI に従う。

|型|フィールドと意味|
|---|---|
|Health / UnavailableStatus|status は ok / unavailable。後者は ready だけ|
|CurrentUser|id は UUID、email は文字列（クレームがなければ空文字）|
|Progress / ProgressList|lesson_id と completed_at の組。リストは items にその配列を格納。未完了は配列に出さない|
|Session / SessionPage|後述の登録例に created_at を加えた1件。ページは items と next_cursor。最終頁のカーソルだけ null|
|Summary|timezone、total_seconds、session_count、today_seconds、week_seconds、month_seconds、streak_days、completed_lessons、active_lessons、completion_percent。未記録でも active_lessons は実際の有効件数|
|PracticeTime|timezone、from、to、unit、buckets、by_menu。両配列の各要素に duration_seconds と session_count を含み、前者には区間の from と to、後者には practice_menu_id を付ける|

## 通信とエラー

- クライアントは `Accept: application/json`、保護対象には単一の `Authorization: Bearer <access_token>`、JSON 本文には `Content-Type: application/json`。認証応答は Cache-Control: no-store。公開2操作に認証不要。新規操作は JWT → 認可 → 形式検証 → Service の順。所有者の指定欄は設けない。既存 me は余分な user_id クエリを無視する。
- 新規操作は未知・重複の入力キー、空必須値、余分な JSON、整数欄の小数、未定義 query、許可しない本文を400。新規書込は単一 JSON オブジェクト。日時は RFC 3339 の UTC Z、入力は秒または小数1〜3桁で実在時刻、出力は UTC（練習の開始・終了はミリ秒まで、DB が設定する登録・完了日時はマイクロ秒まで）。日付は実在する YYYY-MM-DD。練習 UUID は v4 の小文字・ハイフン形式。本人の sub は既存の JWT 検証に従う。
- エラーは既存の `{"error":"unauthorized"}` と同じ文字列キー。任意の fields は項目名と短い理由コードだけ。例 `{"error":"validation_error","fields":{"bpm":"out_of_range"}}`。アプリが日本語に変換し、生の入力や内部例外を返さない。ready の503だけは従来の `{"status":"unavailable"}`。リバースプロキシの非 JSON エラーは通信失敗として扱う。

|HTTP|使い分け|
|---|---|
|200 / 201|取得と同一再送 / 初回作成。201 は作成行を返す|
|204|CORS プリフライト成功。業務 API では未使用|
|400 validation_error|形式、時刻整合、期間、カーソル不正。利用者が修正するまで再送しない|
|401 unauthorized|Bearer 不在・不正・期限切れ・検証未設定。WWW-Authenticate は Bearer。既存クライアント同様、同一所有者で更新後1回だけ再試行|
|403 forbidden|有効な JWT だが匿名または role 不許可。認証更新で再試行しない|
|404 not_found|本人の記録が見つからない、新規保存先の教材が未知・無効。別人の存在を示さない|
|409 session_conflict|同一所有者の同一 UUID に別の本文。自動で新しい UUID を発行しない|
|429 rate_limited|新規操作で許容リクエスト数を超過した場合の予約。Retry-After があれば秒数を待つ。閾値は運用前に決定|
|500 internal_error|予期しない内部障害。詳細は伏せ、記録の有無を照合可能にする|
|503 service_unavailable|新規操作で DB 接続・タイムアウト等の一時障害。ready は上記例外形式|

既存3操作は業務 tx なし。新規操作は [所有者を設定した tx](database-security.md) が必須。読取は READ ONLY、複数集計の整合には REPEATABLE READ、書込は READ COMMITTED。JWT 更新や通信待ちは tx の外。新規7操作に401/403/429/500/503と入力違反時の400を共通適用する。

## Phase 3 の HTTP 実装

`internal/handler/lesson_progress.go` で正の int32 と `application/json` の本文（上限1 KiB）を検査する。`completed` キー1個と boolean の true だけを受け付ける。余分な query、GET 本文、未知・重複・大文字違いのキー、後続 JSON は400。認証の拒否が入力検証より優先される。`internal/handler/errors.go` は権限・RLS 異常を500、接続障害・期限切れ・キャンセルを503に変換する。切断済みクライアントには応答が届かない場合がある。429は運用時の予約で、今回レート制限は導入していない。

## Phase 4 の HTTP 実装

`PracticeHandler.Save` は最大4 KiB の JSON を `strictjson.Object` で検査する。キーの大小文字、重複、未知、欠落、型違い、後続 JSON を拒否する。単一の `application/json` と7項目が必要。日時は `Moment` に従い UTC Z のみ。オフセット付き文字列は400。Service は同一瞬間を UTC ミリ秒で比較し、.1Z と .100Z は等価に扱う。`List` の query は limit / cursor / practice_menu_id のみ。期間指定は統計の契約であり、履歴への指定は400。`Detail` は query なし。401・403の判定を先に行い、競合は `{"error":"session_conflict"}` で409を返す。

## 完了・練習保存の手順

Google ログイン、ゲスト利用、全 GET は users を作らない。本人行がまだなくても進捗一覧は `{"items":[]}`、履歴一覧は `{"items":[],"next_cursor":null}` で200。詳細だけは404。Summary の本人値はすべて0で有効教材数と地域を返す。PracticeTime は0埋めの区間と空の by_menu を返す。

1. PUT の本文は `{"completed":true}` のみ。POST は下の7項目のみ。JWT 検証・本人 UUID 取得・Go の認可と形式/範囲検証を済ませてから BEGIN。本人の RLS 設定成功後、PUT と POST は本人の既存行を先に照合し、新規だけ教材の有効性を事前検証する。POST の未来判定も新規だけ行う。検証を通過したら users に sub を INSERT し、id の競合は DO NOTHING。初回 PUT と POST が並行しても1人1行。失敗時は初期化も含めて rollback。
2. 本人と対象キーで既存行を調べる。PUT と POST は手順1で見つけた行を再利用できる。存在する PUT は初回日時で200。POST は `(user_id, id)` をキーに、practice_menu_id、bpm、duration_seconds、started_at、ended_at、status の6値を比較する。ID 文字列・状態は完全一致、整数は数値、両日時は解析後の UTC エポックミリ秒で照合（`.1Z` と `.100Z` は同一）。created_at は比較しない。一致なら元の created_at ごと200、相違は409。JSON のキー順や日時の末尾ゼロには依存しない。**無効化後の同一再送にも先にこの判定を適用**する。
3. 新規時だけ台帳の有効行を条件に INSERT ... SELECT、複合 PK に ON CONFLICT DO NOTHING RETURNING を使用。対象判定は当該文のスナップショット基準。返却行ありなら201。0行なら**次の文**で本人キーを再読込し、同時作成なら手順2と同じ6値比較（PUT は初回時刻を維持）、不在なら404で rollback。単一文内の旧スナップショットに依存しない。初期化だけの行を残さない。
4. 既存行への UPDATE は行わない。失敗は全体 rollback。commit の結果が不明・応答喪失なら同じ入力で再送し、二重計上を防ぐ。別の利用者が同じ UUID を使っても独立。別 UUID で同じ内容を送ると別の練習になるのでクライアントは開始時に一度だけ採番し、終了イベントを一度に制限する。

```json
{
  "id": "11111111-1111-4111-8111-111111111111",
  "practice_menu_id": "scale-round-trip",
  "bpm": 60,
  "duration_seconds": 17,
  "status": "completed",
  "started_at": "2026-12-14T05:00:04Z",
  "ended_at": "2026-12-14T05:00:21Z"
}
```

応答はこの7項目と created_at。例では4拍の後に17秒練習した。`completed` は自動完了または既存のループ完奏終了、`interrupted` は1周目を含む明示的な途中保存。音価・完奏回数は送らない。

### 時間と再試行の境界

- [時間定義](database-design.md) に従って端末が整数化前に検査し、正味秒を切り捨てる。Go は整数 BPM 30〜220、正味1〜21,600秒、`0 < ended_at − started_at ≤ 86,400秒`、`正味秒 ≤ 経過秒` を検証する。境界はミリ秒単位の差で比較し、DB も [制約 T](table-definitions.md) で保証する。
- 時刻は年0001〜9999、UTC Z、秒以下なしまたは1〜3桁。桁超過、実在しない日時、逆転、範囲違反は400。新規登録ではサーバーの受信時刻を基準に開始・終了のいずれかが5分を超えて未来なら400。5分ちょうどは許容する。初回送信前の端末時刻の急変は単調時計との矛盾を確認し、時刻補正を案内する。過去側は再送遅延と区別できないため一律の期限を設けず、異常に長い時刻差は経過上限で拒否する。丸めや現在時刻への置換は行わない。未来判定は既存キーの再送照合後、新規挿入前に行う。
- JWT から演奏やゲスト開始の真偽を証明することはできない。公式クライアントは初回操作の UUID・本文・所有者を固定。通信断・401更新後も同じ認証世代だけで再試行し、別アカウントのトークンを用いない。401 は更新1回、結果不明時の再送は本人の操作に限る。保存済みの行はログアウトで削除しない。

## ページングと集計

- 履歴は開始時刻と id の両方を DESC。offset は任意頁へ移れるが深い読飛ばしと先頭追加による位置ずれがあるため、カーソルを採用。limit 既定20、1〜100。limit + 1 件を読み、余りがあれば返した最後の組から next_cursor を作る。末尾は null。次は同じ絞り込みと cursor を送り、組の厳密な小なりで続ける。後から追加された新しい行は先頭の再取得で見る。全頁通算のスナップショットは保証しない。
- cursor は `v=1`、started_at（UTC Z、DB から読んだ時刻を小数3桁固定で損失なく表現）、id（UUID v4）、practice_menu_id（未指定は null）の4キーを持つ UTF-8 JSON をパディングなし base64url 化、上限512文字。長さと文字種を確認して逆変換し、復号失敗、欠落・重複・未知キー、版・型・値不正、フィルター不一致は400。メニュー変更時は先頭へ戻す。limit だけの変更は可。署名なしの位置指定で、改変されても所有者・SQL・上限には影響させない。他人のカーソルでも参照元の行の存在は確認せず、JWT 本人内の位置としてだけ扱う。境界より古い追加行は次頁に出ることがある。有効な形式で該当行なしのフィルターは空で200。
- 集計の [定義](database-design.md) に従う。timezone は実装環境の Go と PostgreSQL で使える IANA 地域名または UTC に限定し、Local・固定オフセット・不明値は400。ブラウザーは Intl.DateTimeFormat().resolvedOptions().timeZone を両統計 API の query に渡す。取得不能・未指定は Asia/Tokyo。空文字は400。地域変更時は保存時刻を変えず過去を含めて再集計。64文字まで。Etc/GMT 系の時差指定も拒否する。from 含む、to 除外、1〜366暦日。unit は day（既定）/ week / month。配列は区間開始日昇順、端は指定範囲で切り、内訳はメニュー ID 昇順。空の期間も区間はゼロ、内訳は空配列。practice_menu_id 指定は双方に適用。例として from=2026-12-13、to=2026-12-15、week は日曜1日と月曜1日の2区間。


## Phase 5 の統計取得

両方とも Required → CurrentUserID → StatisticsHandler → StatisticsService → StatisticsRepository を通る。入力・出力は service/statistics.go の専用型で、DB 行は直接返さない。クエリの未知・重複・空の値、GET の本文、範囲外、地域や単位の不正は400。記録のない本人にも200、未認証401、権限不正403。DB 例外は500、一時障害は503。429 は契約上の制限応答で、今回レート制限器は追加していない。

例は東京で2026年12月14日（月）の練習前に照会し、前日に first を60秒と10秒練習した場合。

```http
GET /api/v1/statistics/summary?timezone=Asia%2FTokyo
```

```json
{"timezone":"Asia/Tokyo","total_seconds":70,"session_count":2,"today_seconds":0,"week_seconds":0,"month_seconds":70,"streak_days":1,"completed_lessons":3,"active_lessons":10,"completion_percent":30}
```

```http
GET /api/v1/statistics/practice-time?from=2026-12-13&to=2026-12-15&unit=day&practice_menu_id=first
```

```json
{"timezone":"Asia/Tokyo","from":"2026-12-13","to":"2026-12-15","unit":"day","buckets":[{"from":"2026-12-13","to":"2026-12-14","duration_seconds":70,"session_count":2},{"from":"2026-12-14","to":"2026-12-15","duration_seconds":0,"session_count":0}],"by_menu":[{"practice_menu_id":"first","duration_seconds":70,"session_count":2}]}
```
