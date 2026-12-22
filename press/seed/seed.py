"""Seed (or reset) the public sample repo the demo videos are recorded on.

    python3 press/seed/seed.py [--repo trailhead] [--bot-comments] [--local [/tmp/trailhead]]

Your `gh` login opens the PRs and plays the teammate; the demo account (signed in to `just demo-server`) is the
reviewer. Its token is decrypted from the demo server's database, so sign in to the demo server first.
A re-run closes the open PRs, force-pushes every branch back to its starting state and opens them again.
It also creates and pushes `<repo>-ui`, the UI kit trailhead vendors as a submodule at vendor/ui.
"""
import argparse, json, os, shutil, sqlite3, subprocess, sys, tempfile
from pathlib import Path

sys.path.insert(0, str(Path(__file__).parent))
from project import BASE, LOCAL_EDITS, PRS, UI_COMMITS, Gitlink  # noqa: E402

DEMO_LOGIN = 'gitura-dev'


def demo_token():
    home = Path(os.environ.get('GITURA_DEMO_HOME', Path.home() / '.local/share/gitura-demo'))
    db = home / 'demo.sqlite'
    row = sqlite3.connect(db).execute('SELECT github_token FROM users WHERE login = ?', (DEMO_LOGIN,)).fetchone() if db.exists() else None
    if not row or not row[0]:
        sys.exit(f'start `just demo-server` and sign in as {DEMO_LOGIN} first')
    out = subprocess.run(['go', 'run', './press/seed/demotoken'], input=row[0], capture_output=True, text=True,
                         cwd=Path(__file__).resolve().parents[2], env={**os.environ, 'APP_KEY': (home / 'app.key').read_text().strip()})
    if out.returncode:
        sys.exit(out.stderr.strip())
    return out.stdout


def api(token, method, path, body=None, ok404=False):
    args = ['gh', 'api', '-X', method, path, '-H', 'Accept: application/vnd.github+json']
    if body is not None:
        args += ['--input', '-']
    r = subprocess.run(args, input=json.dumps(body) if body is not None else None, capture_output=True, text=True,
                       env={**os.environ, 'GH_TOKEN': token})
    if r.returncode:
        if ok404 and 'HTTP 404' in r.stderr:
            return None
        sys.exit(f'{method} {path} failed: {r.stderr.strip()}')
    return json.loads(r.stdout) if r.stdout.strip() else None


def graphql(token, query, **vars):
    return api(token, 'POST', 'graphql', {'query': query, 'variables': vars})


def line_of(content, needle):
    for i, l in enumerate(content.splitlines(), 1):
        if needle in l:
            return i
    sys.exit(f'line not found: {needle}')


def noreply(token):
    u = api(token, 'GET', 'user')
    return u['login'], f"{u['id']}+{u['login']}@users.noreply.github.com"


class Repo:
    """A scratch git repository whose commits are authored by `who` at a fixed date, so a re-run makes the same SHAs."""

    def __init__(self, gitlinks=()):
        self.dir = Path(tempfile.mkdtemp())
        self.gitlinks = list(gitlinks)
        self.git('init', '-b', 'main')

    def git(self, *a, who=None):
        env = {**os.environ, 'GIT_AUTHOR_DATE': '2026-11-02T10:00:00Z', 'GIT_COMMITTER_DATE': '2026-11-02T10:00:00Z'}
        if who:
            env |= {'GIT_AUTHOR_NAME': who[0], 'GIT_AUTHOR_EMAIL': who[1], 'GIT_COMMITTER_NAME': who[0], 'GIT_COMMITTER_EMAIL': who[1]}
        return subprocess.run(['git', '-c', 'commit.gpgsign=false', *a], cwd=self.dir, env=env, check=True,
                              capture_output=True, text=True).stdout.strip()

    def commit(self, files, message, who, subs=()):
        links = {}
        for path, content in files.items():
            p = self.dir / path
            if content is None:
                p.unlink()
            elif isinstance(content, Gitlink):
                # An empty directory is an unpopulated submodule; without it `add -A` would stage the gitlink's removal.
                p.mkdir(parents=True, exist_ok=True)
                links[path] = subs[content.commit]
            else:
                p.parent.mkdir(parents=True, exist_ok=True)
                p.write_text(content)
        self.git('add', '-A')
        for path, sha in links.items():
            self.git('update-index', '--add', '--cacheinfo', f'160000,{sha},{path}')
        self.git('commit', '-m', message, who=who)
        return self.git('rev-parse', 'HEAD')


def push_ui_repo(url, owner_id):
    """Pushes the UI kit's commits to main and returns their SHAs."""
    ui = Repo()
    shas = [ui.commit(files, msg, owner_id) for msg, files in UI_COMMITS]
    ui.git('push', '--force', url, 'main')
    return shas


def build_branches(repo_url, ui_url, owner_id, demo_id, subs):
    r = Repo()
    base = {k: v.replace('UI_URL', ui_url) if isinstance(v, str) else v for k, v in BASE.items()}
    r.commit(base, 'Initial trip planner', owner_id, subs)
    for pr in PRS:
        r.git('checkout', '-B', pr['branch'], pr['base'])
        r.commit(pr['files'], pr['title'], demo_id if pr['author'] == 'demo' else owner_id, subs)
    r.git('push', '--force', repo_url, 'main', *[p['branch'] for p in PRS])
    return r


def push_followups(r, repo_url, owner_id, demo_id):
    """Second commits, pushed after the seeded reviews so comments on the lines they change go outdated."""
    for pr in PRS:
        if 'followup' in pr:
            msg, files = pr['followup']
            r.git('checkout', pr['branch'])
            r.commit(files, msg, demo_id if pr['author'] == 'demo' else owner_id)
            r.git('push', repo_url, pr['branch'])


def ensure_repo(owner_tok, demo_tok, owner, name, description, in_org):
    repo = f'{owner}/{name}'
    if not api(owner_tok, 'GET', f'repos/{repo}', ok404=True):
        api(owner_tok, 'POST', f'orgs/{owner}/repos' if in_org else 'user/repos',
            {'name': name, 'description': description, 'has_wiki': False})
        print(f'created {repo}')
    # In the org the demo account gets access as an org admin; a personal repo needs it as a collaborator.
    if not in_org:
        api(owner_tok, 'PUT', f'repos/{repo}/collaborators/{DEMO_LOGIN}', {'permission': 'push'})
        for inv in api(demo_tok, 'GET', 'user/repository_invitations'):
            if inv['repository']['full_name'] == repo:
                api(demo_tok, 'PATCH', f"user/repository_invitations/{inv['id']}")


def clone_local(repo, path, review_branch):
    """A clone of the repo at `path` with uncommitted edits for a local review, plus a worktree on
    `review_branch` next to it, which gitura runs commands in for that PR."""
    wt = Path(f'{path}-{review_branch.split("/")[-1]}')
    for d in (path, wt):
        shutil.rmtree(d, ignore_errors=True)
    subprocess.run(['git', 'clone', '-q', f'https://github.com/{repo}.git', str(path)], check=True)
    subprocess.run(['git', '-C', str(path), 'worktree', 'add', '-q', str(wt), review_branch], check=True)
    for f, content in LOCAL_EDITS.items():
        (path / f).write_text(content)
    print(f'local clone: {path} (worktree {wt})')


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument('--owner', default='gitura-app', help='org (or your own login) that owns the repo')
    ap.add_argument('--repo', default='trailhead')
    ap.add_argument('--bot-comments', action='store_true', help="have github-actions[bot] post a coverage comment on each PR")
    ap.add_argument('--local', metavar='PATH', nargs='?', const='/tmp/trailhead',
                    help='also clone the repo to PATH (default /tmp/trailhead) with uncommitted edits, for a local review')
    a = ap.parse_args()

    owner_tok = subprocess.run(['gh', 'auth', 'token'], capture_output=True, text=True, check=True).stdout.strip()
    demo_tok = demo_token()
    owner_id, demo_id = noreply(owner_tok), noreply(demo_tok)
    if demo_id[0] != DEMO_LOGIN:
        sys.exit(f'demo server is signed in as {demo_id[0]}, expected {DEMO_LOGIN}')
    repo, in_org = f'{a.owner}/{a.repo}', a.owner != owner_id[0]

    ensure_repo(owner_tok, demo_tok, a.owner, a.repo, 'Sample project for gitura demos', in_org)
    ensure_repo(owner_tok, demo_tok, a.owner, f'{a.repo}-ui', 'Sample UI kit for gitura demos, vendored by trailhead', in_org)
    ui_url = f'https://github.com/{repo}-ui.git'
    subs = push_ui_repo(ui_url, owner_id)

    for pr in api(owner_tok, 'GET', f'repos/{repo}/pulls?state=open&per_page=100'):
        api(owner_tok, 'PATCH', f"repos/{repo}/pulls/{pr['number']}", {'state': 'closed'})

    built = build_branches(f'https://github.com/{repo}.git', ui_url, owner_id, demo_id, subs)

    nums = {}
    for i, pr in enumerate(PRS):
        tok = demo_tok if pr['author'] == 'demo' else owner_tok
        body = pr['body'].replace('#STACK1', f"#{nums.get(PRS[1]['branch'], '')}").replace('#STACK2', f"#{nums.get(PRS[2]['branch'], '')}")
        created = api(tok, 'POST', f'repos/{repo}/pulls', {'title': pr['title'], 'head': pr['branch'], 'base': pr['base'], 'body': body})
        n = nums[pr['branch']] = created['number']
        # PR and push events never start Actions runs in this repo (cause unknown); manual dispatches do.
        if a.bot_comments:
            api(owner_tok, 'POST', f'repos/{repo}/actions/workflows/coverage.yml/dispatches',
                {'ref': 'main', 'inputs': {'pr': str(n), 'sha': created['head']['sha']}})
        if pr['author'] == 'owner':
            api(owner_tok, 'POST', f'repos/{repo}/pulls/{n}/requested_reviewers', {'reviewers': [DEMO_LOGIN]})
        print(f"#{n} {pr['title']}")

    seed_rate_limit_review(repo, nums['feat/rate-limit'], owner_tok, demo_tok)
    seed_units_review(repo, nums['feat/distance-units'], owner_tok)
    push_followups(built, f'https://github.com/{repo}.git', owner_id, demo_id)
    if a.local:
        clone_local(repo, Path(a.local), 'feat/rate-limit')
    print(f'done: https://github.com/{repo}/pulls')


def seed_rate_limit_review(repo, n, owner_tok, demo_tok):
    """An earlier round: the demo account asked for changes, one thread is answered and resolved, one is still open."""
    src = PRS[0]['files']['src/middleware/rateLimit.ts']
    path = 'src/middleware/rateLimit.ts'
    review = api(demo_tok, 'POST', f'repos/{repo}/pulls/{n}/reviews', {
        'event': 'REQUEST_CHANGES',
        'body': 'Nice and small. Two things before this ships.',
        'comments': [
            {'path': path, 'line': line_of(src, 'const buckets = new Map'), 'side': 'RIGHT',
             'body': 'This map gets one entry per client IP and never shrinks. Can we drop buckets that have been full for a while?'},
            {'path': path, 'line': line_of(src, 'req.socket.remoteAddress'), 'side': 'RIGHT',
             'body': "Behind the load balancer every request comes from its address, so all users would share one bucket. Should this read `x-forwarded-for`?"},
        ],
    })
    comments = api(demo_tok, 'GET', f"repos/{repo}/pulls/{n}/reviews/{review['id']}/comments")
    first, second = (c['id'] for c in sorted(comments, key=lambda c: c['position']))
    api(owner_tok, 'POST', f'repos/{repo}/pulls/{n}/comments/{first}/replies', {'body': 'Good catch. Full buckets are now swept every five minutes.'})
    api(owner_tok, 'POST', f'repos/{repo}/pulls/{n}/comments/{second}/replies', {'body': "Only if we trust the proxy, otherwise anyone can spoof it. Want a `TRUSTED_PROXIES` setting?"})

    owner, name = repo.split('/')
    threads = graphql(owner_tok, '''query($o:String!,$r:String!,$n:Int!){repository(owner:$o,name:$r){pullRequest(number:$n){
        reviewThreads(first:10){nodes{id comments(first:1){nodes{databaseId}}}}}}}''', o=owner, r=name, n=n)
    for t in threads['data']['repository']['pullRequest']['reviewThreads']['nodes']:
        if t['comments']['nodes'][0]['databaseId'] == first:
            graphql(owner_tok, 'mutation($id:ID!){resolveReviewThread(input:{threadId:$id}){thread{id}}}', id=t['id'])
    api(owner_tok, 'POST', f'repos/{repo}/pulls/{n}/requested_reviewers', {'reviewers': [DEMO_LOGIN]})


def seed_units_review(repo, n, owner_tok):
    """The teammate reviews the demo account's own PR: a suggestion to commit and a question to answer."""
    src = PRS[5]['files']['src/lib/geo.ts']
    path = 'src/lib/geo.ts'
    api(owner_tok, 'POST', f'repos/{repo}/pulls/{n}/reviews', {
        'event': 'COMMENT',
        'body': 'Looks good. One nit and two questions.',
        'comments': [
            {'path': path, 'line': line_of(src, 'const KM_PER_MI'), 'side': 'RIGHT',
             'body': 'Use the exact factor, so long trips do not drift:\n\n```suggestion\nconst KM_PER_MI = 1.609344\n```'},
            {'path': path, 'line': line_of(src, 'export const formatKm'), 'side': 'RIGHT',
             'body': '`TripCard` still calls `formatKm`. Should it switch to `formatDistance` in this PR?'},
            # The follow-up commit rewrites this line, so this thread shows as outdated.
            {'path': path, 'line': line_of(src, 'value.toFixed(1)'), 'side': 'RIGHT',
             'body': 'One decimal turns a 40 m stage into `0.0 mi`. Can callers pick the precision?'},
        ],
    })


if __name__ == '__main__':
    main()
