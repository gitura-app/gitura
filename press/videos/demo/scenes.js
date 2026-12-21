(() => {
  const S = window.__S;
  // Narration-timed holds: keep a highlight up for at least `ms`, even when the line is shorter.
  const hold = (d, v, ms) => Promise.all([v, d.sleep(ms)]);
  // Like hold, but the zoom eases back out to land as the hold ends; t0 is when line `key` started.
  const holdOut = async (d, v, key, t0, ms) => {
    const end = Math.max(t0 + window.__voice[key] * 1000, Date.now() + ms);
    await d.sleep(Math.max(0, end - 900 - Date.now())); await d.zoom(); await v;
  };
  const must = (el, what) => el || (() => { throw new Error('not found: ' + what); })();
  const until = async (d, fn, what, ms = 45000) => { for (let i = 0; i < ms / 200; i++) { const r = fn(); if (r) return r; await d.sleep(200); } throw new Error('timed out: ' + what); };
  // Each seed run opens new PR numbers, so rows are found by title.
  const row = (title) => must([...document.querySelectorAll('[data-pr-key]')].find(r => r.querySelector('[data-pr-title]')?.textContent.trim() === title)?.querySelector('button'), 'PR row ' + title);
  const rail = (label) => must(document.querySelector(`nav[aria-label="App navigation"] button[aria-label^="${label}"]`), 'rail ' + label);
  const vis = (sel) => must([...document.querySelectorAll(sel)].find(e => e.offsetParent && !e.closest('#demo-root')), sel);
  const item = (text, root = document) => must([...root.querySelectorAll('[role=menuitem],[role=menuitemcheckbox],[role=tab]')].find(e => e.innerText.trim().startsWith(text)), text);
  // Reka tabs select on mousedown, which el.click() never sends.
  const tab = async (d, text) => { const t = item(text, d.dialog()); t.dispatchEvent(new MouseEvent('mousedown', { bubbles: true, button: 0 })); await d.click(t); };
  const toList = async (d) => { await d.click(rail('Pull requests')); await until(d, () => document.querySelector('[data-pr-key]'), 'PR list'); await d.sleep(600); };
  const openPR = async (d, title, view, ready) => {
    await d.click(row(title)); await until(d, () => document.querySelector(`nav[aria-label="App navigation"] button[aria-label^="${view}"]`), 'review page ' + title);
    await d.click(rail(view)); await d.need(ready); await d.sleep(900);
  };
  const N = 8;

  // Off camera, before the first clip: no tours, no ignored commenters, the list as the storyboard opens on it.
  S.prep = async (d) => {
    d.caption(''); d.step(''); d.unring(); d.progress(0);
    // Run before starting the take's agent: earlier takes' tours would sit next to its tour in Guided reviews.
    rail('Guided reviews').click(); await d.sleep(1500);
    for (const b of [...document.querySelectorAll('button[aria-label^="Delete "]')]) { b.click(); await d.sleep(600); }
    document.querySelector('[aria-label^="Account menu"]').click(); await d.sleep(600); item('Settings').click(); await d.sleep(1200);
    const t = item('Ignored commenters', d.dialog()); t.dispatchEvent(new MouseEvent('mousedown', { bubbles: true, button: 0 })); await d.sleep(900);
    for (const b of [...d.dialog().querySelectorAll('button[aria-label$=" from ignored commenters"]')]) { b.click(); await d.sleep(600); }
    d.btn('Close', d.dialog()).click(); await d.sleep(800);
    rail('Pull requests').click(); await d.sleep(1500);
    if (!document.querySelector('[aria-label="Include PRs I authored"]')) { rail('Pull requests').click(); await d.sleep(1500); }
    for (const l of ['Include PRs I authored', 'Include PRs assigned to me', 'Include PRs where I am a requested reviewer']) {
      const c = must(document.querySelector(`[aria-label="${l}"]`), l); if (c.getAttribute('aria-checked') !== 'true' && c.getAttribute('data-state') !== 'checked') { c.click(); await d.sleep(300); }
    }
    d.btn('List').click(); document.querySelector('[aria-label="Refresh pull request list"]').click();
    await d.sleep(4000); await d.need('Rate-limit the trips API');
  };

  // Off camera, after a seed: opens every PR the demo shows once, so its diff is cached.
  S.warm = async (d, L) => {
    for (const t of ['Rate-limit the trips API', 'Redesign the trip card', 'Show distances in miles or kilometres', 'Bump trailhead-ui for the new card styles', 'Extract a TripStore interface', 'Cache trips for offline use', 'Refresh cached trips on reconnect']) {
      if (!document.querySelector('[data-pr-key]')) { rail('Pull requests').click(); await d.need(t); }
      row(t).click(); await until(d, () => document.querySelector('nav[aria-label="App navigation"] button[aria-label^="Files changed"]'), t);
      rail('Conversation').click(); await d.sleep(1500); rail('Files changed').click(); await d.need('File 1 of'); await d.sleep(1500);
      rail('Overview').click(); await d.sleep(1200);
      document.querySelector('[aria-label="Back to pull requests"]').click(); await until(d, () => document.querySelector('[data-pr-key]'), 'list'); await d.sleep(800); L(t);
    }
  };

  S.intro = async (d) => {
    d.intro('Code review for <em>the agent era</em>', 'A desktop app for GitHub reviews',
      [['bot', 'Guided reviews'], ['terminal', 'Run commands'], ['list-tree', 'Stacks'], ['folder-git-2', 'Local changes']]);
    await d.sleep(700); await d.say('intro'); await d.sleep(400); d.hideStage(); await d.sleep(500);
  };

  // The agent writes its own notes, so this relies only on structure: stop 2, its two sections, the verdict buttons, the ask box.
  S.guide = async (d, L) => {
    d.step('Guided review', 1); d.progress(1 / N);
    await d.click(rail('Guided reviews')); await d.need('Offline trips stack'); await d.sleep(800);
    await d.click('text=Offline trips stack'); await d.need('Start with stop 1'); await d.sleep(1000);
    await d.caption('Let an agent lead the review', 'A verdict at each stop; ask why, get an answer', 'bot');
    let v = d.say('guide');
    await d.click(d.btn('Start with stop 1')); await d.sleep(1400);
    await d.key({ key: ']', altKey: true }); await d.need('2 of 3 ·'); await d.sleep(800);
    const section = (h) => must([...document.querySelectorAll('section')].find(s => s.querySelector('h3')?.innerText.trim().toLowerCase() === h), h);
    await d.ring(section('what to check'), 6);
    await d.sleep(2400);
    await d.ring(section('where to look'), 6);
    await hold(d, v, 1500); d.unring(); L('guide');
    const len = (window.__voice || {}).ask, t0 = Date.now();
    v = d.say('ask');
    await d.click('[aria-label="Verdict"] [aria-label="Request changes"]');
    await d.type(vis('textarea[aria-label="Message to the agent"]'), 'Why would a corrupt entry break the list?', 30);
    await d.sleep(Math.max(0, (len - 1.6) * 1000 - (Date.now() - t0)));
    await d.key({ key: 'Enter', ctrlKey: true }); await v; L('asked');
  };

  // Split from `guide` so the agent's thinking time can be cut between them.
  S.answer = async (d, L) => {
    const reply = () => [...document.querySelectorAll('section li')].find(li => li.firstElementChild?.innerText.trim() === 'Agent');
    await until(d, reply, 'agent answer', 20 * 60000);
    L('answered'); await d.sleep(500);
    await d.ring(reply(), 4); await d.zoom(reply(), 1.3); await d.sleep(2200); await d.zoom(); d.unring(); await d.sleep(300);
  };

  S.run = async (d, L) => {
    d.caption(''); await toList(d);
    await openPR(d, 'Rate-limit the trips API', 'Conversation', 'Thread 1 of');
    d.step('Hand off a comment', 2); d.progress(2 / N);
    await d.caption('Hand a comment to your coding agent', '<b>Run comment</b> runs Claude Code in the PR\'s checkout', 'terminal');
    const v = d.say('run');
    await d.sleep(1600);
    const runs = () => [...document.querySelectorAll('button[aria-expanded]')].filter(b => b.innerText.includes('Ask Claude Code'));
    await d.click(must(d.btn('Run comment'), 'Run comment'));
    // The panel re-mounts older runs as it opens, so the new run is the one still running.
    const mine = await until(d, () => runs().find(b => !/exit \d/.test(b.innerText)), 'new run');
    await hold(d, v, 1000); L('run');
    // claude -p prints only when it finishes; this wait is cut.
    S.lastRun = await until(d, () => mine.isConnected && /exit \d/.test(mine.innerText) && mine, 'run to finish', 180000);
    L('ran'); await d.sleep(1200);
  };

  S.runOut = async (d, L) => {
    // The caption would sit on the run panel, which is what this beat shows.
    d.caption('');
    const t0 = Date.now(), v = d.say('runOut');
    const r = must(S.lastRun?.isConnected && S.lastRun, 'the new run');
    if (r.getAttribute('aria-expanded') !== 'true') await d.click(r);
    await d.sleep(700);
    const out = must([...r.parentElement.querySelectorAll('*')].find(e => e.childElementCount === 0 && e.innerText?.trim() === 'OUTPUT'), 'OUTPUT');
    out.scrollIntoView({ block: 'start', behavior: 'smooth' }); await d.sleep(700);
    // The output box caps its height, so scroll it down to the proposed diff as a reader would.
    const pre = out.nextElementSibling;
    await d.ring(pre, 4); await Promise.all([d.zoom(pre, 1.4), d.sleep(2400)]);
    pre.scrollTo({ top: pre.scrollHeight, behavior: 'smooth' });
    await holdOut(d, v, 'runOut', t0, 6000); d.unring(); L('runOut');
  };

  S.tree = async (d, L) => {
    d.caption(''); await toList(d);
    d.step('Stacks', 3); d.progress(3 / N);
    await d.caption('Stacks, as a tree', '<b>Tree</b> nests each PR under the one it builds on', 'list-tree');
    const t0 = Date.now(), v = d.say('tree');
    await d.sleep(1700);
    await d.click(d.btn('Tree')); await d.sleep(700);
    const parent = await d.ring(row('Cache trips for offline use'), 2); await Promise.all([d.zoom(parent, 1.5), d.sleep(1600)]);
    await d.ring(row('Refresh cached trips on reconnect'), 2);
    await holdOut(d, v, 'tree', t0, 1600); d.unring(); L('tree');
  };

  S.files = async (d, L) => {
    d.caption(''); await d.click(d.btn('List')); await d.sleep(600);
    await openPR(d, 'Redesign the trip card', 'Files changed', 'File 1 of 6');
    d.step('Files', 4); d.progress(4 / N);
    await d.caption('Hide the noise', '<b>Filter files</b> · Hide test files', 'file-diff');
    let v = d.say('files');
    await d.click('[aria-label^="Filter files"]'); await d.sleep(300);
    await d.click(item('Hide test files')); await d.sleep(500);
    await d.key('Escape'); await d.need('2 hidden');
    await hold(d, v, 1200); L('files');
    await d.caption('Review from the keyboard', '<code>n</code> next change · <code>v</code> mark viewed', 'keyboard');
    // Keys land on the line's phrases: next file, connectors, changed words, viewed.
    const t0 = Date.now(), at = (s) => d.sleep(Math.max(0, s * 1000 - (Date.now() - t0)));
    v = d.say('keys');
    await d.key('n'); await at(1.8);
    await d.key('n'); await at(3.3);
    await d.key('n'); await at(4.9);
    await d.key('n'); await at(Math.max(6.5, window.__voice.keys - 1.8));
    await d.key('v'); await d.need('File 5 of 6');
    await hold(d, v, 1000); L('keys');
  };

  S.outdated = async (d, L) => {
    d.caption(''); await d.key('q'); await until(d, () => document.querySelector('[data-pr-key]'), 'PR list'); await d.sleep(600);
    await openPR(d, 'Show distances in miles or kilometres', 'Conversation', 'Thread 1 of 3');
    d.step('Outdated threads', 5); d.progress(5 / N);
    await d.caption('Outdated? See the code now', '<b>Show current code</b> on any outdated thread', 'rotate-ccw-clock');
    await d.key('ArrowRight', '→'); await d.sleep(700); await d.key('ArrowRight', '→'); await d.need('Thread 3 of 3');
    const t0 = Date.now(), v = d.say('outdated');
    await d.click(must(d.btn('Show current code'), 'Show current code'));
    const note = await until(d, () => [...document.querySelectorAll('p')].find(p => p.innerText.startsWith('The commented line is no longer')), 'current code');
    await d.sleep(300); await d.ring(note.parentElement, 6);
    const zoomed = d.zoom(note.parentElement, 1.4);
    await holdOut(d, v, 'outdated', t0, 3500); await zoomed; d.unring(); L('outdated');
  };

  S.submodule = async (d, L) => {
    d.caption(''); await d.key('q'); await until(d, () => document.querySelector('[data-pr-key]'), 'PR list'); await d.sleep(600);
    await openPR(d, 'Bump trailhead-ui for the new card styles', 'Files changed', 'File 1 of 5');
    d.step('Submodules', 6); d.progress(6 / N);
    await d.caption('Inside the submodule', 'A bump lists the files it changes', 'git-commit');
    const v = d.say('submodule');
    const head = must([...document.querySelectorAll('li[role=none]')].find(e => /^submodules$/i.test(e.innerText.trim())), 'Submodules group');
    await d.ring(head.parentElement, 4); await d.zoom(head.parentElement, 1.5, 700); await d.sleep(800); await d.zoom(null, 1, 700);
    d.unring(); await d.key('n'); await d.need('File 2 of 5'); await d.sleep(1100);
    await d.key('n'); await d.need('File 3 of 5');
    await hold(d, v, 1500); L('submodule');
  };

  // Browser mode has no native folder chooser: answer the picker's call with the folder a user would pick, so the
  // frames show what the desktop app does once a folder is chosen. StartLocalReview itself is real.
  S.local = async (d, L) => {
    d.caption(''); await d.key('q'); await until(d, () => document.querySelector('[data-pr-key]'), 'PR list'); await d.sleep(600);
    d.step('Local changes', 7); d.progress(7 / N);
    window.__origFetch ??= window.fetch;
    window.fetch = (u, o) => typeof o?.body === 'string' && o.body.includes('"methodID":1391561384') // OpenFolderPicker
      ? Promise.resolve(new Response('"/tmp/trailhead"', { headers: { 'Content-Type': 'application/json' } })) : window.__origFetch(u, o);
    try {
      await d.caption('Review before you push', 'Uncommitted changes, like a PR', 'folder-git-2');
      const v = d.say('local');
      await d.click('[aria-label="Start a review"]'); await d.sleep(300);
      await d.click(item('Review local changes')); await d.need('File 1 of 2');
      await d.sleep(1600); await d.key('n'); await d.need('File 2 of 2');
      await hold(d, v, 1500); L('local');
    } finally { window.fetch = window.__origFetch; }
  };

  // The line is far shorter than the clicks, so it starts on the tab and the edit trims the menu and the close.
  S.ignore = async (d, L) => {
    d.caption(''); await d.key('q'); await until(d, () => document.querySelector('[data-pr-key]'), 'PR list'); await d.sleep(600);
    await openPR(d, 'Rate-limit the trips API', 'Overview', 'Coverage report');
    d.step('Ignored commenters', 8); d.progress(8 / N);
    await d.caption('Mute the bots', '<b>Ignored commenters</b> hides their comments', 'volume-x');
    const general = () => must([...document.querySelectorAll('section')].find(s => s.querySelector('h2')?.innerText.trim() === 'General comments'), 'General comments');
    await d.ring(general().children[1], 4); await d.sleep(1000); d.unring();
    await d.click('[aria-label^="Account menu"]'); await d.click(item('Settings')); await d.sleep(300); L('settings');
    const v = d.say('ignore');
    await tab(d, 'Ignored commenters');
    // The camera leans in while the cursor heads for the button, so the zoom adds no time.
    const zoomed = d.zoom(d.dialog(), 1.3);
    await d.click(d.btn('Add commenter', d.dialog()));
    // The field takes focus as it opens, so type straight into it.
    const input = vis('[aria-label="GitHub username to ignore"]'), set = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set;
    for (const ch of 'github-actions[bot]') { set.call(input, input.value + ch); input.dispatchEvent(new Event('input', { bubbles: true })); await d.sleep(35); }
    await d.sleep(200);
    await d.click('[aria-label="Add ignored commenter"]'); await until(d, () => d.dialog()?.querySelector('button[aria-label$=" from ignored commenters"]'), 'ignored row');
    await d.sleep(200); await zoomed; const out = d.zoom();
    await d.key('Escape'); await until(d, () => !d.dialog(), 'settings to close'); await out; L('closed');
    await d.click('[aria-label="Refresh pull request"]');
    await until(d, () => general().querySelector('h2 + span')?.innerText.trim() === '0', 'comment hidden');
    await d.ring(general(), 4);
    await hold(d, v, 0); await d.sleep(500); d.unring(); L('ignore');
  };

  S.outro = async (d) => {
    d.progress(1); d.step('');
    d.intro('Free and <em>open source</em>', 'github.com/gitura-app/gitura · Linux, macOS, Windows · AGPL-3.0', [], 'Download from GitHub releases');
    await d.sleep(300); await d.say('outro'); await d.sleep(1800);
  };
  return Object.keys(S).join(',');
})()
