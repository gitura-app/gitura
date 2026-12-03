-- name: GetPRState :one
SELECT owner, repo, number, local_path
FROM pr_state
WHERE owner = ? AND repo = ? AND number = ?;

-- name: GetRepoLocalPath :one
SELECT local_path
FROM pr_state
WHERE owner = ? AND repo = ? AND local_path != ''
ORDER BY rowid DESC
LIMIT 1;

-- name: UpsertPRLocalPath :exec
INSERT INTO pr_state (owner, repo, number, local_path)
VALUES (?, ?, ?, ?)
ON CONFLICT (owner, repo, number) DO UPDATE SET local_path = excluded.local_path;

-- name: ListSubmoduleViewed :many
SELECT submodule, path, pointer, fingerprint
FROM submodule_file_viewed
WHERE owner = ? AND repo = ? AND number = ?;

-- name: UpsertSubmoduleViewed :exec
INSERT INTO submodule_file_viewed (owner, repo, number, submodule, path, pointer, fingerprint)
VALUES (?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (owner, repo, number, submodule, path, pointer) DO UPDATE SET fingerprint = excluded.fingerprint;

-- name: DeleteSubmoduleViewed :exec
DELETE FROM submodule_file_viewed
WHERE owner = ? AND repo = ? AND number = ? AND submodule = ? AND path = ? AND pointer = ?;

-- name: InsertGuideReview :exec
INSERT INTO guide_review (id, title, intro_md, outro_md, agent, imported, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?);

-- name: GetGuideReview :one
SELECT id, title, intro_md, outro_md, status, agent, imported, created_at, updated_at
FROM guide_review
WHERE id = ?;

-- name: ListGuideReviews :many
SELECT r.id, r.title, r.status, r.agent, r.updated_at,
       COUNT(s.id) AS stops,
       COUNT(CASE WHEN s.verdict != '' THEN 1 END) AS decided
FROM guide_review r
LEFT JOIN guide_stop s ON s.review_id = r.id
GROUP BY r.id
ORDER BY r.updated_at DESC;

-- name: SetGuideReviewStatus :exec
UPDATE guide_review SET status = ?, updated_at = ? WHERE id = ?;

-- name: SetGuideReviewAgent :exec
UPDATE guide_review SET agent = 1, updated_at = ? WHERE id = ?;

-- name: TouchGuideReview :exec
UPDATE guide_review SET updated_at = ? WHERE id = ?;

-- name: DeleteGuideReview :exec
DELETE FROM guide_review WHERE id = ?;

-- name: InsertGuideStop :exec
INSERT INTO guide_stop (review_id, id, position, spec, verdict, comment)
VALUES (?, ?, ?, ?, ?, ?);

-- name: ListGuideStops :many
SELECT id, position, spec, verdict, comment, reviewed_sha
FROM guide_stop
WHERE review_id = ?
ORDER BY position;

-- name: SetGuideStopPosition :exec
UPDATE guide_stop SET position = ? WHERE review_id = ? AND id = ?;

-- name: SetGuideStopVerdict :execrows
UPDATE guide_stop SET verdict = ?, comment = ?, reviewed_sha = ? WHERE review_id = ? AND id = ?;

-- name: InsertGuideEvent :one
INSERT INTO guide_event (review_id, stop_id, kind, data, created_at)
VALUES (?, ?, ?, ?, ?)
RETURNING seq;

-- name: ListGuideEvents :many
SELECT seq, stop_id, kind, data, created_at
FROM guide_event
WHERE review_id = ? AND seq > ?
ORDER BY seq;

-- name: ListGuideChangesAfter :many
SELECT review_id, CAST(MAX(seq) AS INTEGER) AS seq
FROM guide_event
WHERE seq > ?
GROUP BY review_id;

-- name: GuideReviewFingerprint :one
SELECT CAST(COALESCE((SELECT group_concat(id) FROM (SELECT id FROM guide_review ORDER BY id)), '') AS TEXT) AS ids,
       CAST(COALESCE(MAX(updated_at), '') AS TEXT) AS updated
FROM guide_review;

-- name: ListGuideReviewsUpdatedAfter :many
SELECT id FROM guide_review WHERE updated_at > ?;

-- name: GetGuidePost :one
SELECT token, state, attempts, url, updated_at
FROM guide_post
WHERE review_id = ? AND pr = ?;

-- name: SaveGuidePost :exec
INSERT INTO guide_post (review_id, pr, token, state, attempts, url, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (review_id, pr) DO UPDATE SET
    token = excluded.token, state = excluded.state, attempts = excluded.attempts, url = excluded.url, updated_at = excluded.updated_at;
