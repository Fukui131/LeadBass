# 処理シーケンス

図のパスは `/api/v1` からの相対表記。Google ログイン、GET /users/me、JWT 検証、直後の結果、認証変更の通知は既存。進捗・練習の保存と履歴は実装済み。統計2操作もホームと接続済み。8図で11処理を示す。新規7操作は [所有者の局所設定と行制限](database-security.md) を適用する。図の BEGIN 以降は同じ GORM tx を使用する。全図で DB 例外時は rollback、処理失敗500または一時障害503、401 の再試行は図7に従う。

Phase 2 で `auth.CurrentUserID` と `UserService.WithRecordSave` を実装した。図中の DB 操作は Service がトランザクション境界を管理し、Repository は渡された tx を使用する。図2・練習保存図では、必要な事前照合を本人設定後の `validate` で行い、`save` 内でも新規挿入時の有効性を確認する。users を新しく挿入した場合のみ、確定直前に本人の子行を確認し、空なら全体を取り消す。進捗 PUT と練習 POST がこの共通処理を利用する。

## 1. Google ログイン後の認証確認

```mermaid
sequenceDiagram
    actor U as User
    participant F as Next.js
    participant A as Supabase Auth
    participant M as Gin Middleware
    participant H as Handler
    U->>F: ホームから Google ログイン
    F->>A: OAuth と PKCE
    A-->>F: コールバック
    F->>A: 認可コード交換
    alt 交換失敗
        A-->>F: エラー
        F-->>U: ホームへの導線
    else 交換成功
        A-->>F: セッション
        F->>M: GET /users/me
        alt JWT 不正または利用不可
            M-->>F: 401 または 403
        else 認証成功
            M->>H: 検証済み User
            H-->>F: 200 id と email
            Note over F,H: ここまで既存。ログインだけでは行を作らない
        end
    end
```

## 2. 初回レッスン完了と完了済みの再送

```mermaid
sequenceDiagram
    actor U as User
    participant F as Next.js
    participant M as Gin Middleware
    participant S as Handler / Service
    participant R as Repository
    participant D as PostgreSQL
    U->>F: 最終ステップで完了
    F->>M: 同じ認証世代なら PUT /lesson-progress/{lessonId}
    alt JWT 不正またはロール不許可
        M-->>F: 401 または 403
    else JWT 検証成功
        M->>S: 検証済み sub
        S->>S: 本人 UUID と入力を確認
        break 入力違反
            S-->>F: 400
        end
        S->>R: 本人 UUID と lesson_id
        R->>D: BEGIN と set_config で本人を局所設定
        break 設定異常または後続の DB 障害
            R->>D: ROLLBACK
            R-->>S: エラー
            S-->>F: 500 または 503
        end
        R->>D: 本人と lesson_id で照合、未完了なら有効教材か事前確認
        break 未完了で対象なし
            R->>D: ROLLBACK
            S-->>F: 404
        end
        R->>D: users に本人を挿入し PK 競合は無視
        Note over S,R: 事前照合で見つけた完了日時を維持
        opt 未完了
            R->>D: 有効教材のみ挿入し競合なら次の文で本人行を再取得
        end
        R-->>S: 本人の完了行または対象なし
        alt 未登録かつ対象教材が無効または不在
            S->>R: 対象なしなら取消
            R->>D: 初回 users も ROLLBACK
            R-->>S: 取消完了
            S-->>F: 404
        else 初回または再送
            opt users を新規作成した場合
                R->>D: 本人の子行が存在することを確認
            end
            S->>R: 確定
            R->>D: COMMIT
            R-->>S: 変更のない初回完了日時
            S-->>F: 新規201 または 再送200
        end
    end
```

## 3. 完了・途中終了・保存リクエストの再送

```mermaid
sequenceDiagram
    actor U as User
    participant F as Next.js
    participant M as Gin Middleware
    participant S as Handler / Service
    participant R as Repository
    participant D as PostgreSQL
    U->>F: スタートで所有者と UUID を固定
    break カウント中のキャンセルまたは所有者変更
        F->>F: 記録なしで終了
    end
    F->>F: 4拍後に実練習開始時刻を確定
    alt 完奏による終了
        F->>F: completed
    else 1周目を含む明示的な途中保存
        U->>F: 保存して終了
        F->>F: interrupted
    else 保存しない中断または離脱
        break 保存不要
            F->>F: 未送信のまま終了
        end
    end
    break 正味1秒未満または正味6時間・経過24時間のいずれか超過
        F-->>U: 保存対象外
    end
    opt 保存を伴う終了で正味1秒以上かつ上限内
        F->>F: 終了時刻と本文を一度だけ固定し一時結果を表示
        loop 初回と必要時の同一内容再送
            break 所有者変更または旧セッション終了
                F->>F: 破棄し再送しない
            end
            F->>M: POST /practice-sessions
            alt JWT 不正または権限なし
                M-->>F: 401 は図7へ、403 は中止
            else JWT 検証成功
                M->>S: 検証済み sub
                S->>S: 本人 UUID と時刻・秒・BPM 等を検査
                break 入力違反
                    S-->>F: 400
                end
                S->>R: 本人 UUID と固定した本文
                R->>D: BEGIN と set_config で本人を局所設定
                break 設定異常または後続の DB 障害
                    R->>D: ROLLBACK
                    R-->>S: エラー
                    S-->>F: 500 または 503
                end
                R->>D: 本人と UUID で照合し、新規時だけ未来時刻と有効メニューを確認
                opt 未登録
                    R->>D: users を冪等に初期化し、有効メニューだけ挿入、競合時は別文で再取得
                end
                R-->>S: 新規行または比較対象
                alt 未来超過または対象なしまたは6値不一致
                    S->>R: 取消
                    R->>D: ROLLBACK
                    S-->>F: 400 または 404 または 409
                else 新規または6値一致
                    S->>R: 確定
                    R->>D: COMMIT
                    R-->>S: 確定成功
                    S-->>F: 初回201 または 元の登録日時で200
                end
            end
            opt 応答喪失
                F-->>U: 保存未確認、同じ本人に再送導線
            end
        end
    end
```

## 4. ゲストの終了（既存の非保存を継続）

```mermaid
sequenceDiagram
    actor U as User
    participant F as Next.js
    participant P as PracticeResultProvider
    U->>F: 未ログインまたは確認中に開始
    F->>F: 所有者 null を固定
    U->>F: 練習終了
    alt ゲストのまま完了または明示的に途中終了
        F->>P: showResult でメモリに保持
        P-->>U: その回の結果
        U->>F: 結果画面を離れる
        F->>P: 結果を破棄
    else 途中ログイン、保存しない中断または離脱
        F->>F: 記録を引き継がない
    end
    Note over F,P: 記録 API なし。ブラウザー永続領域への書込なし
```

## 5. 練習履歴の取得

```mermaid
sequenceDiagram
    actor U as User
    participant F as Next.js
    participant M as Gin Middleware
    participant H as Handler
    participant S as Service
    participant R as Repository
    participant D as PostgreSQL
    U->>F: 履歴を開く
    F->>M: GET /practice-sessions
    alt 認証不可
        M-->>F: 401 または 403
    else 認証成功
        M->>H: JWT 検証済み sub とクエリ
        alt カーソルまたは件数が不正
            H-->>F: 400
        else 有効
            H->>S: Go で本人 UUID を確定し取得範囲を渡す
            S->>D: WithUserTransaction READ ONLY REPEATABLE READ と本人の局所設定
            S->>R: 本人 UUID と同じ tx、基準時刻、地域、取得条件
            R->>D: 地域を確認し本人分を集計
            break 設定失敗または読取失敗
                S->>D: ROLLBACK
                S-->>H: 入力違反または障害
                H-->>F: 400、500 または 503
            end
            D-->>R: 日別の集約行と必要に応じて有効教材の件数
            R-->>S: 同じスナップショットの結果
            S->>S: 連続日と完了率または区間補完と内訳を計算
            S->>D: COMMIT
            alt 確定失敗
                S-->>H: 障害
                H-->>F: 500 または 503
            else 成功
                S-->>H: 統計結果
                H-->>F: 200 Summary または PracticeTime
                F-->>U: 同じ認証世代かつ最新の条件だけ表示
            end
        end
    end
```

## 7. セッション期限と再試行

既存 GET の方式を PUT と POST にも展開する設計。2回目の401では自動再試行を終える。

```mermaid
sequenceDiagram
    actor U as User
    participant F as Next.js
    participant A as Supabase Auth
    participant M as Gin Middleware
    participant H as Handler
    F->>M: Bearer で本人 API
    M-->>F: 401
    F->>A: 同じ所有者なら refreshSession を1回
    alt 更新失敗または所有者変更
        F->>F: 中止して旧データを非表示
        F-->>U: 必要なら再ログイン案内
    else 同じ本人で更新成功
        A-->>F: 更新したセッション
        F->>M: 同一メソッド・パス・UUID・本文を再送
        alt 不正または権限なし
            M-->>F: 401 または 403
            F-->>U: 自動再送を止めエラー表示
        else 検証成功
            M->>H: 検証済み本人
            H-->>F: 処理結果
            F->>F: signal の再確認後に反映
        end
    end
```

## 8. ログアウトとアカウント切替

```mermaid
sequenceDiagram
    actor U as User
    participant F as Next.js
    participant A as Supabase Auth
    participant G as Go API
    U->>F: ログアウト
    F->>A: signOut local
    alt 失敗
        A-->>F: エラー
        F-->>U: 未完了を通知
    else 成功
        A-->>F: SIGNED_OUT
        F->>F: 旧 signal を abort し結果・進捗・統計・再送内容を破棄
        F-->>U: ゲストのホーム
    end
    opt 別アカウントを検出
        A-->>F: onAuthStateChange で新 UUID
        F->>F: 旧所有者を無効化し新 signal を発行
        F->>G: 新しい本人の GET /users/me
        G-->>F: 新しい本人情報
    end
    opt 旧リクエストの応答が遅れて到着
        Note over F,G: 保存中の要求は旧 JWT の本人だけに確定し得る。確定済み行は残す
        G-->>F: 以前の応答
        F->>F: 破棄。新アカウントで再送しない
    end
```
