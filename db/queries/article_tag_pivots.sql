-- name: GetArticleTagsByArticleID :many
SELECT t.id, t.name, t.slug, t.created_at, t.updated_at
FROM article_tags t
INNER JOIN article_tag_pivots at ON t.id = at.tag_id
WHERE at.article_id = ?
ORDER BY t.name ASC;

-- name: AddArticleTagPivot :exec
INSERT IGNORE INTO article_tag_pivots (article_id, tag_id, created_at)
VALUES (?, ?, ?);

-- name: DeleteArticleTagPivots :exec
DELETE FROM article_tag_pivots
WHERE article_id = ?;
