-- name: ListArticleTags :many
SELECT 
    t.id, t.name, t.slug, t.created_at, t.updated_at,
    COUNT(a.id) AS usage_count
FROM article_tags t
LEFT JOIN article_tag_pivots at ON t.id = at.tag_id
LEFT JOIN articles a ON at.article_id = a.id AND a.deleted_at IS NULL
GROUP BY t.id
ORDER BY t.name ASC;

-- name: ListPublicArticleTags :many
SELECT 
    t.id, t.name, t.slug, t.created_at, t.updated_at,
    COUNT(a.id) AS usage_count
FROM article_tags t
LEFT JOIN article_tag_pivots at ON t.id = at.tag_id
LEFT JOIN articles a ON at.article_id = a.id AND a.status = 'published' AND a.deleted_at IS NULL
GROUP BY t.id
ORDER BY t.name ASC;

-- name: GetArticleTagByID :one
SELECT id, name, slug, created_at, updated_at
FROM article_tags
WHERE id = ?
LIMIT 1;

-- name: GetArticleTagBySlug :one
SELECT id, name, slug, created_at, updated_at
FROM article_tags
WHERE slug = ?
LIMIT 1;

-- name: GetArticleTagByName :one
SELECT id, name, slug, created_at, updated_at
FROM article_tags
WHERE name = ?
LIMIT 1;

-- name: CreateArticleTag :exec
INSERT INTO article_tags (id, name, slug, created_at, updated_at)
VALUES (?, ?, ?, ?, ?);

-- name: UpdateArticleTag :exec
UPDATE article_tags
SET name = ?, slug = ?, updated_at = ?
WHERE id = ?;

-- name: DeleteArticleTag :exec
DELETE FROM article_tags
WHERE id = ?;

-- name: CountArticleTags :one
SELECT COUNT(*) FROM article_tags;
