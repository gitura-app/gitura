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

-- name: InsertGrillSession :exec
INSERT INTO grill_session (id, topic, intent, doc, project, axes, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?);

-- name: GetGrillSession :one
SELECT id, topic, intent, doc, project, status, note, use_subagent, axes, terms, staged, visual, visual_html,
       handled_seq, listen_until, created_at, updated_at, touched_at
FROM grill_session
WHERE id = ?;

-- name: ListGrillSessions :many
SELECT g.id, g.topic, g.intent, g.status, g.updated_at,
       COUNT(q.id) AS questions,
       COUNT(CASE WHEN q.status = 'answered' THEN 1 END) AS answered
FROM grill_session g
LEFT JOIN grill_question q ON q.session_id = g.id
GROUP BY g.id
ORDER BY g.updated_at DESC;

-- name: FinishGrill :exec
UPDATE grill_session
SET status = 'finished', doc = sqlc.arg(doc),
    handled_seq = MAX(handled_seq, (SELECT COALESCE(MAX(seq), 0) FROM grill_event WHERE session_id = sqlc.arg(id)))
WHERE id = sqlc.arg(id);

-- name: SetGrillNote :exec
UPDATE grill_session SET note = ? WHERE id = ?;

-- name: SetGrillTerms :exec
UPDATE grill_session SET terms = ? WHERE id = ?;

-- name: SetGrillStaged :exec
UPDATE grill_session SET staged = ? WHERE id = ?;

-- name: SetGrillUseSubagent :exec
UPDATE grill_session SET use_subagent = ? WHERE id = ?;

-- name: SetGrillVisual :exec
UPDATE grill_session SET visual = ?, visual_html = ? WHERE id = ?;

-- name: SetGrillListening :execrows
UPDATE grill_session
SET handled_seq = MAX(handled_seq, CAST(sqlc.arg(handled_seq) AS INTEGER)), listen_until = sqlc.arg(listen_until),
    touched_at = sqlc.arg(touched_at)
WHERE id = sqlc.arg(id);

-- name: SetGrillListenUntil :exec
UPDATE grill_session SET listen_until = ? WHERE id = ?;

-- name: TouchGrillSession :exec
UPDATE grill_session SET updated_at = sqlc.arg(stamp), touched_at = sqlc.arg(stamp) WHERE id = sqlc.arg(id);

-- name: DeleteGrillSession :exec
DELETE FROM grill_session WHERE id = ?;

-- name: InsertGrillQuestion :exec
INSERT INTO grill_question (session_id, id, position, spec)
VALUES (?, ?, ?, ?);

-- name: ListGrillQuestions :many
SELECT id, spec, status, answer, updated, explore, exploring
FROM grill_question
WHERE session_id = ?
ORDER BY position;

-- name: SetGrillQuestionSpec :exec
UPDATE grill_question SET spec = ?, updated = ? WHERE session_id = ? AND id = ?;

-- name: SetGrillQuestionAnswer :exec
UPDATE grill_question SET status = ?, answer = ?, updated = 0 WHERE session_id = ? AND id = ?;

-- name: SetGrillQuestionStatus :exec
UPDATE grill_question SET status = ? WHERE session_id = ? AND id = ?;

-- name: SetGrillQuestionExplore :exec
UPDATE grill_question SET explore = ?, exploring = ? WHERE session_id = ? AND id = ?;

-- name: SetGrillQuestionExploring :exec
UPDATE grill_question SET exploring = 1 WHERE session_id = ? AND id = ?;

-- name: InsertGrillEvent :one
INSERT INTO grill_event (session_id, thread, kind, data, created_at)
VALUES (?, ?, ?, ?, ?)
RETURNING seq;

-- name: ListGrillEvents :many
SELECT seq, thread, kind, data, created_at
FROM grill_event
WHERE session_id = ? AND seq > ?
ORDER BY seq;

-- name: ListGrillChangesAfter :many
SELECT session_id, CAST(MAX(seq) AS INTEGER) AS seq
FROM grill_event
WHERE seq > ?
GROUP BY session_id;

-- name: GrillSessionFingerprint :one
SELECT CAST(COALESCE((SELECT group_concat(id) FROM (SELECT id FROM grill_session ORDER BY id)), '') AS TEXT) AS ids,
       CAST(COALESCE(MAX(touched_at), '') AS TEXT) AS updated
FROM grill_session;

-- name: ListGrillSessionsTouchedAfter :many
SELECT id FROM grill_session WHERE touched_at > ?;

-- name: InsertInboxItem :exec
INSERT INTO inbox_item (id, key, source, title, summary, body_md, links, actions, allow_reply, reply_command, done_on_response, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: ReplaceInboxItem :exec
UPDATE inbox_item
SET source = ?, title = ?, summary = ?, body_md = ?, links = ?, actions = ?, allow_reply = ?, reply_command = ?, done_on_response = ?,
    status = 'open', created_at = ?, updated_at = ?
WHERE id = ?;

-- name: GetInboxItem :one
SELECT * FROM inbox_item WHERE id = ?;

-- name: GetLiveInboxItemByKey :one
SELECT * FROM inbox_item WHERE key = ? AND key != '' AND status != 'done';

-- name: GetLatestInboxItemByKey :one
SELECT * FROM inbox_item WHERE key = ? AND key != '' ORDER BY updated_at DESC LIMIT 1;

-- name: ListInboxItems :many
SELECT * FROM inbox_item ORDER BY created_at DESC;

-- name: SetInboxItemStatus :exec
UPDATE inbox_item SET status = ?, updated_at = ? WHERE id = ?;

-- name: CountOpenInboxItems :one
SELECT COUNT(*) FROM inbox_item WHERE status = 'open';

-- name: InsertInboxEvent :one
INSERT INTO inbox_event (item_id, kind, data, created_at)
VALUES (?, ?, ?, ?)
RETURNING seq;

-- name: ListInboxItemEvents :many
SELECT seq, item_id, kind, data, created_at FROM inbox_event WHERE item_id = ? ORDER BY seq;

-- name: ListInboxEventsAfter :many
SELECT seq, item_id, kind, data, created_at FROM inbox_event WHERE seq > ? ORDER BY seq;

-- name: ListInboxChangesAfter :many
SELECT item_id, CAST(MAX(seq) AS INTEGER) AS seq
FROM inbox_event
WHERE seq > ?
GROUP BY item_id;

-- name: InboxItemFingerprint :one
SELECT CAST(COALESCE((SELECT group_concat(id) FROM (SELECT id FROM inbox_item ORDER BY id)), '') AS TEXT) AS ids,
       CAST(COALESCE(MAX(updated_at), '') AS TEXT) AS updated
FROM inbox_item;

-- name: ListInboxItemsUpdatedAfter :many
SELECT id FROM inbox_item WHERE updated_at > ?;

-- name: TouchInboxItem :exec
UPDATE inbox_item SET updated_at = ? WHERE id = ?;
