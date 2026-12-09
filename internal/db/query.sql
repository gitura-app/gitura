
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
