# Phase 1 DB 論理設計メモ（btw-memo）

> **位置づけ**: [BTW_MEMO_DESIGN.md](../BTW_MEMO_DESIGN.md)（§6）をベースに、要件から再検討して整理した **論理設計の作業メモ** です。物理設計（型・インデックス・SQL DDL）および仕様書本体への反映に進む前の土台としてまとめています。

---

## 1. 設計方針と初期案からの見直しポイント

要件に立ち返って検討した結果、初期設計（[BTW_MEMO_DESIGN.md](../BTW_MEMO_DESIGN.md#61-本番-db-スキーマpostgresql-17--goose--sqlc)）から以下の方針へ整理しました。

| 観点 | 初期案（設計書ドラフト） | **見直し後の論理設計** | 理由 |
| :--- | :--- | :--- | :--- |
| **`btw` の分岐単位** | 親テキストの文字オフセット（`anchor_start` / `anchor_end`） | **段落ブロック単位**（`parent_block_id`） | 文字単位の差分追従・`<textarea>` との backdrop 同期・Undo 巻き戻しはオーバーエンジニアリングになりやすいため |
| **ページとメモの関係** | `pages`（箱）と `memos`（`root` / `btw`）の 2 層 | **`pages` に統合**（`root` も `btw` 先もすべて 1 枚の `page`） | `btw` 先を新しい `page` として切り出すことで構造が統一され、`root_memo_id` の循環参照も消えるため |
| **分岐関係（`btw`）の持ち方** | `memos` に `parent_id` やアンカー列を同居 | **中間エンティティ `btw_links`（仮）に分離** | `pages` を純粋な「ブロックの集合体」に保ち、分岐関係（エッジ）の責務を明確に分離できるため |
| **独立ページ化（Promote）** | 既存 `btw` ツリーを元ページから切り離して移動 | **必要に応じてブロックを clone して新しい独立 `page` を作成** | 元の思考の文脈を壊さず、一部ブロックだけの切り出しにも対応できるため（由来管理カラムも不要になる） |
| **ブロック本文の格納方式** | プレーンテキスト 1 本 | **`type` なしの Markdown 互換平文** | 取り出し後にフロントでレンダリングする前提にすることで、エディタ差し替え耐性・`#タグ` 抽出・MD エクスポートを両立するため |
| **`#タグ` の扱い** | メモ本文から抽出・同期 | ページ本文から抽出・同期（**`btw` 作成時に親タグは複製しない**） | 本文を唯一の正（Single Source of Truth）に保ち、脱線先への不要なタグ混入を防ぐため |

---

## 2. 全体構造（論理 ER 図）

アプリ全体は **6 エンティティ**（ユーザー・認証系 2 つ ＋ メモ本体 4 つ）で構成します。

```mermaid
erDiagram
    USERS ||--o{ AUTH_IDENTITIES : "has"
    USERS ||--o{ PAGES : "owns"
    USERS ||--o{ BLOCKS : "owns"
    USERS ||--o{ BTW_LINKS : "owns"
    USERS ||--o{ PAGE_TAGS : "owns"

    PAGES ||--o{ BLOCKS : "contains (ordered)"
    PAGES ||--o{ PAGE_TAGS : "indexed by"

    PAGES ||--o{ BTW_LINKS : "parent_page"
    BLOCKS |o--o{ BTW_LINKS : "parent_block (nullable)"
    PAGES ||--o| BTW_LINKS : "child_page (max 1 parent)"

    USERS {
        id pk "自前ユーザーID"
        timestamp created_at
        timestamp updated_at
    }

    AUTH_IDENTITIES {
        id pk
        id user_id fk
        string provider "例: clerk"
        string provider_user_id "UNIQUE(provider, provider_user_id)"
        timestamp created_at
    }

    PAGES {
        id pk
        id user_id fk
        boolean pinned
        timestamp created_at
        timestamp updated_at
    }

    BLOCKS {
        id pk "グローバル一意"
        id user_id fk
        id page_id fk
        order position "ページ内の並び順"
        text text "Markdown 平文"
        timestamp created_at
        timestamp updated_at
    }

    BTW_LINKS {
        id pk
        id user_id fk
        id parent_page_id fk "分岐元の親ページ"
        id parent_block_id fk "分岐元の親ブロック (NULL可)"
        id child_page_id fk "分岐先の btw ページ (UNIQUE)"
        text anchor_quote "分岐時点のテキスト抜粋"
        int color_index "識別色 (要否検討可)"
        timestamp created_at
    }

    PAGE_TAGS {
        id user_id pk_fk
        id page_id pk_fk
        string tag pk "抽出された #タグ"
    }
```

---

## 3. エンティティ別 論理定義

### 3.1 `users`（内部ユーザー）
- **責務**: アプリ内すべてのデータの所有者。プロフィール情報やパスワード等は持たない。
- **主要属性**: `id`, `created_at`, `updated_at`
- **ライフサイクル**: 退会時は `users` を削除することで配下の全データを一括削除する。

### 3.2 `auth_identities`（外部認証との紐づけ）※Phase 7 で本格利用
- **責務**: Clerk 等の外部認証 ID と自前 `users.id` のマッピング。
- **主要属性**: `id`, `user_id`, `provider`, `provider_user_id`, `created_at`
- **一意性**: `(provider, provider_user_id)` で一意。

### 3.3 `pages`（ページ ＝ ブロックの集合体）
- **責務**: 1 枚のページを表すノード。トップレベルページも `btw` の分岐先ページも、すべて対等にこのエンティティとして扱う。
- **主要属性**: `id`, `user_id`, `pinned`, `created_at`, `updated_at`
- **タイトルの扱い**: タイトル専用カラムは持たず、先頭ブロック（1 行目）から導出する。
- **トップレベルページの判定**: `btw_links.child_page_id` に登場しない `pages` をトップレベルページ（サイドバー一覧対象）とみなす。

### 3.4 `blocks`（ページを構成する段落ブロック）
- **責務**: ページ描画の最小単位であり、`btw` の分岐起点となる段落。
- **主要属性**:
  - `id`: グローバル一意なブロック ID
  - `user_id`, `page_id`: 所有ユーザーと所属ページ
  - `position`: ページ内の並び順
  - `text`: Markdown 互換の平文（`type` カラムは持たない。複数行コードブロック等のため改行は許容）
  - `created_at`, `updated_at`
- **補足**: 独立ページ化のためにブロックを複製（clone）する場合は、新しい `block_id` を採番して複製先 `page_id` に作成する。

### 3.5 `btw_links`（仮称：`btw` 分岐リンクの中間エンティティ）
- **責務**: 「どの親ページの、どのブロックから、どの `btw` ページが分岐しているか」というエッジ関係だけを表す。
- **主要属性**:
  - `id`（または `(user_id, child_page_id)` の複合キー）
  - `user_id`: 所有ユーザー
  - `parent_page_id`: 分岐元の親ページ（必須）
  - `parent_block_id`: 分岐元の親ブロック（任意・NULL 可）
  - `child_page_id`: 分岐先の `btw` ページ（必須）
  - `anchor_quote`: 分岐時点の親ブロック本文の抜粋スナップショット（任意）
  - `color_index`: 分岐マーカー／グラフ用の識別色（※論理検討時の候補。物理設計では DB に持たずフロント側計算で確定）
  - `created_at`: 分岐作成日時（同一ブロックから複数 `btw` が生えた際の並び順にも利用）
- **なぜ `parent_page_id` と `parent_block_id` の両方を持つのか**:
  - `parent_page_id` は **ツリーの帰属（どのページ配下の枝か）**、`parent_block_id` は **親ページ内のピン留め位置** と役割が異なる。
  - 親の段落ブロックが削除されても、`parent_block_id` を `NULL` に落とすだけで `parent_page_id` と `anchor_quote` を維持でき、子 `btw` が巻き添え削除されたり孤児になったりする事故（Notion のコメント削除問題）を防げる。

### 3.6 `page_tags`（全ページ横断 `#タグ` 検索インデックス）※Phase 4 で本格利用
- **責務**: 全ページ横断でのタグ一覧・補完・関連ページ検索を高速に行うための派生インデックス。
- **主要属性**: `user_id`, `page_id`, `tag`（複合主キー）
- **同期ルール**: ページ内の `blocks.text` 保存時に `#タグ` を抽出し、同一トランザクション内で差分同期する。`btw` 作成時に親ページのタグは複製しない。

---

## 4. 不変条件と業務ルール

1. **ユーザー隔離（多層防御）**
   - 全アプリエンティティ（`pages`, `blocks`, `btw_links`, `page_tags`）に `user_id` を持たせる。
   - すべての参照関係は `user_id` を含めた複合外部キーで縛り、他ユーザーのデータ参照を DB レベルで遮断する（Phase 8 で PostgreSQL RLS も有効化可能）。
2. **純粋な木構造（merge なし）**
   - `btw_links` は `(user_id, child_page_id)` を一意とし、1 つの `btw` ページに親は最大 1 つとする。
   - `parent_page_id ≠ child_page_id` で自己ループを禁止する。
   - `parent_block_id` が指定される場合、必ず同一 `user_id` かつ同一 `parent_page_id` に属する実在ブロックであることを保証する（`(user_id, parent_page_id, parent_block_id)` の複合参照）。
3. **親ブロック削除時の振る舞い**
   - `blocks` の削除時は `btw_links.parent_block_id` のみを `NULL` にする（子 `btw` ページ本体および `parent_page_id`・`anchor_quote` は維持）。
4. **独立ページ化（clone 方式）**
   - 既存の `btw` や任意のブロック群から独立ページを作りたい場合は、対象ブロックを新しい `block_id` で clone して新しいトップレベル `page` を作成する。
   - 将来的に「移動（切り離し）」が必要になった場合でも、該当 `btw_links` レコードを削除するだけで対応可能。

---

## 5. 物理設計（SQL / DDL）での確定結果

残論点はすべて確定し、物理設計・DDL・`goose` ＋ `sqlc` 構成を [phase1-db-physical-design.md](./phase1-db-physical-design.md) および [BTW_MEMO_DESIGN.md](../BTW_MEMO_DESIGN.md)（§5, §6, §7, §8）へ反映済みです。

- [x] **`blocks` の物理格納方式**: 独立した `blocks` テーブルとして定義（複合 FK・`ON DELETE SET NULL (parent_block_id)`・`sqlc` との親和性を優先）
- [x] **`blocks.position` の表現**: `INTEGER`（`CHECK (position >= 0)` ＋ `UNIQUE (user_id, page_id, position) DEFERRABLE INITIALLY IMMEDIATE`）＋アプリ層バリデーションで `0..N-1` 連番維持（並び替え Tx 内のみ `SET CONSTRAINTS ... DEFERRED`）
- [x] **ID と時刻の型**: ID は `UUID`（UUIDv7、Go 側採番）／ 時刻は `TIMESTAMPTZ`
- [x] **`btw_links` の細部**: テーブル名は `btw_links`、`color_index` は DB に持たずフロント側計算
- [x] **親ページ削除時の挙動**: `btw_links` のみ削除（`ON DELETE CASCADE`）し、子 `btw` ページ本体は独立ページとして残す（誤削除防止）
- [x] **Phase 1 マイグレーションの範囲**: 最小 3 テーブル（`users` / `pages` / `blocks`）を `00001_init.sql` で先行作成し、Phase 3・4・7 で増分マイグレーションを追加
- [x] **設計書への反映**: [phase1-db-physical-design.md](./phase1-db-physical-design.md) を作成し、[BTW_MEMO_DESIGN.md](../BTW_MEMO_DESIGN.md)（§2, §3, §5, §6, §7, §8）へ反映済み
