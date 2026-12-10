-- pr_state stores per-PR app-managed state (not user-editable).
CREATE TABLE IF NOT EXISTS pr_state (
    owner      TEXT    NOT NULL,
    repo       TEXT    NOT NULL,
    number     INTEGER NOT NULL,
    local_path TEXT    NOT NULL DEFAULT '',
    PRIMARY KEY (owner, repo, number)
);

-- submodule_file_viewed stores viewed marks on files inside a PR's submodule bumps that no submodule PR
-- can hold; a mark lasts while the file's change matches fingerprint. submodule is the repo listing path,
-- since one path can be in two (a directory turned into a nested submodule); pointer tells a nested
-- submodule's pointer row from a regular file at its path.
CREATE TABLE IF NOT EXISTS submodule_file_viewed (
    owner       TEXT    NOT NULL,
    repo        TEXT    NOT NULL,
    number      INTEGER NOT NULL,
    submodule   TEXT    NOT NULL,
    path        TEXT    NOT NULL,
    pointer     BOOLEAN NOT NULL DEFAULT 0,
    fingerprint TEXT    NOT NULL,
    PRIMARY KEY (owner, repo, number, submodule, path, pointer)
);

-- guide_review is a guided review an agent started or the user loaded from a tour.json file.
CREATE TABLE IF NOT EXISTS guide_review (
    id         TEXT    NOT NULL PRIMARY KEY,
    title      TEXT    NOT NULL,
    intro_md   TEXT    NOT NULL DEFAULT '',
    outro_md   TEXT    NOT NULL DEFAULT '',
    status     TEXT    NOT NULL DEFAULT 'open',
    agent      BOOLEAN NOT NULL DEFAULT 0,
    -- imported marks a review loaded from a tour.json file, whose local paths someone else chose.
    imported   BOOLEAN NOT NULL DEFAULT 0,
    created_at TEXT    NOT NULL,
    updated_at TEXT    NOT NULL
);

-- guide_stop holds a review's stops in order; spec is the stop as the tour gave it, as JSON.
CREATE TABLE IF NOT EXISTS guide_stop (
    review_id TEXT    NOT NULL REFERENCES guide_review (id) ON DELETE CASCADE,
    id        TEXT    NOT NULL,
    position  INTEGER NOT NULL,
    spec      TEXT    NOT NULL,
    verdict   TEXT    NOT NULL DEFAULT '',
    comment   TEXT    NOT NULL DEFAULT '',
    -- reviewed_sha is the PR head the reviewer saw when recording the verdict; '' when unknown.
    reviewed_sha TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (review_id, id)
);

-- guide_event is a review's ordered log of what the reviewer and agent did; agents wait on new rows.
CREATE TABLE IF NOT EXISTS guide_event (
    seq        INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    review_id  TEXT    NOT NULL REFERENCES guide_review (id) ON DELETE CASCADE,
    stop_id    TEXT    NOT NULL DEFAULT '',
    kind       TEXT    NOT NULL,
    data       TEXT    NOT NULL DEFAULT '{}',
    created_at TEXT    NOT NULL
);
CREATE INDEX IF NOT EXISTS guide_event_review ON guide_event (review_id, seq);

-- guide_post claims a review's post to one PR (pr is its lowercased owner/repo#N), across windows and
-- restarts: token identifies the claim's holder, state is sending, uncertain (a send failed; a lookup
-- checks it), unknown (an attempt got no answer to go by, so it may have posted unseen; until a post is confirmed) or posted, and
-- attempts the JSON list of requests sent, so a retry can look for an earlier one first.
CREATE TABLE IF NOT EXISTS guide_post (
    review_id  TEXT NOT NULL REFERENCES guide_review (id) ON DELETE CASCADE,
    pr         TEXT NOT NULL,
    token      TEXT NOT NULL DEFAULT '',
    state      TEXT NOT NULL,
    attempts   TEXT NOT NULL DEFAULT '[]',
    url        TEXT NOT NULL DEFAULT '',
    updated_at TEXT NOT NULL,
    PRIMARY KEY (review_id, pr)
);

-- grill_session is a design grill an agent started: it asks the user design questions and writes a design doc.
-- axes, terms and staged are JSON lists; visual is the drawn visual's JSON metadata, '' before the first draw.
-- handled_seq is the last send the agent acknowledged; listen_until is when its current wait lapses.
-- updated_at changes on edits only; touched_at on every write, an agent's listening too, for other windows to poll.
CREATE TABLE IF NOT EXISTS grill_session (
    id           TEXT    NOT NULL PRIMARY KEY,
    topic        TEXT    NOT NULL,
    intent       TEXT    NOT NULL DEFAULT '',
    doc          TEXT    NOT NULL,
    project      TEXT    NOT NULL,
    status       TEXT    NOT NULL DEFAULT 'open',
    note         TEXT    NOT NULL DEFAULT '',
    use_subagent BOOLEAN NOT NULL DEFAULT 1,
    axes         TEXT    NOT NULL DEFAULT '[]',
    terms        TEXT    NOT NULL DEFAULT '[]',
    staged       TEXT    NOT NULL DEFAULT '[]',
    visual       TEXT    NOT NULL DEFAULT '',
    visual_html  TEXT    NOT NULL DEFAULT '',
    handled_seq  INTEGER NOT NULL DEFAULT 0,
    listen_until TEXT    NOT NULL DEFAULT '',
    created_at   TEXT    NOT NULL,
    updated_at   TEXT    NOT NULL,
    touched_at   TEXT    NOT NULL DEFAULT ''
);

-- grill_question holds a grill's questions in the order they were asked; spec is the question as the agent
-- wrote it, answer and explore are JSON or ''.
CREATE TABLE IF NOT EXISTS grill_question (
    session_id TEXT    NOT NULL REFERENCES grill_session (id) ON DELETE CASCADE,
    id         TEXT    NOT NULL,
    position   INTEGER NOT NULL,
    spec       TEXT    NOT NULL,
    status     TEXT    NOT NULL DEFAULT 'open',
    answer     TEXT    NOT NULL DEFAULT '',
    updated    BOOLEAN NOT NULL DEFAULT 0,
    explore    TEXT    NOT NULL DEFAULT '',
    exploring  BOOLEAN NOT NULL DEFAULT 0,
    PRIMARY KEY (session_id, id)
);

-- grill_event is a grill's ordered log: the user's sends, which agents wait on, and discussion messages, whose
-- thread is a question id or 'visual'.
CREATE TABLE IF NOT EXISTS grill_event (
    seq        INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    session_id TEXT    NOT NULL REFERENCES grill_session (id) ON DELETE CASCADE,
    thread     TEXT    NOT NULL DEFAULT '',
    kind       TEXT    NOT NULL,
    data       TEXT    NOT NULL DEFAULT '{}',
    created_at TEXT    NOT NULL
);
CREATE INDEX IF NOT EXISTS grill_event_session ON grill_event (session_id, seq);

-- inbox_item is a decision an agent or script asks the user for. links and actions are JSON lists; reply_command is
-- JSON {argv, cwd} or ''. done_on_response skips actioned: the item is done once a response reaches the agent.
-- key, when set, names the item across re-posts: at most one item per key is not done.
CREATE TABLE IF NOT EXISTS inbox_item (
    id            TEXT    NOT NULL PRIMARY KEY,
    key           TEXT    NOT NULL DEFAULT '',
    source        TEXT    NOT NULL,
    title         TEXT    NOT NULL,
    summary       TEXT    NOT NULL DEFAULT '',
    body_md       TEXT    NOT NULL DEFAULT '',
    links         TEXT    NOT NULL DEFAULT '[]',
    actions       TEXT    NOT NULL DEFAULT '[]',
    allow_reply   BOOLEAN NOT NULL DEFAULT 1,
    reply_command TEXT    NOT NULL DEFAULT '',
    done_on_response BOOLEAN NOT NULL DEFAULT 0,
    status        TEXT    NOT NULL DEFAULT 'open',
    created_at    TEXT    NOT NULL,
    updated_at    TEXT    NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS inbox_item_live_key ON inbox_item (key) WHERE key != '' AND status != 'done';

-- inbox_event is the inbox's ordered log across items: posts, the user's responses, reply command results and
-- status changes. Agents wait on it.
CREATE TABLE IF NOT EXISTS inbox_event (
    seq        INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    item_id    TEXT    NOT NULL REFERENCES inbox_item (id) ON DELETE CASCADE,
    kind       TEXT    NOT NULL,
    data       TEXT    NOT NULL DEFAULT '{}',
    created_at TEXT    NOT NULL
);
CREATE INDEX IF NOT EXISTS inbox_event_item ON inbox_event (item_id, seq);
