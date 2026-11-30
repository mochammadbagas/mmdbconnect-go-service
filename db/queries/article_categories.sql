-- name: ListArticleCategories :many
SELECT 
    c.id, c.name, c.slug, c.description, c.created_at, c.updated_at,
    COUNT(a.id) AS article_count
FROM article_categories c
LEFT JOIN articles a ON c.id = a.category_id AND a.deleted_at IS NULL
GROUP BY c.id
ORDER BY c.name ASC;

-- name: ListPublicArticleCategories :many
SELECT 
    c.id, c.name, c.slug, c.description, c.created_at, c.updated_at,
    COUNT(a.id) AS article_count
FROM article_categories c
LEFT JOIN articles a ON c.id = a.category_id AND a.status = 'published' AND a.deleted_at IS NULL
GROUP BY c.id
ORDER BY c.name ASC;

-- name: GetArticleCategoryByID :one
SELECT id, name, slug, description, created_at, updated_at
FROM article_categories
WHERE id = ?
LIMIT 1;

-- name: GetArticleCategoryBySlug :one
SELECT id, name, slug, description, created_at, updated_at
FROM article_categories
WHERE slug = ?
LIMIT 1;

-- name: CreateArticleCategory :exec
INSERT INTO article_categories (id, name, slug, description, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?);

-- name: UpdateArticleCategory :exec
UPDATE article_categories
SET name = ?, slug = ?, description = ?, updated_at = ?
WHERE id = ?;

-- name: DeleteArticleCategory :exec
DELETE FROM article_categories
WHERE id = ?;

-- name: CountArticleCategories :one
SELECT COUNT(*) FROM article_categories;

-- name: CountArticlesByArticleCategoryID :one
SELECT COUNT(*) FROM articles
WHERE category_id = ? AND deleted_at IS NULL;

-- name: DetachArticleCategoryFromSoftDeletedArticles :exec
UPDATE articles
SET category_id = NULL
WHERE category_id = ? AND deleted_at IS NOT NULL;
