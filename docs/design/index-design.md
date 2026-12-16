# インデックスと検索計画

全て B-tree。方向省略は ASC。PK は自動の一意索引を使用し、追加は練習履歴の2本に限定する。[PostgreSQL の複合索引](https://www.postgresql.org/docs/17/indexes-multicolumn.html) に沿い、等価条件の次に範囲・並び順を置く。

|対象・索引|列順|検索と選定理由|更新コスト・重複|
|---|---|---|---|
|users PK|id|初回作成の重複排除、親の参照・退会|初回1件。別 UUID 索引不要|
|lessons PK|id|完了対象確認と進捗結合|教材追加時のみ増加。小規模なので active 単独は不要|
|practice_menus PK|id|登録対象確認|同上。文字列長を制限|
|lesson_progress PK|user_id, lesson_id|本人一覧、1件照会、同時完了の競合、退会|完了ごと1本。user_id 単独、同じ組の UNIQUE は不要|
|practice_sessions PK|user_id, id|詳細、再送照合、退会|挿入ごと1本。UUID のランダム挿入がある。時系列順は満たさない|
|practice_sessions_user_time_idx|user_id, started_at DESC, id DESC|本人の直近・次ページ、期間検索と集計。id は同時刻の順を固定|追加1本。先頭2列だけの索引を兼ねる|
|practice_sessions_user_menu_time_idx|user_id, practice_menu_id, started_at DESC, id DESC|メニュー指定の一覧・期間集計。少数しか該当しない場合も絞り込む|文字列を含む追加1本。全メニュー時系列はメニュー列が挟まるため代用不可|

後者2本の対象は practice_sessions。履歴挿入では計3本に書く。主な削除はユーザー単位で先頭列を利用可能。FK の参照元に索引は自動作成されない。教材側は ID 不変・無効化運用で全ユーザー横断照会がなく、lesson_id / practice_menu_id 単独は保留。管理で物理削除・キー変更を行う場合は参照検査の全走査に注意する。

## Phase 4 の実装確認（2026-12-16）

`PracticeSessionRepository.List` は JWT 本人で絞り、指定時だけメニューの等価条件を追加する。開始時刻と UUID を組比較し、降順で limit + 1 件を読む。カーソルは最後に返した行の UTC ミリ秒を保持する。追加索引なし。17.12 と18.7 で同じ時刻を含む105件を通読し、途中で先頭に1件追加しても既存105件の順序と一意性が維持された。カーソルより古い位置へ遅れて追加された記録は後続ページに出る場合がある。最新の一覧は先頭から再取得する。

## 想定する読取

以下は条件と順序の説明。`$1` は必ず検証済み UUID。[RLS](database-security.md) の tx 内で実行する。

```sql
SELECT lesson_id, completed_at
FROM leadbass.lesson_progress
WHERE user_id = $1
ORDER BY lesson_id;

SELECT id, practice_menu_id, bpm, duration_seconds, status, started_at, ended_at, created_at
FROM leadbass.practice_sessions
WHERE user_id = $1 AND (started_at, id) < ($2, $3)
ORDER BY started_at DESC, id DESC
LIMIT $4;

SELECT practice_menu_id, sum(duration_seconds), count(*)
FROM leadbass.practice_sessions
WHERE user_id = $1 AND started_at >= $2 AND started_at < $3 AND started_at <= $4
GROUP BY practice_menu_id;
```

- 3番目の集計例の $4 は集計基準の現在時刻。全期間集計でも未来の開始行を除く。
- [カーソル](api-design.md) の started_at は UTC ミリ秒、id は UUID に戻して型付きで比較する。時刻だけでは同時刻の行を取りこぼす。初頁は組比較を外し、メニュー指定時は固定の等価条件を追加。件数は limit + 1。進捗の単件は lesson_id、履歴詳細は id を本人条件に追加。
- 日・週・月は現地境界（月曜始まり、夏時間も暦で計算）から UTC の上下限を別々に求め、WHERE の started_at を関数で包まない。Phase 5 は絞った行を指定地域の日付とメニューでまとめ、単位を検証した上で Go が区間別・メニュー別に再集計する。
- 全期間は本人範囲から日ごとの秒と件数を一括集計し、Go で合計と連続日を算出するか、DB 内で日付と行番号の差で連続群を求める。初期は前者。完了率は有効 lessons に本人条件を ON に含めた LEFT JOIN。履歴行と直接結合して二重計上しない。
- 実装後にローカルの偏りのある疑似データで EXPLAIN (ANALYZE, BUFFERS)。先頭・深いページ、同時刻、希少メニュー、期間と全期間で読取行数・ソート・実行時間を比較する。小表の順次走査は許容。利用率と容量を見て追加索引の維持を判断する。2026-12-15 に TestHistoryPlans で疑似4,000行を使用し、両バージョンで通常履歴と UTC 期間検索に user_time、メニュー指定に user_menu_time の利用を観測した。同一開始時刻を含む次頁条件も確認。大規模データの性能目標や特定のプランを保証する結果ではない。


## Phase 5 の統計 SQL と実測（2026-12-16）

GORM 生成 SQL の主要部分を示す。全期間は下の期間条件とメニューの投影・グループ化を省略する。期間指定では $4 以上 $5 未満、メニュー指定時だけ `AND practice_menu_id = $6` を追加する。各値はバインドする。

```sql
SELECT timezone($1, started_at)::date AS day,
       coalesce(sum(duration_seconds), 0) AS seconds,
       count(*) AS sessions, practice_menu_id AS menu
FROM leadbass.practice_sessions
WHERE user_id = $2 AND started_at <= $3
  AND started_at >= $4 AND started_at < $5
GROUP BY day, practice_menu_id;

SELECT count(lessons.id) AS active, count(p.lesson_id) AS completed
FROM leadbass.lessons
LEFT JOIN leadbass.lesson_progress AS p
  ON p.lesson_id = lessons.id AND p.user_id = $1
WHERE lessons.is_active;
```

`TestStatisticsPlans` は疑似20,000行を ANALYZE 後、`leadbass_api` の同じ読取 tx で実際の集計 SELECT とバインド値を `EXPLAIN (ANALYZE, BUFFERS)` に渡す。個別ターゲットの最初の試行で観測した値を示す。

|対象|入力行数|両版での計画|17.12|18.7|
|---|---:|---|---:|---:|
|本人全期間|2,000|Bitmap Index Scan（practice_sessions_user_time_idx）と Bitmap Heap Scan|0.405 ms|0.394 ms|
|UTC 7日間|168|Index Scan（practice_sessions_user_time_idx）|0.051 ms|0.049 ms|
|同期間の walk|17|Index Scan（practice_sessions_user_menu_time_idx）|0.020 ms|0.020 ms|

対象の練習表の全件走査は観測されなかった。索引利用の強制はしていない。データはキャッシュ上にあり、HTTP や通信を含まない単発の実測値。本人の全期間集計は履歴の増加に伴って読取量が増える。分布や負荷、環境で計画は変わる。
