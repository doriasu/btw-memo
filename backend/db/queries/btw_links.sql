-- name: CreateBtwLink :one
INSERT INTO btw_links (
    id,
    user_id,
    parent_page_id,
    parent_block_id,
    child_page_id,
    anchor_quote
)
VALUES ($2, $1, $3, $4, $5, $6)
RETURNING id, user_id, parent_page_id, parent_block_id, child_page_id, anchor_quote, created_at;

-- name: ListBtwLinksByParentPage :many
SELECT
    bl.id,
    bl.user_id,
    bl.parent_page_id,
    bl.parent_block_id,
    bl.child_page_id,
    COALESCE(left(split_part(first_block.text, E'\n', 1), 200), '')::text AS child_title_line,
    (
        SELECT count(*)::integer
        FROM btw_links child_bl
        WHERE child_bl.user_id = bl.user_id
          AND child_bl.parent_page_id = bl.child_page_id
    ) AS child_btw_count,
    bl.anchor_quote,
    bl.created_at
FROM btw_links bl
LEFT JOIN LATERAL (
    SELECT b.text
    FROM blocks b
    WHERE b.user_id = bl.user_id AND b.page_id = bl.child_page_id
    ORDER BY b.position ASC
    LIMIT 1
) first_block ON TRUE
WHERE bl.user_id = $1
  AND bl.parent_page_id = $2
ORDER BY bl.created_at ASC, bl.id ASC;

-- name: ListPageAncestors :many
WITH RECURSIVE ancestor_chain (page_id, depth) AS (
    SELECT bl.parent_page_id, 1
    FROM btw_links bl
    WHERE bl.user_id = $1
      AND bl.child_page_id = sqlc.arg(page_id)
    UNION ALL
    SELECT bl.parent_page_id, ac.depth + 1
    FROM btw_links bl
    INNER JOIN ancestor_chain ac
        ON bl.user_id = $1
       AND bl.child_page_id = ac.page_id
    WHERE bl.parent_page_id <> sqlc.arg(page_id)
) CYCLE page_id SET is_cycle USING path
SELECT
    ac.page_id AS id,
    COALESCE(left(split_part(first_block.text, E'\n', 1), 200), '')::text AS title_line
FROM ancestor_chain ac
LEFT JOIN LATERAL (
    SELECT b.text
    FROM blocks b
    WHERE b.user_id = $1 AND b.page_id = ac.page_id
    ORDER BY b.position ASC
    LIMIT 1
) first_block ON TRUE
WHERE NOT ac.is_cycle
ORDER BY ac.depth DESC;

-- name: DeleteBtwLinksByPage :exec
DELETE FROM btw_links
WHERE user_id = $1
  AND (parent_page_id = sqlc.arg(page_id) OR child_page_id = sqlc.arg(page_id));
