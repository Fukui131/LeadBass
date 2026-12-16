# テーブル定義

対象は `leadbass` の5表。すべて NOT NULL。PK の数字は複合キーの順序、組はその組合せだけが一意。独立の UNIQUE なし。既定値の「なし」は入力必須。全 FK は ON UPDATE RESTRICT、ID は不変。時刻は TIMESTAMPTZ、セッションと出力は UTC、now() はトランザクション開始時刻。外部の auth.users は Supabase 管理のため定義対象外で、id UUID（PK）だけ論理参照する。

## users（利用者）

進捗・履歴の所有者。初回の記録と同時作成。更新なし。退会確認後に管理者が削除し、両子表へ CASCADE。

|カラム名|PostgreSQL型|NULL許可|デフォルト値|PK|FK|UNIQUE|CHECK|説明|
|---|---|---|---|---|---|---|---|---|
|id|uuid|不可|なし|1|なし|単独|ゼロ UUID 不可|検証済み sub、個人識別子|
|created_at|timestamptz|不可|now()|—|—|—|有限|初回記録の登録時刻|

## lessons（レッスン台帳）

完了の参照先と完了率の母数。初期投入・教材追加時に作り、公開状態だけリリース時に更新。廃止は無効化し、通常削除しない。

|カラム名|PostgreSQL型|NULL許可|デフォルト値|PK|FK|UNIQUE|CHECK|説明|
|---|---|---|---|---|---|---|---|---|
|id|integer|不可|なし|1|—|単独|id > 0|Lesson.id、最大2147483647|
|is_active|boolean|不可|true|—|—|—|—|新規完了と集計の対象|

## lesson_progress（レッスン完了）

本人の最終ステップ完了時に1回作成。再実行時は変更なし。進捗表示と完了率に利用。親ユーザー削除時のみ連動削除。

|カラム名|PostgreSQL型|NULL許可|デフォルト値|PK|FK|UNIQUE|CHECK|説明|
|---|---|---|---|---|---|---|---|---|
|user_id|uuid|不可|なし|1|users.id / DELETE CASCADE|組|—|所有者|
|lesson_id|integer|不可|なし|2|lessons.id / DELETE RESTRICT|組|—|対象|
|completed_at|timestamptz|不可|now()|—|—|—|有限|最初に保存した完了日時|

## practice_menus（練習メニュー台帳）

練習登録と履歴分類の参照先。初期投入・メニュー追加時に作成。公開状態だけ更新。参照を保持するため無効化を優先する。

|カラム名|PostgreSQL型|NULL許可|デフォルト値|PK|FK|UNIQUE|CHECK|説明|
|---|---|---|---|---|---|---|---|---|
|id|text|不可|なし|1|—|単独|M|Phrase.id|
|is_active|boolean|不可|true|—|—|—|—|新規記録可否|

M は1〜64文字、`^[a-z0-9]+(-[a-z0-9]+)*$`。英小文字・数字、単語間のハイフンを許可する。

## practice_sessions（練習履歴）

本人の完了または明示的な途中保存で1件。履歴・集計に使用。追記専用で再送も更新しない。親ユーザー削除時に連動削除。

|カラム名|PostgreSQL型|NULL許可|デフォルト値|PK|FK|UNIQUE|CHECK|説明|
|---|---|---|---|---|---|---|---|---|
|user_id|uuid|不可|なし|1|users.id / DELETE CASCADE|組|—|所有者|
|id|uuid|不可|なし|2|—|組|ゼロ UUID 不可|開始時にブラウザーの crypto.randomUUID() で発行。API で v4 検査|
|practice_menu_id|text|不可|なし|—|practice_menus.id / DELETE RESTRICT|—|FK で M を継承|メニュー|
|bpm|integer|不可|なし|—|—|—|30〜220|開始時のテンポ|
|duration_seconds|integer|不可|なし|—|—|—|1〜21600、T|正味秒|
|status|text|不可|なし|—|—|—|completed または interrupted|終了種別|
|started_at|timestamptz|不可|なし|—|—|—|有限、T|4拍完了後の実練習開始|
|ended_at|timestamptz|不可|なし|—|—|—|有限、T|終了確定|
|created_at|timestamptz|不可|now()|—|—|—|有限|サーバー登録時刻|

T は表 CHECK。次の3条件をすべて必須とする。時刻差を整数へ丸めない。

- `ended_at > started_at`
- `ended_at - started_at <= interval '24 hours'`（86,400秒ちょうどまで）
- `duration_seconds <= extract(epoch from (ended_at - started_at))`

正味秒の範囲 CHECK と組み合わせる。開始は4拍後なのでカウントイン加算も丸め誤差の許容も不要。ミリ秒精度、実在日時、未来日時と現在時刻の比較は Go 側、整数化前の実測値検査は端末側で行う。終了種別は同一表で完結し、将来の変更範囲が狭い TEXT + CHECK を ENUM より優先。

## モデルと保持

- Go は uuid.UUID（既存 google/uuid）、int32、bool、string、time.Time。集計件数・合計秒は int64、率は小数。GORM にスキーマ・表名、列名、複合 PK 全列、整数 ID の自動採番無効を明示。既定日時は DB に委ね RETURNING で読む。gorm.Model、暗黙の論理削除、関連の自動保存、AutoMigrate は使わない。
- users と子2表は UUID に紐づく個人データとして扱う。利用中は履歴を保持し、削除時の扱いは [権限設計](database-security.md) に従う。バックアップ保持期間と退会対応期限は公開前に決める。両台帳は個人情報を含まない。
