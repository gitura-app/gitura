(() => {
  const S = window.__S;
  // Narration-timed holds: keep a highlight up for at least `ms`, even when the line is shorter.
  const hold = (d, v, ms) => Promise.all([v, d.sleep(ms)]);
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
  S.warm = async (d, L) => {
    for (const t of ['Rate-limit the trips API', 'Redesign the trip card', 'Show distances in miles or kilometres', 'Bump trailhead-ui for the new card styles', 'Extract a TripStore interface', 'Cache trips for offline use', 'Refresh cached trips on reconnect']) {
      if (!document.querySelector('[data-pr-key]')) { rail('Pull requests').click(); await d.need(t); }
      row(t).click(); await until(d, () => document.querySelector('nav[aria-label="App navigation"] button[aria-label^="Files changed"]'), t);
      rail('Conversation').click(); await d.sleep(1500); rail('Files changed').click(); await d.need('File 1 of'); await d.sleep(1500);
      rail('Overview').click(); await d.sleep(1200);
      document.querySelector('[aria-label="Back to pull requests"]').click(); await until(d, () => document.querySelector('[data-pr-key]'), 'list'); await d.sleep(800); L(t);
    }
  };

  // Each clip opens on a still app frame its `*0` scene sets up off camera, and ends on one with the caption gone, so its GIF loops.
  const end = async (d, ms = 1800) => { d.unring(); d.caption(''); await d.sleep(ms); };
  const toPR = async (d, title, view, ready) => {
    if (!document.querySelector('[data-pr-key]')) { rail('Pull requests').click(); await until(d, () => document.querySelector('[data-pr-key]'), 'PR list'); await d.sleep(600); }
    row(title).click(); await until(d, () => document.querySelector(`nav[aria-label="App navigation"] button[aria-label^="${view}"]`), 'review page ' + title);
    rail(view).click(); await d.need(ready); await d.sleep(1200);
  };
  const listNow = async (d) => { rail('Pull requests').click(); await until(d, () => document.querySelector('[data-pr-key]'), 'PR list'); await d.sleep(1000); };
  const section = (h) => must([...document.querySelectorAll('section')].find(s => s.querySelector('h3')?.innerText.trim().toLowerCase() === h), h);
  const threadOf = () => [...document.querySelectorAll('span')].find(s => /^Thread \d+ of/.test(s.innerText.trim()))?.innerText.trim();

  // A: the tour is at stop 2 before the take.
  S.a0 = async (d) => {
    d.caption(''); rail('Guided reviews').click(); await d.need('Offline trips stack'); await d.sleep(800);
    must([...document.querySelectorAll('button,a,[role=button]')].find(e => e.innerText.includes('Offline trips stack')), 'tour').click(); await d.need('Start with stop 1'); await d.sleep(1000);
    d.btn('Start with stop 1').click(); await d.sleep(1500);
    await d.key({ key: ']', altKey: true }); await d.need('2 of 3 ·'); await d.sleep(2000);
  };
  S.a = async (d, L) => {
    await d.sleep(1200);
    await d.caption('Agent-guided reviews', 'A verdict at each stop; ask the agent why', 'bot');
    await d.ring(section('what to check'), 6); await d.sleep(2200);
    await d.ring(section('where to look'), 6); await d.sleep(2200); d.unring();
    await d.click('[aria-label="Verdict"] [aria-label="Request changes"]');
    await d.type(vis('textarea[aria-label="Message to the agent"]'), 'Why would a corrupt entry break the list?', 30);
    await d.sleep(500); await d.key({ key: 'Enter', ctrlKey: true }); await d.sleep(1200); L('asked');
    const reply = () => [...document.querySelectorAll('section li')].find(li => li.firstElementChild?.innerText.trim() === 'Agent');
    await until(d, reply, 'agent answer', 20 * 60000); L('answered'); await d.sleep(500);
    await d.ring(reply(), 4); await d.sleep(4500); d.unring(); await d.sleep(300);
    await d.key({ key: ']', altKey: true }); await d.need('3 of 3 ·');
    await end(d, 2200); L('a');
  };

  // B: the open thread on the rate-limit PR.
  S.b0 = (d) => S.i0(d);
  S.b = async (d, L) => {
    await d.sleep(1200);
    await d.caption('Hand a comment to your agent', '<b>Run comment</b> · Claude Code in the PR\'s checkout', 'terminal');
    await d.sleep(1500);
    const runs = () => [...document.querySelectorAll('button[aria-expanded]')].filter(b => b.innerText.includes('Ask Claude Code'));
    await d.click(must(d.btn('Run comment'), 'Run comment'));
    const mine = await until(d, () => runs().find(b => !/exit \d/.test(b.innerText)), 'new run');
    await d.sleep(2500); L('run');
    const r = await until(d, () => mine.isConnected && /exit \d/.test(mine.innerText) && mine, 'run to finish', 240000);
    L('ran'); await d.sleep(1000);
    d.caption('');
    if (r.getAttribute('aria-expanded') !== 'true') await d.click(r);
    await d.sleep(700);
    const out = must([...r.parentElement.querySelectorAll('*')].find(e => e.childElementCount === 0 && e.innerText?.trim() === 'OUTPUT'), 'OUTPUT');
    out.scrollIntoView({ block: 'start', behavior: 'smooth' }); await d.sleep(700);
    const pre = out.nextElementSibling;
    await d.ring(pre, 4); await Promise.all([d.zoom(pre, 1.4), d.sleep(3000)]);
    pre.scrollTo({ top: pre.scrollHeight, behavior: 'smooth' }); await d.sleep(3100); await d.zoom();
    await end(d, 1800); L('b');
  };

  S.c0 = async (d) => { d.caption(''); await listNow(d); if (d.btn('List')) d.btn('List').click(); await d.sleep(800); };
  S.c = async (d, L) => {
    await d.sleep(1500);
    await d.caption('Stacked PRs, nested', '<b>Tree</b> puts each PR under the one it\'s based on', 'list-tree');
    await d.sleep(1000);
    await d.click(d.btn('Tree')); await d.sleep(900);
    const parent = await d.ring(row('Cache trips for offline use'), 2); await Promise.all([d.zoom(parent, 1.5), d.sleep(2000)]);
    await d.ring(row('Refresh cached trips on reconnect'), 2); await d.sleep(1300); await d.zoom();
    d.unring(); d.caption(''); await d.click(d.btn('List'));
    await end(d, 1800); L('c');
  };

  S.d0 = async (d) => { d.caption(''); await toPR(d, 'Redesign the trip card', 'Files changed', 'File 1 of 6'); };
  S.d = async (d, L) => {
    await d.sleep(1200);
    await d.caption('Review from the keyboard', '<code>n</code> next change · <code>v</code> mark viewed', 'keyboard');
    await d.click('[aria-label^="Filter files"]'); await d.sleep(300);
    await d.click(item('Hide test files')); await d.sleep(500);
    await d.key('Escape'); await d.need('2 hidden'); await d.sleep(800);
    for (let i = 0; i < 4; i++) { await d.key('n'); await d.sleep(1300); }
    await d.key('v'); await d.need('1 of 6 viewed'); await d.sleep(1800);
    await end(d, 1800); L('d');
  };

  S.e0 = async (d) => { d.caption(''); await toPR(d, 'Show distances in miles or kilometres', 'Conversation', 'Thread 1 of 3'); };
  S.e = async (d, L) => {
    await d.sleep(1200);
    await d.caption('Outdated threads, current code', '<b>Show current code</b>', 'rotate-ccw-clock');
    await d.key('ArrowRight', '→'); await d.sleep(900); await d.key('ArrowRight', '→'); await d.need('Thread 3 of 3'); await d.sleep(1000);
    await d.click(must(d.btn('Show current code'), 'Show current code'));
    const note = await until(d, () => [...document.querySelectorAll('p')].find(p => p.innerText.startsWith('The commented line is no longer')), 'current code');
    await d.sleep(300); await d.ring(note.parentElement, 6); await d.sleep(3000); d.unring();
    await d.click(must(d.btn('Show original diff'), 'Show original diff')); await d.sleep(2200);
    await end(d, 1500); L('e');
  };

  S.f0 = async (d) => { d.caption(''); await toPR(d, 'Bump trailhead-ui for the new card styles', 'Files changed', 'File 1 of 5'); };
  S.f = async (d, L) => {
    await d.sleep(1200);
    await d.caption('See inside a submodule bump', 'Its changed files, in the same review', 'git-commit');
    const head = must([...document.querySelectorAll('li[role=none]')].find(e => /^submodules$/i.test(e.innerText.trim())), 'Submodules group');
    await d.ring(head.parentElement, 4); await d.zoom(head.parentElement, 1.5); await d.sleep(1200); await d.zoom(); d.unring();
    await d.key('n'); await d.need('File 2 of 5'); await d.sleep(1500);
    await d.key('n'); await d.need('File 3 of 5'); await d.sleep(1500);
    await end(d, 1800); L('f');
  };

  // Browser mode has no native folder chooser: the picker's call answers with the folder a user would pick. StartLocalReview itself is real.
  S.g0 = async (d) => { d.caption(''); await listNow(d); };
  S.g = async (d, L) => {
    window.__origFetch ??= window.fetch;
    window.fetch = (u, o) => typeof o?.body === 'string' && o.body.includes('"methodID":1391561384') // OpenFolderPicker
      ? Promise.resolve(new Response('"/tmp/trailhead"', { headers: { 'Content-Type': 'application/json' } })) : window.__origFetch(u, o);
    try {
      await d.sleep(1200);
      await d.caption('Review before you push', 'Uncommitted changes, like a PR', 'folder-git-2');
      await d.sleep(800);
      await d.click('[aria-label="Start a review"]'); await d.sleep(300);
      await d.click(item('Review local changes')); await d.need('File 1 of 2'); L('opened');
      await d.sleep(2200); await d.key('n'); await d.need('File 2 of 2'); await d.sleep(2200);
      await end(d, 1800); L('g');
    } finally { window.fetch = window.__origFetch; }
  };

  S.h0 = async (d) => { d.caption(''); await toPR(d, 'Rate-limit the trips API', 'Overview', 'Coverage report'); };
  S.h = async (d, L) => {
    await d.sleep(1200);
    await d.caption('Mute the bots', 'Settings · <b>Ignored commenters</b>', 'volume-x');
    const general = () => must([...document.querySelectorAll('section')].find(s => s.querySelector('h2')?.innerText.trim() === 'General comments'), 'General comments');
    await d.ring(general().children[1], 4); await d.sleep(2000); d.unring();
    await d.click('[aria-label^="Account menu"]'); await d.click(item('Settings')); await d.sleep(300);
    await tab(d, 'Ignored commenters');
    await d.click(d.btn('Add commenter', d.dialog()));
    const input = vis('[aria-label="GitHub username to ignore"]'), set = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set;
    for (const ch of 'github-actions[bot]') { set.call(input, input.value + ch); input.dispatchEvent(new Event('input', { bubbles: true })); await d.sleep(35); }
    await d.sleep(200);
    await d.click('[aria-label="Add ignored commenter"]'); await until(d, () => d.dialog()?.querySelector('button[aria-label$=" from ignored commenters"]'), 'ignored row');
    await d.sleep(500); await d.click(d.btn('Close', d.dialog())); await until(d, () => !d.dialog(), 'settings to close'); L('closed');
    await d.click('[aria-label="Refresh pull request"]');
    await until(d, () => general().querySelector('h2 + span')?.innerText.trim() === '0', 'comment hidden');
    await d.ring(general(), 4); await d.sleep(2200);
    await end(d, 1800); L('h');
  };

  // I: the rate-limit PR's Conversation opens on Unresolved; All adds the resolved thread from the earlier round.
  S.i0 = async (d) => {
    d.caption(''); await toPR(d, 'Rate-limit the trips API', 'Conversation', 'Thread 1 of');
    if (document.querySelector('[aria-label="Thread filter"] button[aria-pressed="true"]')?.innerText.startsWith('All')) { d.btn('Unresolved 1').click(); await d.sleep(800); }
    await d.need('Thread 1 of 1'); await d.sleep(800);
  };
  S.i = async (d, L) => {
    await d.sleep(1200);
    await d.caption('Every thread, one at a time', 'With its diff hunk and replies · <code>p</code> <code>n</code> to step', 'message-square');
    await d.sleep(1800);
    await d.click(must(d.btn('All 2'), 'All 2')); await d.sleep(1000);
    await d.key('p'); await until(d, () => threadOf() === 'Thread 1 of 2', 'resolved thread'); await d.sleep(3500);
    await d.key('n'); await until(d, () => threadOf() === 'Thread 2 of 2', 'open thread'); await d.sleep(3500);
    await end(d, 1800); L('i');
  };
  return Object.keys(S).join(',');
})()
