# 認可と DB 権限

## 読み取り調査（2026-12-14）

前回は Supabase MCP のプロジェクト一覧、PostgreSQL カタログの SELECT、Security Advisor で確認。今回は MCP のプロジェクト詳細と Dashboard を読み取り、SQL は実行していない。認証ユーザーの行・実資格情報は取得していない。

- LeadBass は ACTIVE_HEALTHY、PostgreSQL 17.12。通常表・パーティション親は public 0、auth 27（users あり）、realtime 3、storage 10、vault 1。extensions、graphql、graphql_public、pgbouncer は同種の表0。leadbass スキーマ、設計上の2専用ロールは未作成。
- postgres は CREATEROLE と BYPASSRLS、public の CREATE、auth.users の SELECT あり。anon、authenticated、authenticator、service_role は public の USAGE あり、CREATE と auth.users の SELECT はなし。service_role は BYPASSRLS。postgres 作成の public テーブルの既定 ACL に anon、authenticated、service_role が含まれる。これは現在の API 公開状態を証明しない。
- Advisor の警告1件は [漏えいパスワード保護の無効](https://supabase.com/docs/guides/auth/password-security#password-strength-and-leaked-password-protection)。Google OAuth ではパスワードを Google 側で扱うため、Supabase のパスワード登録時の検査はこの経路には働かない。Email 等を有効にしていれば別途影響を評価する。警告を理由に認証方式やプランは変更しない。
- **Data API 無効を確認済み**。MCP のプロジェクト詳細にスイッチがないため、LeadBass の Dashboard → Integrations → Data API → Settings で「Data API is disabled」を確認した。現在の公開スキーマ一覧、Auth のプロバイダー・匿名設定・JWT 寿命は今回未確認。公開前に再確認する。設定変更なし。

## ローカルへの適用（2026-12-15）

`backend/scripts/roles.sql` は既定の Docker 管理者 leadbass で実行する。単独の開発 DB に限って PUBLIC の DB 権限と public スキーマ権限を取り消し、専用2ロールを作成する。既存の不正な属性・所有者・権限・所属を検出した場合は自動昇格や削除をせず失敗させる。Supabase でこの初期化スクリプトを使用しない。

4番目の goose 版で6ポリシーと以下の API 列権限を付与する。親子の個人表は作成時点から RLS 有効、許可前は拒否。マスターは非公開と読取権限で保護する。Down で権限とポリシーを外しても RLS は有効のまま残す。

## 公開範囲とロール分離

業務データは Go から Session Pooler 経由の SQL だけで操作する。[Data API の保護](https://supabase.com/docs/guides/api/securing-your-api) に従い、未使用の Data API は無効を維持し、将来有効化しても leadbass を公開対象に含めない。Supabase Auth の Google ログイン・セッション更新は引き続き利用する。service_role キーと Secret key はブラウザーや公開環境変数へ渡さない。

|主体|与える範囲|与えない範囲|
|---|---|---|
|管理者（既存の運用者）|初期ロール、スキーマ、接続、既定権限の整備、将来の承認済み退会処理|アプリへの資格情報配布|
|leadbass_migrator|専用 LOGIN。対象 DB CONNECT、leadbass の所有・USAGE・CREATE、業務表・版管理表の所有、DDL・台帳変更・権限設定|管理ロール継承、他スキーマ変更、常駐 API 利用|
|leadbass_api|専用 LOGIN。CONNECT、leadbass の USAGE と下表だけ|所有、CREATE、TRUNCATE、TRIGGER、REFERENCES、版管理表、auth スキーマへの業務アクセス|
|PUBLIC、anon、authenticated、service_role、authenticator|leadbass への付与なし|同スキーマの USAGE / CREATE、全表・シーケンス・関数への権限|

### 所有者と実効権限

管理用は承認された作業に限って所有者権限を使える運用主体を指す。下表は運用上の用途。所有者は構造・権限の変更やデータ操作が可能で、通常の API に使わない。

|leadbass の対象|管理用|leadbass_migrator|leadbass_api|PUBLIC・anon・authenticated 等|
|---|---|---|---|---|
|users|将来の退会照合・対象削除|所有・移行|本人 SELECT / INSERT|なし|
|lesson_progress|退会時の連動削除確認|所有・移行|本人 SELECT / INSERT|なし|
|practice_sessions|退会時の連動削除確認|所有・移行|本人 SELECT / INSERT|なし|
|lessons|監査・復旧|所有・台帳管理|SELECT|なし|
|practice_menus|監査・復旧|所有・台帳管理|SELECT|なし|
|goose_db_version と関連シーケンス|監査・復旧|所有・版の読書き|なし|なし|

- 両専用ロールは NOSUPERUSER、NOBYPASSRLS、NOCREATEDB、NOCREATEROLE、NOREPLICATION。API は所有者にしない。[ロールメンバーシップ](https://www.postgresql.org/docs/17/role-membership.html) の直接・間接の INHERIT、SET、ADMIN を検査し、移行・管理ロールを付与しない。NOINHERIT だけでは SET ROLE を防げない。
- 管理者が両 DB で業務スキーマの所有者を leadbass_migrator にそろえる。goose 履歴を含め、作成時の current_role を同ロールに固定する。[ALTER DEFAULT PRIVILEGES](https://www.postgresql.org/docs/17/sql-alterdefaultprivileges.html) は実際の作成者を対象とし、継承元の既定 ACL は適用されない。全体付与をスキーマ別の取消では相殺できないため、全体・スキーマ別の両方を確認。新規表を API や公開ロールに一括付与しない。既存オブジェクトは別に検査し、PUBLIC への関数 EXECUTE も点検する。
- API の CONNECT は対象 DB、USAGE は必要なスキーマに限定する。PUBLIC 経由の CONNECT・TEMP、DB や public 等の CREATE、既存の間接付与を含めて検査する。拒否権限での上書きはできない。不要な権限が残れば共有利用者への影響を評価し、管理者の調整と再検査まで本番適用を保留する。Supabase の管理領域を一律に変更せず、ローカルに存在しない固有ロールは作らない。
- 管理用の秘密は初期設定・承認済み作業時だけ使用。API と移行ジョブにはそれぞれ専用の環境設定から DATABASE_URL（ローカルは DB_* も可）を渡す。相互の認証情報を同じプロセスに置かない。[事前準備](migration-plan.md) を参照。

### API の列権限

|leadbass_api|SELECT|INSERT 許可列|UPDATE|DELETE|
|---|---|---|---|---|
|users|id|id|不可|不可|
|lessons|id, is_active|不可|不可|不可|
|practice_menus|id, is_active|不可|不可|不可|
|lesson_progress|全列|user_id, lesson_id|不可|不可|
|practice_sessions|全列|created_at を除く全列|不可|不可|

DB 既定日時を INSERT 対象から外し、RETURNING も許可列だけ。PK 競合は更新せず再読込。スキーマ権限と RLS は独立。**マスター2表**は非公開、API は全行読取のみ（再送・過去参照に無効行も必要）。個人情報がないため初期は RLS なし。公開対象にする場合は事前に RLS と許可ポリシーを再設計する。

## 本人データを二重に制限する

1. 既存 Required が成功したときだけ `auth.CurrentUserID(c)` で本人を取得する。空・不正・ゼロ UUID は処理停止。Service から Repository まで所有者を必須にし、進捗・履歴・集計・再送照合の全処理で `user_id = 検証済み sub`（users は id）。INSERT も同じ値。URL、JSON、クエリ、独自ヘッダー、user_metadata、カーソルの値では所有者を決めない。本人条件で見つからない詳細は一律404。
2. **users、lesson_progress、practice_sessions** は RLS 有効。直接接続には JWT も auth.uid() も自動伝播しない。各読書きの明示 tx 冒頭に `SELECT set_config('leadbass.user_id', $1, true)` を実行し、検証済み UUID をバインド。読み取り専用でも同じ。全 SQL をその tx に限定し、常時の SET や接続ごとの初期値は使わない。[PostgreSQL の局所設定](https://www.postgresql.org/docs/17/functions-admin.html) を参照。
3. leadbass_api 限定で SELECT の USING と INSERT の WITH CHECK に同一の本人条件を適用。比較値は `(SELECT NULLIF(current_setting('leadbass.user_id', true), '')::uuid)`。未設定・空は NULL で一致せず、不正形式なら tx 失敗。UPDATE・DELETE ポリシーなし。終了時は commit / rollback を保証。プール再利用、未設定、別人で検証する。
4. [PostgreSQL の RLS](https://www.postgresql.org/docs/17/ddl-rowsecurity.html) では所有者や BYPASSRLS を持つ接続は通常この境界を越える。移行担当の保守処理用に FORCE は初期不採用。Go だけの方式より tx の往復が増えるが、検索条件漏れの影響を抑える。API ロール自身は局所値を設定できるため、資格情報漏えいや任意 SQL 実行を防ぐ仕組みにはならない。GORM で値をバインドし、順序・集計単位・識別子は固定リストから選ぶ。

### RLS の操作別条件

下表の owner は `(SELECT NULLIF(current_setting('leadbass.user_id', true), '')::uuid)` の略記で、列や関数は追加しない。ポリシーの対象は leadbass_api のみ。マスター2表は前述の列権限で管理する。

|表|SELECT USING|INSERT WITH CHECK|UPDATE|DELETE|
|---|---|---|---|---|
|users|id = owner|id = owner|許可なし|許可なし|
|lesson_progress|user_id = owner|user_id = owner|許可なし|許可なし|
|practice_sessions|user_id = owner|user_id = owner|許可なし|許可なし|

初期は再送を含め UPDATE 不要。将来必要なら列を限定し、USING で旧行、WITH CHECK で新行の双方を本人に制限して所有者変更を禁止する。FORCE ROW LEVEL SECURITY は所有者による保守まで制限し、移行や退会処理のため別設計が必要になる。特権ロールの BYPASSRLS も解消しない。初期は非所有の API ロールを厳守し、SECURITY DEFINER による迂回を設けない。

### Phase 2 の列権限と所有者

`UserRepository` はトランザクションを必須とし、`Exists` は GORM の `Select("id").Where("id = ?", id)` を使う。`EnsureExists` は固定 SQL に値だけをバインドし、[PostgreSQL 17](https://www.postgresql.org/docs/17/sql-insert.html) と [18](https://www.postgresql.org/docs/18/sql-insert.html) で同じ `ON CONFLICT (id) DO NOTHING` を使う。挿入行数で初回を識別し、created_at を読み書きしない。初回の `HasRecords` は進捗と練習の EXISTS の両方に `user_id = 本人` を指定する。ユーザーの単独作成を確定する Service は設けない。

[Supabase Changelog](https://supabase.com/changelog.md) と [JWT 検証の仕様](https://supabase.com/docs/guides/auth/jwts) を確認した。Data API 側の JWT 検証処理の変更は、Go で JWKS を検証して PostgreSQL に直接接続するこの経路には影響しないと判断した。実プロジェクトへの接続・設定変更は行っていない。

### GORM との境界

[Raw のバインド](https://gorm.io/docs/sql_builder.html) と [Transaction](https://gorm.io/docs/transactions.html) に従い、GORM には `SELECT set_config('leadbass.user_id', ?, true)` と検証済み UUID **文字列**を別々に渡す。PostgreSQL 側のプレースホルダーが `$1`。tx.Raw の1件の戻り値を読み、設定結果・エラー・UUID 一致を確認する。文字列連結は禁止。2026-12-15 に Docker PostgreSQL 17.12 と18.7 の leadbass_api で [本人設定・分離を確認](test-plan.md)。Supabase では未検証。

- 接続・ロール・DB 単位の値は設定しない。true の範囲は tx 終了までで、終了時は以前の設定に戻る。接続に持続値がないことを前提条件とし、再利用試験では未設定または空文字を許容し、旧 UUID が残れば不合格とする。
- 戻り値欠落・設定失敗・不一致なら業務 SQL を発行せず rollback。不正形式はキャストエラーとなっても他人の行を返さない。設定漏れでも SELECT は一致なし、INSERT は拒否。設定値を自由に選べる API プロセス自体の侵害には別の対策が必要。

## Phase 3 の進捗操作

GET は `READ ONLY` で本人の `lesson_id, completed_at` のみを返す。PUT では同じ owner と lesson_id で既存完了を先に確認し、新規に限り `lessons.is_active` を照合する。`INSERT … SELECT` で有効性を再確認し、`ON CONFLICT (user_id, lesson_id) DO NOTHING RETURNING lesson_id, completed_at` で新規行を識別する。UPDATE 権限や行ロックは追加しない。

[READ COMMITTED の可視性](https://www.postgresql.org/docs/17/transaction-iso.html) を前提に、挿入0行なら別の SELECT で同一キーを検査する。無効化が挿入文の開始前に確定していれば、新規保存を拒否して users も取り消す。挿入文のスナップショットで有効なら、その後に無効化が確定しても保存が成立し得る。管理操作との厳密な直列化が必要な段階で再設計する。

ブラウザには認証セッション以外の進捗を永続化しない。ユーザー ID と認証世代の signal によってストアを分離し、送信済みの PUT のキャンセルが DB 上の取消を保証するとは扱わない。テスト用 JWT と JWKS はテストバイナリで生成し、通常の API に認証の例外を設けない。

## Phase 4 の練習操作（2026-12-16）

`PracticeSessionRepository` は JWT の本人 UUID を明示し、詳細・再送照合は必ず本人と記録 ID の組で検索する。INSERT は user_id と入力7列のみ。メニュー台帳の有効行を条件にし、競合時の UPDATE は行わない。返却する8列には created_at を含め、user_id は含めない。既存の列権限と RLS は変更していない。単体試験では SQL とバインド、DB 試験では別人名義の拒否と接続再利用を独立して確認した。

一覧カーソルの内容は位置情報で、本人を決める値ではない。別人が作成した位置でもその行を検索して存在を照合しない。詳細の404は不在と別人を区別しない。承認済みの [無効化との競合条件](database-security.md#phase-3-の進捗操作) はメニューにも適用する。

ブラウザでは [Web Crypto の randomUUID](https://developer.mozilla.org/en-US/docs/Web/API/Crypto/randomUUID) を使用する。ローカルのループバックまたは本番 HTTPS などの安全なコンテキストで利用し、生成できなければ一時結果のみを表示する。JWT、更新トークン、練習内容を独自ストレージに複製しない。

## 将来の退会処理（初期対象外）

[Auth ユーザーの削除](https://supabase.com/docs/guides/auth/managing-user-data) 後も発行済み JWT は期限まで有効になり得る。Auth 管理操作と業務 DB は別々に成功・失敗する。物理 FK がないため自動連動しない。現行のローカル JWT 検証だけでは削除中の保存・再作成を防げない。

|選択肢|効果と制限|
|---|---|
|Auth の有効性を保存前に照会|5表を維持できる。失敗時は保存を拒否する。照会直後の削除競合には別の排他が必要|
|新規発行停止・セッション失効と最長 JWT 寿命の経過待ち|旧 JWT を無効にしてから業務行を消せる。待機中の書込は別途止める必要がある|
|永続的な削除状態・拒否リスト|複数プロセスで対象だけを止めやすい。追加列や専用表と保持規則が必要になる将来の変更候補|

**5表での運用候補**。管理者による限定的な退会作業では、全 API インスタンスの記録受付を一時停止し、実行中の tx を完了または中止してから以下を行う。再起動・再デプロイや直接呼出しで停止が解除されない仕組みが前提。停止中は他ユーザーも記録できないため、常時利用できる退会機能には向かない。

1. 管理者が本人・対象環境・対象 UUID を確認し、再ログインと更新による旧 UUID への新規発行を止め、全セッションを失効、Auth アカウントの削除を確認する。最後に発行可能だった時点から既発行 JWT の最大寿命と時計差を待つ。
2. 管理操作の独立した tx で対象 UUID の leadbass.users だけを削除する。物理 FK の ON DELETE CASCADE で lesson_progress と practice_sessions の本人分だけが消える。lessons、practice_menus、他ユーザーは不変。親子の残件ゼロと旧 JWT の拒否を確認してから再開する。
3. 片側だけ成功・応答不明なら停止を維持し、同じ対象を再照合する。Auth が残ればまず失効・削除から再開。Auth 不在を確認済みなら業務側を再試行。正しい対象で削除済みの0件は成功扱いにする。通信失敗や権限不足を不在と解釈しない。通常の API ロールには削除も Auth 管理も許可しない。
4. 外部削除・復元後の孤立データは管理者が対象 UUID と削除記録を照合し、確認後に同じ手順で処理する。自動で一括削除しない。

停止の許容性、最長 JWT 寿命、再開条件、部分失敗の追跡・バックアップ保持は**退会機能の実装前に解決する課題**。現時点では管理 API、停止機構、拒否リストは導入しない。

## 接続とログ

- [接続方式](https://supabase.com/docs/guides/database/connecting-to-postgres) は Session Pooler、verify-full と CA、実行・移行で別の秘密。ブラウザーには公開設定だけ。CORS は登録したフロントの origin のみ。既存 SkipQueryString に加え動的 ID をルートテンプレートで記録し、Recovery を含めヘッダー、JWT、コード、メール、UUID、本文、SQL、DSN、生エラーを出さない。障害調査は操作名、状態、所要時間と非個人の相関 ID で行う。


## Phase 5 の統計操作（2026-12-16）

- 統計2操作は既存 Required の認証と no-store を継承し、本人を指定する query や本文を拒否する。個人行の所有者を JWT の sub から得た UUID で限定し、進捗は LEFT JOIN の ON、練習は WHERE に本人条件を置く。
- `WithUserTransaction` 内で READ ONLY と REPEATABLE READ を指定する。地域の照合・本人の集計は局所設定と同じ tx に限定する。users の照会や作成は不要で、初回保存前にも有効教材数だけは実数を返す。DB の権限エラーで実行ロールを切り替えない。
- ローカル17・18の `leadbass_api` で本人条件と RLS、未設定・不正設定、単一接続の再利用、並行取得、確定失敗を試験した。テスト用所有者接続で前後の行と登録日時、列定義、権限、ロール属性、ポリシー、制約、索引を比較した。本番の設定変更なし。
