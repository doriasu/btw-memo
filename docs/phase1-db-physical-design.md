# Phase 1 DB 物理設計仕様（btw-memo）

> **位置づけ**: [phase1-db-logical-design.md](./phase1-db-logical-design.md) の論理設計を確定させ、PostgreSQL 17 ＋ `goose` ＋ `sqlc`（`pgx/v5`）での実装に落とし込む **物理設計仕様** です。本体仕様書 [BTW_MEMO_DESIGN.md](../BTW_MEMO_DESIGN.md)（§5, §6, §7, §8）および [AGENTS.md](../AGENTS.md) にも反映しています。

---

## 1. 確定した物理設計方針

論理設計メモ（§5）の残論点および物理設計レビューの指摘を以下の通り確定する。

| 論点 | 確定方針 | 採用理由 |
| :--- | :--- | :--- |
| **スキーマ／クエリ管理** | **`goose`（連番 SQL マイグレーション）＋ `sqlc`（`pgx/v5` コード自動生成）** | PostgreSQL 固有の複合 FK・列指定 `ON DELETE SET NULL`・遅延制約・将来の RLS を制約なく素の DDL で記述でき、かつ SQL と Go 型の乖離をコンパイル時に検出できるため |
| **現在スキーマのスナップショット** | `make db-migrate` 実行時に Docker 内 `pg_dump --schema-only` で `backend/db/schema.sql` を更新 | ホスト環境差異を避けつつ、Rails の `db/schema.rb` と同様に 1 ファイルで最新スキーマ全体像を把握するため |
| **`blocks` の物理格納方式** | 独立した **`blocks` テーブル** | Phase 3 の `btw_links` から `(user_id, parent_page_id, parent_block_id)` の複合外部キー＋`ON DELETE SET NULL (parent_block_id)` を DB 制約で保証でき、`sqlc` との相性も良いため |
| **`blocks.position` の表現** | **`INTEGER`**（`>= 0`・`DEFERRABLE INITIALLY IMMEDIATE`）＋アプリ層バリデーションで `0..N-1` 連番維持 | 連結リストのような循環・孤立リスクがなく `ORDER BY position` で高速取得可能。普段は即時重複チェックでバグを即検知し、並び替え Tx 内だけ `SET CONSTRAINTS ... DEFERRED` を使うため |
| **ページの最小ブロック数** | **常に `N >= 1` 件のブロックを持つ（0 ブロック禁止）** | 先頭ブロック 1 行目からのタイトル導出やエディタ前提を崩さないため（空配列保存・空 `block_ids` clone・最後の 1 ブロック削除はすべて `400 Bad Request`） |
| **主キー ID・時刻型** | **ID = `UUID`（UUIDv7、Go 側採番）／ 時刻 = `TIMESTAMPTZ`** | PostgreSQL の標準型でインデックス効率が高く（16 bytes 固定長・時系列ソート可能）、`sqlc` + `pgx/v5` で `uuid.UUID` / `*uuid.UUID` / `time.Time` にネイティブ対応できるため |
| **`btw_links` の細部** | テーブル名は **`btw_links`**。`color_index` は DB に持たずフロント側で計算 | 分岐エッジの責務に絞り、表示都合の属性を DB スキーマに持ち込まないため |
| **親ページ削除時の挙動** | **`btw_links` のみ削除し、子 `btw` ページ本体は独立ページとして残す** | 親削除による子思考メモの誤削除を防ぎつつ、`parent_page_id` の `ON DELETE CASCADE` と自然に一致させるため |
| **Phase 1 マイグレーション範囲** | **最小 3 テーブル（`users` / `pages` / `blocks`）を先行作成**し、Phase 3・4・7 で増分マイグレーションを追加 | 1 フェーズ＝1 関心事の原則を守りつつ、将来の複合 FK に必要な `UNIQUE` 制約だけを初回から仕込んで手戻りをなくすため |

---

## 2. `goose` ＋ `sqlc` 構成と開発・運用フロー

### 2.1 ディレクトリ構成

```text
backend/
├── sqlc.yaml                  # sqlc 設定（pgx/v5, uuid.UUID / *uuid.UUID / time.Time）
├── db/
│   ├── migrations/            # goose 管理のバージョン付き DDL（唯一の正）
│   │   ├── embed.go           # //go:embed *.sql
│   │   └── 00001_init.sql
│   ├── queries/               # sqlc に食わせる手書き SQL クエリ
│   │   ├── users.sql
│   │   ├── pages.sql
│   │   └── blocks.sql
│   └── schema.sql             # pg_dump --schema-only による最新スキーマ参照用ダンプ
├── cmd/
│   ├── server/main.go
│   └── migrate/main.go        # ローカル・CI・本番デプロイ前マイグレーション用 CLI
└── internal/
    ├── db/
    │   ├── db.go              # pgxpool 接続（既存）
    │   ├── migrate.go         # goose.NewProvider + stdlib.OpenDBFromPool（テスト共用）
    │   └── sqlcgen/           # ★ sqlc 自動生成コード（手編集禁止）
    └── repo/                  # userId 束縛リポジトリ（NewUserRepo(pool, userID)）
```

### 2.2 `backend/sqlc.yaml` 仕様

```yaml
version: "2"
sql:
  - engine: "postgresql"
    schema: "db/migrations"
    queries: "db/queries"
    gen:
      go:
        package: "sqlcgen"
        out: "internal/db/sqlcgen"
        sql_package: "pgx/v5"
        emit_json_tags: false
        emit_empty_slices: true
        emit_pointers_for_null_types: true
        overrides:
          - db_type: "uuid"
            go_type:
              import: "github.com/google/uuid"
              type: "UUID"
          - db_type: "uuid"
            nullable: true
            go_type:
              import: "github.com/google/uuid"
              type: "UUID"
              pointer: true
          - db_type: "pg_catalog.timestamptz"
            go_type:
              import: "time"
              type: "Time"
          - db_type: "pg_catalog.timestamptz"
            nullable: true
            go_type:
              import: "time"
              type: "Time"
              pointer: true
```

- `pgx/v5` の `pgtype.UUIDCodec` は `uuid.UUID` および `*uuid.UUID` をバイナリ形式でネイティブサポートするため、NULL 可 UUID は `uuid.NullUUID` ではなく `*uuid.UUID`（`pointer: true`）を採用する。
- `pg_catalog.timestamptz` も `nullable: false`（`time.Time`）と `nullable: true`（`*time.Time`）の双方を定義し、`emit_pointers_for_null_types: true` と合わせて生成コードから `pgtype.*` を排除する。
- `sqlc` は `goose` 形式（`-- +goose Up` / `-- +goose Down`）のマイグレーションファイルをそのままスキーマとして解釈する。
- 生成コード `internal/db/sqlcgen` はハンドラから直接呼ばず、必ず `internal/repo` の `NewUserRepo(pool, userID)` 経由で利用する。すべての業務クエリは先頭パラメータ `$1` に `user_id` を必須とする。
- `SET CONSTRAINTS uq_blocks_user_page_position DEFERRED` のようなセッション／トランザクション制御文は `db/queries/*.sql` に置かず、`internal/repo` から `tx.Exec(...)` で直接発行する（`sqlc` パーサ非対応によるエラー回避）。
- 差分同期や clone で `ANY($3::uuid[])` に `[]uuid.UUID` を渡すクエリは、Phase 1 の PostgreSQL 統合テストで `pgx/v5` の配列エンコード疎通を必ず検証する。

### 2.3 ツール管理・Makefile・テスト・Neon 運用方針

- **`mise.toml`**: `sqlc` CLI を **`1.28+`（最新安定版）でバージョン固定**して追加する（PostgreSQL 15+ の `ON DELETE SET NULL (col)` 構文を確実に解析するため）。
- **`goose` の実行方式**:
  - `backend/go.mod` に `github.com/pressly/goose/v3` をライブラリ導入する。
  - `internal/db/migrate.go` では `db.Open` が返す `*pgxpool.Pool` を `github.com/jackc/pgx/v5/stdlib` の `stdlib.OpenDBFromPool(pool)` で `*sql.DB` に橋渡しし、グローバル状態を避けられる **`goose.NewProvider(goose.DialectPostgres, sqlDB, migrations.FS, goose.WithSessionLocker(locker))`**（`lock.NewPostgresSessionLocker()` 併用）を使用する（セッションロック保持と DDL 実行で 2 接続を使用するため、プール設定は `MaxConns >= 2` を満たすこと）。
  - `cmd/migrate` の接続先は **`DIRECT_DATABASE_URL` が設定されていれば優先し、未設定時は `DATABASE_URL` へフォールバック**する（ローカル開発は `DATABASE_URL` のみで動作し、本番 Neon のみ Direct URL を指定できる）。
- **Makefile**:
  - `make db-migrate`: `go run ./cmd/migrate up` を実行し、ローカル環境では Docker コンテナ内の `pg_dump` で `backend/db/schema.sql` を更新する（ホスト環境依存・`goose` 管理テーブル混入・PG 17.6+ のランダム `\restrict` / `\unrestrict` 行によるノイズ差分を排除し、途中失敗で追跡ファイルを空にしないよう一時ファイル経由で置換する）：
    ```bash
    set -euo pipefail
    tmp_schema="$(mktemp)"
    trap 'rm -f "$tmp_schema"' EXIT
    docker compose exec -T postgres pg_dump \
      --schema-only --no-owner --no-privileges \
      --exclude-table=goose_db_version --exclude-table=goose_db_version_id_seq \
      -U btw -d btw_memo \
      | grep -Ev '^\\(un)?restrict ' > "$tmp_schema"
    mv "$tmp_schema" backend/db/schema.sql
    ```
  - `make sqlc`: `cd backend && sqlc generate` を実行する。
- **テスト用 DB の分離**:
  - `make test-db` は開発 DB（`btw_memo`）とは分離したテスト専用 DB（`btw_memo_test`）に対して実行し、開発データを破壊しないようにする。
  - `compose.yaml` は初回に `btw_memo` のみ作成する（また `/docker-entrypoint-initdb.d/` は既存ボリュームでは再実行されない）ため、`make test-db` 側で `psql` 経由により `btw_memo_test` の存在を確認して未作成なら `CREATE DATABASE btw_memo_test` を冪等に実行した上で、テスト初期化から `internal/db/migrate.go` の embed SQL を適用する。
- **Phase 1 ダミーユーザーシードの配置**:
  - 固定 UUIDv7 定数 `01900000-0000-7000-8000-000000000001` は **絶対に `goose` マイグレーション SQL（`00001_init.sql`）へ書かない**（本番 Neon への混入防止）。
  - Phase 1 の開発用起動処理／ダミー認証ミドルウェア側でのみ冪等シード（`INSERT INTO users (id) VALUES ($1) ON CONFLICT (id) DO NOTHING`）し、Phase 7 の Clerk 導入時に撤去する。
- **本番 Neon 接続の使い分け（Phase 8）**:
  - **Go API サーバ本体（`DATABASE_URL`）**: Neon の **Pooled URL（`-pooler` あり・PgBouncer 経由）**＋`pgxpool`（Cloud Run 1 台あたり `MaxConns` は 5〜10 程度）。PgBouncer（Transaction Pooling）との互換性を保つため `default_query_exec_mode=cache_describe` の指定を推奨する。
  - **マイグレーション実行（`DIRECT_DATABASE_URL`）**: `cmd/migrate` は session-level advisory lock や DDL を安全に実行するため、PgBouncer を通さない **Direct URL（`-pooler` なし）** を使用する。

---

## 3. Phase 1 物理 DDL（`backend/db/migrations/00001_init.sql`）

```sql
-- +goose Up
CREATE TABLE users (
    id         UUID        PRIMARY KEY,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    -- 可変属性はないが、主要エンティティ（users / pages / blocks）の共通タイムスタンプ規約のため保持
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE pages (
    id         UUID        PRIMARY KEY,
    user_id    UUID        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    pinned     BOOLEAN     NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    -- 子テーブルからの複合外部キー参照用 兼 user_id スコープの単一取得インデックス
    CONSTRAINT uq_pages_user_id_id UNIQUE (user_id, id)
);

-- ページ一覧取得（ピン留め優先 → 更新日時降順 → ID 降順）
CREATE INDEX idx_pages_user_list
    ON pages (user_id, pinned DESC, updated_at DESC, id DESC);

CREATE TABLE blocks (
    id         UUID        PRIMARY KEY,
    user_id    UUID        NOT NULL,
    page_id    UUID        NOT NULL,
    position   INTEGER     NOT NULL,
    text       TEXT        NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT chk_blocks_position_non_negative
        CHECK (position >= 0),

    -- ユーザー跨ぎ参照を DB レベルで遮断（ページ削除時は配下ブロックも連鎖削除）
    CONSTRAINT fk_blocks_page
        FOREIGN KEY (user_id, page_id)
        REFERENCES pages (user_id, id)
        ON DELETE CASCADE,

    -- Phase 3 の btw_links から複合 FK で参照するため
    CONSTRAINT uq_blocks_user_page_id
        UNIQUE (user_id, page_id, id),

    -- 同一ページ内の位置重複を防止（普段は即時チェックし、並び替え Tx 内のみ DEFERRED 化）
    -- 同時に WHERE user_id = $1 AND page_id = $2 ORDER BY position ASC の検索インデックスを兼ねる
    CONSTRAINT uq_blocks_user_page_position
        UNIQUE (user_id, page_id, position)
        DEFERRABLE INITIALLY IMMEDIATE
);

-- +goose Down
DROP TABLE blocks;
DROP TABLE pages;
DROP TABLE users;
```

### 3.1 制約・インデックス設計の補足

- **`users` 削除の連鎖**: `users` → `pages`（`ON DELETE CASCADE`）→ `blocks`（`ON DELETE CASCADE`）と伝播するため、`DELETE FROM users WHERE id = $1` でユーザー配下の全データが完全削除される。
- **`uq_pages_user_id_id` と `PRIMARY KEY (id)` の併用**: `id` を単独 PK に保つことで UUID のグローバル一意性を保証しつつ、`UNIQUE (user_id, id)` を複合外部キーの参照先および `WHERE user_id = $1 AND id = $2` のルックアップインデックスとして機能させる。
- **`blocks` のインデックス本数**: `PRIMARY KEY (id)`・`uq_blocks_user_page_id (user_id, page_id, id)`・`uq_blocks_user_page_position (user_id, page_id, position)` の 3 本で全アクセスパターンをカバーできるため、冗長な `(user_id, id)` インデックスは追加しない。
- **`uq_blocks_user_page_position` の `DEFERRABLE INITIALLY IMMEDIATE`**:
  - 通常操作での `position` 重複バグはその SQL 実行時点で即座に検知する。
  - 並び替え・位置詰め直しを行うトランザクションの先頭でのみ `SET CONSTRAINTS uq_blocks_user_page_position DEFERRED` を発行し、Tx 完了時（`COMMIT` 時）に重複ゼロを検証する。
  - PostgreSQL の仕様上 `DEFERRABLE` 制約は `INSERT ... ON CONFLICT` の arbiter には指定できないため、差分同期では主キー `id` 基準の明示的な `DELETE`（削除された ID のみ）／`UPDATE`（残存 ID）／`INSERT`（新規 ID のみ）を用いる。

---

## 4. 後続フェーズの増分マイグレーション計画

Phase 1 で仕込んだ複合 `UNIQUE` 制約に接続する形で、後続フェーズで以下の DDL を追加する。

### 4.1 Phase 3: `00002_create_btw_links.sql`

```sql
-- +goose Up
CREATE TABLE btw_links (
    id              UUID        PRIMARY KEY,
    user_id         UUID        NOT NULL,
    parent_page_id  UUID        NOT NULL,
    parent_block_id UUID,
    child_page_id   UUID        NOT NULL,
    anchor_quote    TEXT        NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),

    -- 自己ループ禁止
    CONSTRAINT chk_btw_links_no_self_loop
        CHECK (parent_page_id <> child_page_id),

    -- 純粋な木構造：1 つの btw ページに親は最大 1 つ（トップレベル判定にも利用）
    CONSTRAINT uq_btw_links_user_child_page
        UNIQUE (user_id, child_page_id),

    -- 親ページ削除時はリンクのみ削除し、子 btw ページ本体は独立ページとして残す
    CONSTRAINT fk_btw_links_parent_page
        FOREIGN KEY (user_id, parent_page_id)
        REFERENCES pages (user_id, id)
        ON DELETE CASCADE,

    -- 子 btw ページ削除時は該当リンクも削除
    CONSTRAINT fk_btw_links_child_page
        FOREIGN KEY (user_id, child_page_id)
        REFERENCES pages (user_id, id)
        ON DELETE CASCADE,

    -- 親ブロック削除時は parent_block_id のみ NULL 化（PostgreSQL 15+ 列指定 SET NULL）
    -- user_id と parent_page_id は維持され、子 btw が孤児化・巻き添え削除される事故を防ぐ
    CONSTRAINT fk_btw_links_parent_block
        FOREIGN KEY (user_id, parent_page_id, parent_block_id)
        REFERENCES blocks (user_id, page_id, id)
        ON DELETE SET NULL (parent_block_id)
);

-- 親ページ配下の btw 一覧（作成順）
CREATE INDEX idx_btw_links_user_parent_page
    ON btw_links (user_id, parent_page_id, created_at ASC, id ASC);

-- 親ブロック別の btw 参照用（NULL 除外の部分インデックス）
CREATE INDEX idx_btw_links_user_parent_block
    ON btw_links (user_id, parent_page_id, parent_block_id)
    WHERE parent_block_id IS NOT NULL;

-- +goose Down
DROP TABLE btw_links;
```

- **親ページ削除時のダイヤモンド FK 対策**: `DELETE /api/pages/:pageId` では、同一トランザクション内で `pages` を `FOR UPDATE` ロックしたあと、先に `DELETE FROM btw_links WHERE user_id = $1 AND (parent_page_id = $2 OR child_page_id = $2)` を実行してから `DELETE FROM pages` を行う（`blocks` 連鎖削除経由の不要な `SET NULL` UPDATE を回避）。あわせて PG17 統合テストで `parent_block_id` 紐づき `btw_links` が存在する状態での `DELETE /pages/:id` および `DELETE FROM users` を必ず検証する。
- **循環参照（2 ホップ以上）の防止と防御**: `btw_links` の `parent_page_id` / `child_page_id` は作成後に更新不可（不変）とし、新規 `btw` は常に新 `child_page_id` を採番するため 2 ホップ以上の循環は構造的に発生しない。さらに防御的措置として、Phase 6 のツリー取得 `WITH RECURSIVE` には PostgreSQL 14+ の **`CYCLE` 句** を必ず付与する。
- **`anchor_quote` 長の上限**: 親ブロック全文が長文でも肥大化しないよう、アプリ層で抜粋上限（例：200 文字）に切り詰めて保存する。

### 4.2 Phase 4: `00003_create_page_tags.sql`

```sql
-- +goose Up
CREATE TABLE page_tags (
    user_id UUID NOT NULL,
    page_id UUID NOT NULL,
    tag     TEXT NOT NULL,

    PRIMARY KEY (user_id, page_id, tag),

    -- 先頭 '#' を除いた空白（全角スペース U+3000 含む）なし・非空の正規化タグのみ許可
    CONSTRAINT chk_page_tags_tag_normalized
        CHECK (
            length(tag) > 0
            AND tag = btrim(tag)
            AND tag !~ E'[[:space:]\u3000]'
            AND left(tag, 1) <> '#'
        ),

    CONSTRAINT fk_page_tags_page
        FOREIGN KEY (user_id, page_id)
        REFERENCES pages (user_id, id)
        ON DELETE CASCADE
);

-- 全ページ横断のタグ補完・関連ページ検索用
CREATE INDEX idx_page_tags_user_tag
    ON page_tags (user_id, tag, page_id);

-- +goose Down
DROP TABLE page_tags;
```

### 4.3 Phase 7: `00004_create_auth_identities.sql`

```sql
-- +goose Up
CREATE TABLE auth_identities (
    id               UUID        PRIMARY KEY,
    user_id          UUID        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    provider         TEXT        NOT NULL,
    provider_user_id TEXT        NOT NULL,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT chk_auth_identities_provider_valid
        CHECK (length(provider) > 0 AND provider = btrim(provider)),
    CONSTRAINT chk_auth_identities_provider_user_id_valid
        CHECK (length(provider_user_id) > 0 AND provider_user_id = btrim(provider_user_id)),
    CONSTRAINT uq_auth_identities_provider_user
        UNIQUE (provider, provider_user_id)
);

CREATE INDEX idx_auth_identities_user_id
    ON auth_identities (user_id);

-- +goose Down
DROP TABLE auth_identities;
```

---

## 5. トランザクション・ロック階層・バリデーション・RLS 設計

### 5.1 リポジトリ共通トランザクション入口（デッドロック防止 ＆ RLS 準備）

`internal/repo.UserRepo` は、**すべての読み取り・書き込みを共通のトランザクションヘルパー経由に統一**する：

1. **`withTx(ctx, readOnly, fn)`（読み取り・複数ページ横断用）**:
   - トランザクションを開始して `fn(qtx)` を実行する。
   - Phase 8 で RLS を有効化する際は、この 1 箇所の先頭に `SELECT set_config('app.current_user_id', $1, true)` を追加するだけで全クエリが RLS 対応できる。
2. **`withPageWriteTx(ctx, pageID, fn)`（ページ配下の全更新用）**:
   - `withTx(ctx, false, ...)` 内で **最初に必ず親 `pages` 行を 1 クエリでロック＋所有権確認＋`updated_at` 更新**する：
     ```sql
     UPDATE pages
     SET updated_at = now()
     WHERE user_id = $1 AND id = $2
     RETURNING id;
     ```
   - 0 件なら即 `ErrNotFound`（`404`）を返し、子テーブルには一切触れない。
   - PostgreSQL の `UPDATE`（主キー／ユニークキー非変更）は自動的に `FOR NO KEY UPDATE` ロックを取得するため、**ページ配下を変更する全処理（ブロック差分同期 `PUT`・将来の単一ブロック更新・`btw` 作成・`page_tags` 同期）が必ず「親 `pages` → 子テーブル」の単一ロック順序に統一され、AB-BA デッドロック（`40P01`）を構造的に防止**できる。
   - ページ削除（Phase 3 の `DELETE /api/pages/:pageId`）のみ、明示的に `SELECT id FROM pages WHERE user_id = $1 AND id = $2 FOR UPDATE` を使う。

### 5.2 Phase 1 の実装対象 API・主要クエリと業務不変条件

Phase 1 で実装する最小 API は以下の **4 本** に固定する（`DELETE /api/pages/:pageId` は Phase 3、`PATCH /api/pages/:pageId` ピン留めは Phase 8 で追加。単一ブロック単位の `PATCH` / `DELETE` は必要になった場合のみ追加し、下記の不変条件と `withPageWriteTx` ロック順序を同様に適用する）：

1. **ページ一覧取得（`GET /api/pages`）**:
   - `pages` を `idx_pages_user_list` でソート取得しつつ、`LEFT JOIN LATERAL` で `blocks` の先頭行（`ORDER BY position ASC LIMIT 1`）だけを取得し、先頭 1 行目（例：`left(split_part(COALESCE(first_block.text, ''), E'\n', 1), 200)::text AS title_line`、または Go 側での 1 行目抽出）として非 NULL の `string` で返す（長文ブロック貼り付け時に一覧レスポンスが肥大化するのを防ぐ）。
   - Phase 3 以降は `WHERE NOT EXISTS (SELECT 1 FROM btw_links l WHERE l.user_id = p.user_id AND l.child_page_id = p.id)` を足してトップレベルページのみを一覧対象にする（`uq_btw_links_user_child_page` がアンチジョインに効く）。
2. **ページ作成（`POST /api/pages`）**:
   - 1 トランザクション内で `pages` 1 件 ＋ 空の初期ブロック（`position = 0`, `text = ''`）1 件を同時作成する。
3. **ページ詳細取得（`GET /api/pages/:pageId`）**:
   - `pages` を `WHERE user_id = $1 AND id = $2` で取得（0 件なら `404`）。
   - `blocks` を `WHERE user_id = $1 AND page_id = $2 ORDER BY position ASC` で取得（`uq_blocks_user_page_position` インデックス利用）。
4. **ページ内ブロック差分同期（`PUT /api/pages/:pageId/blocks`）および全フェーズ共通の不変条件**:
   - **最小 1 ブロック不変条件（`N >= 1`）**:
     - `PUT /api/pages/:pageId/blocks` での空配列 `[]` は **`400 Bad Request`**。
     - 将来単一ブロック削除 API を設ける場合も最後の 1 ブロック削除は **`400 Bad Request`** で拒否（本文を空にしたい場合は `text = ''` への更新、ページごと消したい場合は Phase 3 の `DELETE /api/pages/:pageId` を使う）。
     - Phase 5 の `POST /api/pages/:pageId/clone` で `block_ids: []` を明示指定した場合も **`400 Bad Request`**。
   - **【厳守】ID を維持する差分同期・Go 側 UUIDv7 採番・未知 ID の拒否**:
     - Phase 3 の `fk_btw_links_parent_block` の `ON DELETE SET NULL (parent_block_id)` は遅延不可で `DELETE` 実行時に即時発火する。そのため「ページ内全 `blocks` を `DELETE` してから再 `INSERT`」すると、編集・並び替えのたびに全 `btw` のアンカーが `NULL` 化してしまうため**全削除＋再挿入は禁止**する。
     - **新規ブロックの ID 採番**: リクエストで新規追加するブロックは `id` を省略または `null` とし、**Go 側で UUIDv7 を採番してレスポンスで返す**（クライアント採番 UUID の受け入れは禁止）。
     - **未知の非 `null` ID の拒否**: `withPageWriteTx` 内でまず DB から対象 `(user_id, page_id)` の既存ブロック ID 集合を取得し、リクエストに含まれる非 `null` の `id` がその集合に存在しない場合は `INSERT` せず **`400 Bad Request`（または一律 `404`）** で拒否する（他ページ／他ユーザー ID の混入、および `PRIMARY KEY` 衝突による存在オラクルを防止）。
     - **差分同期手順**: `withPageWriteTx` 内で `tx.Exec(ctx, "SET CONSTRAINTS uq_blocks_user_page_position DEFERRED")` を発行し、アプリ層で `N >= 1`・`position = 0..N-1`（重複なし・負数なし）・リクエスト内の非 `null` `id` 重複なしを検証した上で、**① 既存集合にあってリクエストにない ID のみ `DELETE`、② 残存する ID は `text` または `position` に変化がある行のみ `UPDATE`（`IS DISTINCT FROM` 条件付きで `updated_at = now()` も更新）、③ `id` が `null` の新規要素のみ Go 採番 UUIDv7 で `INSERT`** を実行する。
   - **複数タブ同時編集の競合方針**:
     - Phase 1〜3 のデバウンス自動保存は **Last-Write-Wins（後勝ち）** を前提とし、必要に応じて将来 `pages.version` による楽観ロックを検討する。

### 5.3 Phase 8 PostgreSQL RLS 設計（多層防御の最終層）

- **対象テーブルの境界**:
  - テナント RLS を有効化するのはアプリデータ 4 テーブル（`pages` / `blocks` / `btw_links` / `page_tags`）のみ。
  - `users` / `auth_identities` は認証ミドルウェアの JIT 解決や `user.deleted` Webhook が `user_id` 確定前に参照するためテナント RLS 対象外とする（`DELETE FROM users` による `ON DELETE CASCADE` は PostgreSQL の RI トリガ仕様上 `FORCE ROW LEVEL SECURITY` もバイパスして子テーブルを連鎖削除できる）。
- **ポリシー式（fail-closed）**:
  - `current_setting(..., true)::uuid` は空文字で `22P02` 例外を起こすため、必ず `NULLIF` を噛ませる：
    ```sql
    USING (user_id = NULLIF(current_setting('app.current_user_id', true), '')::uuid)
    WITH CHECK (user_id = NULLIF(current_setting('app.current_user_id', true), '')::uuid)
    ```
- **トランザクション内設定**:
  - `UserRepo.withTx` の先頭で `SELECT set_config('app.current_user_id', $1, true)` を発行する（トランザクション内限定のため、`pgxpool` および Neon の PgBouncer Transaction Pooling でも他リクエストへ漏洩しない）。
- **DB ロール分離と検証**:
  - テーブル所有者ロールはマイグレーション専用とし、Go API 実行用には **`NOSUPERUSER NOBYPASSRLS`** の専用ロールを作成した上で、対象 4 テーブルに `ENABLE ROW LEVEL SECURITY` ＋ `FORCE ROW LEVEL SECURITY` を適用する。
  - Phase 8 の統合テストでは、**`NOSUPERUSER NOBYPASSRLS` ロール＋`FORCE ROW LEVEL SECURITY` 有効状態**で「他ユーザー行の見えないこと」「`app.current_user_id` 未設定時に fail-closed になること」「`DELETE FROM users` による全子テーブルの連鎖削除が成功すること」を必ず検証する。
