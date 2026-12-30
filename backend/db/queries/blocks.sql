-- name: ListBlocksByPage :many
SELECT id, user_id, page_id, position, text, created_at, updated_at
FROM blocks
WHERE user_id = $1 AND page_id = $2
ORDER BY position ASC;

-- name: ListBlockIDsByPage :many
SELECT id
FROM blocks
WHERE user_id = $1 AND page_id = $2
ORDER BY position ASC;

-- name: InsertBlock :one
INSERT INTO blocks (id, user_id, page_id, position, text)
VALUES ($3, $1, $2, $4, $5)
RETURNING id, user_id, page_id, position, text, created_at, updated_at;

-- name: UpdateBlockIfChanged :exec
UPDATE blocks
SET position = $4,
    text = $5,
    updated_at = now()
WHERE user_id = $1
  AND page_id = $2
  AND id = $3
  AND (position IS DISTINCT FROM $4 OR text IS DISTINCT FROM $5);

-- name: DeleteBlocksByIDs :exec
DELETE FROM blocks
WHERE user_id = $1
  AND page_id = $2
  AND id = ANY(sqlc.arg(ids)::uuid[]);

-- name: BlockExistsInPage :one
SELECT EXISTS (
    SELECT 1
    FROM blocks
    WHERE user_id = $1
      AND page_id = $2
      AND id = $3
)::boolean;
