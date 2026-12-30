-- +goose Up
CREATE TABLE btw_links (
    id              UUID        PRIMARY KEY,
    user_id         UUID        NOT NULL,
    parent_page_id  UUID        NOT NULL,
    parent_block_id UUID,
    child_page_id   UUID        NOT NULL,
    anchor_quote    TEXT        NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT chk_btw_links_no_self_loop
        CHECK (parent_page_id <> child_page_id),

    -- 1 つの子 btw ページは高々 1 つの親しか持てない（木構造保証）
    -- 同時にトップレベルページ絞り込み（NOT EXISTS）や祖先辿りの検索インデックスを兼ねる
    CONSTRAINT uq_btw_links_user_child_page
        UNIQUE (user_id, child_page_id),

    -- 親ページ削除時はリンクのみ削除し、子 btw ページ本体は独立ページとして残す
    CONSTRAINT fk_btw_links_parent_page
        FOREIGN KEY (user_id, parent_page_id)
        REFERENCES pages (user_id, id)
        ON DELETE CASCADE,

    CONSTRAINT fk_btw_links_child_page
        FOREIGN KEY (user_id, child_page_id)
        REFERENCES pages (user_id, id)
        ON DELETE CASCADE,

    -- 親ブロック削除時は parent_block_id のみ NULL 化（PostgreSQL 15+ 列指定 SET NULL）
    CONSTRAINT fk_btw_links_parent_block
        FOREIGN KEY (user_id, parent_page_id, parent_block_id)
        REFERENCES blocks (user_id, page_id, id)
        ON DELETE SET NULL (parent_block_id)
);

-- 親ページ配下の btw 一覧取得（作成順・ID 順）
CREATE INDEX idx_btw_links_user_parent_page
    ON btw_links (user_id, parent_page_id, created_at ASC, id ASC);

-- アンカー行ブロックに紐づく btw 検索（parent_block_id IS NULL の削除済みアンカーは除外）
CREATE INDEX idx_btw_links_user_parent_block
    ON btw_links (user_id, parent_page_id, parent_block_id)
    WHERE parent_block_id IS NOT NULL;

-- +goose Down
DROP TABLE btw_links;
