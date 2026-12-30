-- name: ListPages :many
SELECT
    p.id,
    p.user_id,
    p.pinned,
    p.created_at,
    p.updated_at,
    COALESCE(left(split_part(first_block.text, E'\n', 1), 200), '')::text AS title_line
FROM pages p
LEFT JOIN LATERAL (
    SELECT b.text
    FROM blocks b
    WHERE b.user_id = p.user_id AND b.page_id = p.id
    ORDER BY b.position ASC
    LIMIT 1
) first_block ON TRUE
WHERE p.user_id = $1
  AND NOT EXISTS (
      SELECT 1
      FROM btw_links bl
      WHERE bl.user_id = p.user_id
        AND bl.child_page_id = p.id
  )
ORDER BY p.pinned DESC, p.updated_at DESC, p.id DESC;

-- name: CreatePage :one
INSERT INTO pages (id, user_id)
VALUES ($2, $1)
RETURNING id, user_id, pinned, created_at, updated_at;

-- name: GetPage :one
SELECT id, user_id, pinned, created_at, updated_at
FROM pages
WHERE user_id = $1 AND id = $2;

-- name: TouchPageForWrite :one
UPDATE pages
SET updated_at = now()
WHERE user_id = $1 AND id = $2
RETURNING id, user_id, pinned, created_at, updated_at;

-- name: LockPageForDelete :one
SELECT id, user_id, pinned, created_at, updated_at
FROM pages
WHERE user_id = $1 AND id = $2
FOR UPDATE;

-- name: DeletePage :execrows
DELETE FROM pages
WHERE user_id = $1 AND id = $2;
