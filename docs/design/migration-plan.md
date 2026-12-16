# マイグレーション計画

Phase 1 のローカル実装は2026-12-15に完了。[再現手順](../../README.md) はルートに記載した。本番は未適用。[既存規約](../../backend/migrations/README.md) の命名と [goose](https://github.com/pressly/goose) の Up / Down を使用し、原則ファイルごとにトランザクションを使う。GORM AutoMigrate と Supabase CLI による同一変更の管理は行わない。

## 適用前

1. 対象 DB、PG バージョン、同名オブジェクト、既存の goose 履歴、実効権限、拡張、接続枠、バックアップと復旧方法を確認。既存履歴が別スキーマにあれば二重初期化を避けて停止し、切替計画を先に作る。ローカルボリュームを破棄しない。Supabase 管理表には触れない。
2. 管理者が [ロールと非公開スキーマ](database-security.md) を先に準備する。既存 ACL・ロール継承を調べ、leadbass_migrator → leadbass_api → 非公開 leadbass スキーマの順で準備。スキーマ所有者は leadbass_migrator とし、API に移行・管理ロールの継承・SET ROLE を許可しない。環境依存のロール・秘密・公開設定は管理作業に限定し、業務表の定義は両環境で共通。API に管理用設定を渡さない。
3. ローカルは .env の管理者を db と db-init に限定し、.env.roles から backend と migrate へそれぞれの DB_PASSWORD を渡す。migrate は .env の暗黙読込を行わず DB_* と LOCAL_CLUSTER を照合して外部 URL を拒否。ローカルの既存初期ユーザーを単に env で改名しない。Supabase は両接続を別の Session Pooler 資格情報とし TLS 検証を維持。
4. 最初の Up で goose が履歴表を作るため、スキーマを先に準備する。移行ロールの対象 DB での search_path は事前作成した leadbass だけに固定し、同じロールの全接続で current_schema と履歴表解決先を検査。goose v3.30.2 の WithTableName と showStatus の NewStore、to_regclass に同じ `leadbass.goose_db_version` を明示した。public に作られる場合は中止。履歴表と関連シーケンスは leadbass_migrator 所有。移行担当のみに版管理の読取・書込・作成を許し、API と公開ロールにはスキーマ内の一括権限や履歴表の権限を与えない。セッションロックのため transaction pooling に切り替えない。

初期設定の担当範囲はここまで。作成者 leadbass_migrator の全体・スキーマ別の既定 ACL を確認し、無関係な主体への暗黙の付与を防いでから Up に進む。管理用接続を goose で使わない。

## Up の依存順

[SQL の配置先](../../backend/migrations/README.md) に記載した4版が下表に対応する。管理者の初期設定とパスワードは goose に含めない。

|順|変更単位|確認|
|---|---|---|
|1|users、lessons、practice_menus を PK・必須・既定値・CHECK 込みで作成。users の RLS を有効化|Auth FK なし。アプリへの権限はまだ与えない|
|2|lesson_progress、practice_sessions に複合 PK、4つの FK、CHECK、RLS、履歴の追加索引2本|列定義、削除動作、索引の向きと重複の有無|
|3|固定の教材 ID と公開状態を投入|[現行集合](current-system-analysis.md) と両方向に差分なし|
|4|本人3表の SELECT / INSERT ポリシー、スキーマ USAGE、必要列の権限を反映|API ロールで許可・拒否、Data API 非公開、移行表への拒否を確認|

スキーマ作成後は作成者の既定 ACL で無関係なロールに権限が付かない状態を先に保証する。番号ごとに将来の版を分け、再実行は goose の履歴に従う。移行担当の1ジョブで順に適用し、全確認後に API を切り替える。

### 固定データ

- 初期 lessons は `1,2,3,4,8,9,10,5,6,7`、practice_menus は `first, walk, strings, groove, scale-round-trip, scale-thirds` を全件有効にする。ID は [content.ts](../../frontend/lib/content.ts) を正とし、順序や BPM は登録しない。
- 固定 ID は goose に含める。独立 seed は試験データの反復に便利だが、配布時の実行忘れと版ずれがある。本番へサンプル履歴は投入しない。
- 将来の CI で TS の ID 重複・型・形式、移行済みローカル DB の有効 ID 集合との差集合を両方向に検査。変更は同じレビューで新しい版にし、適用済み SQL は編集しない。追加は DB → 静的公開、廃止は静的掲載停止 → 旧クライアントの猶予 → DB 無効化。切替中の母数差は短時間に抑え、旧画面の404は更新を案内。廃止 ID は再利用しない。

### 教材の変更検査と適用前の判定

- 教材を追加する変更では TS と台帳の新しい版を同時にレビューする。タイトル・本文の修正や表示順の変更だけで ID を振り直さない。廃止は無効化し、既存の完了・履歴は残す。旧 ID での新規記録は404、既存記録は閲覧・同一再送可能。
- CI では件数だけでなく ID 集合と重複を検査する。前版の TS と比較し、並べ替えのみの場合は同じ教材の ID が不変か照合。過去の投入・廃止履歴、移行済み台帳の無効 ID と新規 ID の交差も検出する。ID だけでは教材の意味の差し替えを判定できないため、本文変更を伴う場合は対応関係も人がレビューする。追加の業務表は不要。
- Up 後に5表の GORM モデルを実装し、型・スキーマ修飾・複合 PK・自動採番無効・既定日時と RETURNING の列権限を照合する。ローカルで [試験計画](test-plan.md) の制約、実ロール、RLS、索引を確認する。
- Supabase 適用前はバージョン差、Session Pooler、TLS、Data API 無効と非公開範囲、実効権限、移行履歴の解決先を再確認する。対象の復旧可能なバックアップを保護し、別環境への復元と件数・FK・権限の復旧を検証する。本番適用は別途承認が必要。

## Supabase の準備（将来、別途承認）

1. Dashboard でリージョン、PG バージョン、Data API 無効、公開スキーマ、Auth 構成、バックアップ・復元手段、Security Advisor と既存 ACL を確認する。[公式変更履歴](https://supabase.com/changelog) を2026-12-15に確認した範囲では今回のローカル共通 SQL に変更を要する項目はなかった。適用直前に再確認する。
2. 管理用ロールの CREATEROLE・所有者指定・既定権限の操作可否を検証する。先に移行・API 用の独自ロールと非公開スキーマを準備する。Supabase 管理ロール・auth・共有 DB 全体の設定をローカル初期化スクリプトで変更しない。anon / authenticated / PUBLIC などへの実効権限も調べる。
3. [Session Pooler](https://supabase.com/docs/guides/database/connecting-to-postgres) で、Connect の接続先と5432番、独自ロール名にプロジェクト識別子を付けたユーザー名、専用の各秘密を別々に検証する。両接続の current_user、TLS verify-full、CA・ホスト名、セッションロックと履歴配置を確認する。
4. 現在の cmd/migrate はローカル限定。将来は本番専用の対象照合と移行用秘密の受け渡しを別途用意する。承認後にバックアップを取り、goose で4版を適用し、台帳、制約、権限、RLS、接続再利用、API の疎通、Security Advisor を再検査する。権限不足を管理用接続への切替で回避しない。

## Down と本番判定

- 使い捨ての PG 17 / 18 で空から Up、再 Up、status、1段ずつ Down、再構築を確認。既存 DB 相当の共存表、途中失敗、同時起動、データありでも検査する。Supabase では事前に接続・公開範囲・ロール・復元手段を確認し、承認された隔離環境が利用可能な場合だけ実適用をリハーサルする。
- Down はアプリを互換版へ戻して書込を停止し、権限・ポリシー → 未参照の初期データ → 子表・索引 → 親表の逆順。参照中の seed や利用者データがあれば破壊的 Down は中止する。ユーザー削除の CASCADE を巻き戻しに使わない。API の許可を先に戻し、RLS は拒否側に倒したまま対象ポリシーを前版に復元する。個人表を公開状態にしない。初期構築の全撤去はデータのない検証 DB に限定し、ロール・スキーマ・版管理表は残す。
- 本番での障害は旧 API への切戻しと修正版 Up を優先。データ復元が必要ならバックアップの時点と差分損失を確認して別承認。状態不明時は履歴と実オブジェクトを照合し、手作業で版を飛ばさない。適用後は [試験計画](test-plan.md) の権限・疎通・所有者・重複検査を満たしてから公開する。
