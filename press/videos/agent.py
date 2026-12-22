#!/usr/bin/env python3
"""Deterministic stand-in for the agent in the demo's grill and inbox beats: agent.py grill|inbox|reset"""
import json
import os
import subprocess
import sys
import time

DEMO = os.environ.get("GITURA_DEMO_HOME", os.path.expanduser("~/.local/share/gitura-demo"))
SERVER = "http://localhost:9311"  # not $GITURA_SERVER: that names the real server the CLI posts to
PROJECT = os.path.join(DEMO, "trailhead")  # start_grill needs an absolute path; the doc is written here
TOPIC, KEY, SOURCE = "Offline trip sync", "ship-offline-stack", "Claude Code"
IDLE = 30 * 60
SETTLED = "That settles it. Ready to write the design doc."


def log(*a):
    print("agent:", *a, file=sys.stderr, flush=True)


class MCP:
    def __init__(self):
        self.p = subprocess.Popen([os.path.join(DEMO, "gitura-server"), "mcp", "--server", SERVER],
                                  stdin=subprocess.PIPE, stdout=subprocess.PIPE, text=True)
        self.n = 0
        self.rpc("initialize", {"protocolVersion": "2025-06-18", "capabilities": {},
                                "clientInfo": {"name": "press-agent", "version": "1"}})
        self.send({"jsonrpc": "2.0", "method": "notifications/initialized"})

    def send(self, msg):
        self.p.stdin.write(json.dumps(msg) + "\n")
        self.p.stdin.flush()

    def rpc(self, method, params):
        self.n += 1
        self.send({"jsonrpc": "2.0", "id": self.n, "method": method, "params": params})
        for line in self.p.stdout:
            m = json.loads(line)
            if m.get("id") != self.n:
                continue
            if "error" in m:
                raise SystemExit(f"agent: {method}: {m['error']}")
            return m["result"]
        raise SystemExit("agent: the MCP bridge exited")

    def call(self, tool, **args):
        r = self.rpc("tools/call", {"name": tool, "arguments": args})
        if r.get("isError"):
            raise SystemExit(f"agent: {tool}: {r['content'][0]['text']}")
        return r.get("structuredContent", {})


AXES = [{"key": "ux", "name": "UX"}, {"key": "battery", "name": "Battery"}, {"key": "complexity", "name": "Complexity"}]
# id, title, body, rec why, options: (text, detail, ux, battery, complexity, pro, con); option A is the recommendation.
QUESTIONS = [
    ("q1", "When should cached trips refresh?",
     "Hikers open trailhead with spotty signal. When we refresh decides how stale a trip can look and what it costs the battery.",
     "Fresh trips without asking the user, at the cost of a sync burst on reconnect; battery is its weakest axis, and only mixed.",
     [("On reconnect, in the background", "Sync quietly as soon as the phone is back online.", "good", "mixed", "mixed",
       "Trips are fresh before the user looks.", "A burst of traffic on every reconnect."),
      ("Only on pull to refresh", "Nothing syncs until the user asks.", "poor", "good", "good",
       "Simplest, and no surprise data use.", "Users see stale trips without knowing it."),
      ("On a fixed timer", "Sync every 15 minutes while online.", "mixed", "poor", "mixed",
       "Predictable load on the server.", "Wakes the radio even when nothing changed.")]),
    ("q2", "What wins when a trip changed on both sides?",
     "A trip edited offline can also change on the server, e.g. a shared trip. The rule decides whether anyone can lose an edit.",
     "No edit is ever lost and the server stays the source of truth; the cost is complexity, keeping and showing the local copy.",
     [("The server, keeping a local copy", "Take the server's trip and keep the local edit beside it.", "good", "good", "mixed",
       "Nothing is lost, and the server stays the truth.", "One more state to show in the UI."),
      ("The last write", "Whichever edit is newest replaces the other.", "mixed", "good", "good",
       "No extra UI at all.", "Silently drops the older edit."),
      ("Ask the user", "Show both versions and let the user pick.", "mixed", "good", "poor",
       "The user decides every time.", "A dialog on a trail, with one bar of signal.")]),
    ("q3", "How long do we keep cached trips?",
     "Cached trips hold maps and photos, so they add up. Eviction decides what is still there when the signal drops.",
     "Keeps what hikers still use and frees the rest; a trip unopened for a month must download again, its weakest point.",
     [("30 days since last opened", "Evict a trip a month after it was last opened.", "good", "good", "good",
       "Trips in use stay; old ones go.", "A forgotten trip needs a download again."),
      ("Until storage runs low", "Keep everything until the phone needs the space.", "mixed", "good", "mixed",
       "Most trips stay available offline.", "Eviction hits at the worst moment."),
      ("Forever", "Never evict; the user deletes trips by hand.", "mixed", "good", "good",
       "Nothing disappears unexpectedly.", "Storage grows without bound.")]),
]


def specs():
    out = []
    for qid, title, body, why, opts in QUESTIONS:
        out.append({"id": qid, "round": 1, "title": title, "body": body, "level": "check",
                    "level_reason": "high stakes, clear answer", "rec": {"option": "A", "why": why},
                    "options": [{"key": "ABC"[i], "text": o[0], "detail": o[1],
                                 "ratings": {"ux": o[2], "battery": o[3], "complexity": o[4]}}
                                for i, o in enumerate(opts)]})
    return out


def explore():
    return [{"question_id": qid, "rows": [{"option": "ABC"[i], "pros": [o[5]], "cons": [o[6]]} for i, o in enumerate(opts)]}
            for qid, _, _, _, opts in QUESTIONS]


def chosen(q):
    a = q.get("answer") or {"kind": "accept"}
    if a["kind"] == "text":
        return a["text"]
    key = q["rec"]["option"] if a["kind"] == "accept" else a["option"]
    return next(o["text"] for o in q["options"] if o["key"] == key)


def write_doc(g):
    picks = {q["id"]: chosen(q) for q in g["questions"]}
    doc = f"""# Offline trip sync

trailhead keeps cached trips fresh after the phone reconnects, without losing an edit or filling the phone.

## Why

{g['intent']}.

## Decisions

- **Refresh:** {picks['q1']}.
- **Conflicts:** {picks['q2']}.
- **Retention:** {picks['q3']}.

## Risks

- A reconnect burst on a weak signal; sync trips one at a time and back off.
- A local copy kept after a conflict needs a clear place in the trip view.
"""
    path = os.path.join(g["project"], g["doc"])
    os.makedirs(os.path.dirname(path), exist_ok=True)
    with open(path, "w") as f:
        f.write(doc)
    log("wrote", path)


def grill(m):
    os.makedirs(PROJECT, exist_ok=True)
    s = m.call("start_grill", topic=TOPIC, intent="Decide how trailhead keeps cached trips fresh after reconnecting",
               project=PROJECT, doc="docs/offline-trip-sync.md", axes=AXES, questions=specs())
    gid, seq = s["grill_id"], s["last_seq"]
    log(f"started grill {gid} with {s['questions']} questions")
    m.call("update_grill", grill_id=gid, explore=explore())
    log("wrote pros and cons; waiting for sends")
    deadline = time.time() + IDLE
    while time.time() < deadline:
        w = m.call("wait_for_grill_events", grill_id=gid, after_seq=seq, timeout_seconds=60)
        if w["status"] == "finished":
            log("grill finished elsewhere; exiting")
            return
        if not w["sends"]:
            continue
        seq, deadline = w["last_seq"], time.time() + IDLE
        actions = [a for s in w["sends"] for a in s["actions"]]
        log("send", seq, ", ".join(a["type"] + (" " + a["question_id"] if a.get("question_id") else "") for a in actions))
        if any(a["type"] == "finish" for a in actions):
            write_doc(m.call("get_grill", grill_id=gid))
            log("finished:", m.call("finish_grill", grill_id=gid)["doc"])
            return
        m.call("update_grill", grill_id=gid, settled=True, note=SETTLED, after_seq=seq)
        log("replied: settled")
    log("idle for 30 minutes; exiting")


def inbox(m):
    p = m.call("post_inbox_item", source=SOURCE, key=KEY, title="Ship the offline trips stack?",
               summary="All three PRs pass CI. The cache PR still has one open thread.",
               body_md="The offline trips stack is ready:\n\n- Extract a TripStore interface\n"
                       "- Cache trips for offline use (one open thread)\n"
                       "- Refresh cached trips on reconnect\n\nCI passes on all three. "
                       "Merging lands them in order, each onto the one before.",
               actions=[{"id": "merge", "label": "Merge all three", "style": "primary",
                         "message": "Merge the three in order."},
                        {"id": "wait", "label": "Wait for review", "message": "Leave the stack open until the cache PR's thread is resolved."}],
               allow_reply=True)
    item, seq = p["id"], p["last_seq"]
    log(f"posted inbox item {item}; waiting for a response")
    deadline = time.time() + IDLE
    while time.time() < deadline:
        w = m.call("wait_for_inbox_events", after_seq=seq, item_id=item, timeout_seconds=60)
        seq = w["last_seq"]
        for e in w["events"]:
            log("event", e["kind"], e.get("action_label", ""), e.get("text", ""))
            if e["kind"] in ("dismissed", "closed"):
                return
            if e["kind"] == "response":
                time.sleep(3)  # leave "Sent to the agent" on screen before the item moves to done
                note = {"merge": "Merging the three in order.", "wait": "Leaving the stack open for review."}.get(e.get("action_id"), "Got your reply.")
                m.call("close_inbox_item", id=item, note=note)
                log("closed", item)
                return
    log("idle for 30 minutes; exiting")


def reset(m):
    for it in m.call("list_inbox_items", source=SOURCE)["items"]:
        if it.get("key") == KEY and it["status"] != "done":
            m.call("close_inbox_item", id=it["id"], note="Reset for the next take.")
            log("closed inbox item", it["id"])
    left = [g for g in m.call("list_grills")["grills"] if g["topic"] == TOPIC]
    for g in left:
        if g["status"] == "open":
            m.call("finish_grill", grill_id=g["id"])
            log("finished grill", g["id"])
    if left:
        log(f"MCP can't delete grills: delete {len(left)} '{TOPIC}' grill(s) in the UI:", *(g["id"] for g in left))


if __name__ == "__main__":
    cmds = {"grill": grill, "inbox": inbox, "reset": reset}
    if len(sys.argv) != 2 or sys.argv[1] not in cmds:
        raise SystemExit("usage: agent.py grill|inbox|reset")
    cmds[sys.argv[1]](MCP())
