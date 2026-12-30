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
