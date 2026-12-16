# ER 図

[Mermaid の標準記法](https://mermaid.js.org/syntax/entityRelationshipDiagram.html) に従い、実線は識別関係、点線は非識別関係を表す。線種だけで FK の有無は判断できない。図中の users などは leadbass 配下、auth_users は外部の auth.users を指す。

## 論理 ER 図

```mermaid
erDiagram
    auth_users ||--o| users : shares_uuid
    users ||--o{ lesson_progress : owns
    lessons ||--o{ lesson_progress : identifies
    users ||--o{ practice_sessions : owns
    practice_menus ||..o{ practice_sessions : classifies
```

認証ユーザー1人に対し業務ユーザーは初回保存前0件、その後1件。users.id を認証側と同じ UUID で識別するため実線で示す。この対応に **物理 FK はない**。認証側の削除は [管理手順](database-security.md) が必要になる。

## 物理 ER 図

[テーブル定義](table-definitions.md) の全列を示す。各子は必ず1件の利用者と1件の教材を参照し、親からは0件以上。全列必須。PK 複数列は記載順の組で一意。

```mermaid
erDiagram
    users ||--o{ lesson_progress : owns
    lessons ||--o{ lesson_progress : identifies
    users ||--o{ practice_sessions : owns
    practice_menus ||..o{ practice_sessions : classifies
    users {
        uuid id PK
        timestamptz created_at
    }
    lessons {
        integer id PK
        boolean is_active
    }
    lesson_progress {
        uuid user_id PK, FK
        integer lesson_id PK, FK
        timestamptz completed_at
    }
    practice_menus {
        text id PK
        boolean is_active
    }
    practice_sessions {
        uuid user_id PK, FK
        uuid id PK
        text practice_menu_id FK
        integer bpm
        integer duration_seconds
        text status
        timestamptz started_at
        timestamptz ended_at
        timestamptz created_at
    }
```

4本すべて物理 FK。lesson_progress の両参照列と practice_sessions.user_id は子の複合 PK に含むため実線。practice_sessions.practice_menu_id は PK に含まないため点線。利用者削除は子2表だけに CASCADE、参照中の教材削除と全親キーの変更は RESTRICT。
