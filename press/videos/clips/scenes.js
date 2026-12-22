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
    // Run before starting the take's agents: earlier takes' tours and grills would sit next to theirs.
    // Guided reviews and Design grills show in the rail only once one exists.
    for (const view of ['Guided reviews', 'Design grills']) {
      const b = document.querySelector(`nav[aria-label="App navigation"] button[aria-label="${view}"]`); if (!b) continue;
      b.click(); await d.sleep(1500);
      for (const x of [...document.querySelectorAll('button[aria-label^="Delete "]')]) { x.click(); await d.sleep(600); }
    }
    localStorage.removeItem('gitura.guideFileList');
    document.querySelector('[aria-label^="Account menu"]').click(); await d.sleep(600); item('Settings').click(); await d.sleep(1200);
    for (const [t, sel] of [['Ignored commenters', 'button[aria-label$=" from ignored commenters"]'], ['Pull request list', 'button[aria-label$=" in the list again"]']]) {
      item(t, d.dialog()).dispatchEvent(new MouseEvent('mousedown', { bubbles: true, button: 0 })); await d.sleep(900);
      for (const b of [...d.dialog().querySelectorAll(sel)]) { b.click(); await d.sleep(600); }
    }
    d.btn('Close', d.dialog()).click(); await d.sleep(800);
    rail('Pull requests').click(); await d.sleep(1500);
    if (!document.querySelector('[aria-label="Include PRs I authored"]')) { rail('Pull requests').click(); await d.sleep(1500); }
    for (const l of ['Include PRs I authored', 'Include PRs assigned to me', 'Include PRs where I am a requested reviewer']) {
      const c = must(document.querySelector(`[aria-label="${l}"]`), l); if (c.getAttribute('aria-checked') !== 'true' && c.getAttribute('data-state') !== 'checked') { c.click(); await d.sleep(300); }
    }
    d.btn('List').click(); document.querySelector('[aria-label="Refresh pull request list"]').click();
    await d.sleep(4000); await d.need('Rate-limit the trips API');
    // Hide test files is saved server-side, so a take that turned it on leaves it on.
    row('Redesign the trip card').click(); await until(d, () => document.querySelector('nav[aria-label="App navigation"] button[aria-label^="Files changed"]'), 'review page');
    rail('Files changed').click(); await until(d, () => /File \d+ of/.test(document.body.innerText), 'file list'); await d.sleep(800);
    document.querySelector('[aria-label^="Display options"]').click(); await d.sleep(600);
    const hide = item('Hide test files'); if (hide.getAttribute('aria-checked') === 'true') { hide.click(); await d.sleep(800); }
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true })); await d.sleep(400);
    // Viewed marks are saved too, and the keyboard clip expects none.
    for (const f of [...document.querySelectorAll('[role=treeitem]')].filter(t => /\.\w+\b/.test(t.innerText))) {
      if (/^0 of/.test(document.body.innerText.match(/\d+ of \d+ viewed/)?.[0] ?? '0 of')) break;
      f.click(); await d.sleep(1000);
      const v = [...document.querySelectorAll('button[data-slot=checkbox]')].find(b => b.closest('label')?.innerText.trim() === 'Viewed');
      if (v?.getAttribute('data-state') === 'checked') { v.click(); await d.sleep(1000); }
    }
    document.querySelector('[aria-label="Back to pull requests"]').click(); await d.need('Rate-limit the trips API');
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
    const reply = () => [...document.querySelectorAll('section li')].find(li => /^Agent\n/.test(li.innerText.trim()));
    await until(d, reply, 'agent answer', 20 * 60000); L('answered'); await d.sleep(500);
    await d.ring(reply(), 4); await d.sleep(4500); d.unring(); await d.sleep(300);
    await d.key({ key: ']', altKey: true }); await d.need('3 of 3 ·');
    await end(d, 2200); L('a');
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
    await d.click('[aria-label^="Display options"]'); await d.sleep(300);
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
  // J: a fresh grill from `press/videos/agent.py grill`, open on its first question.
  const answers = () => must(document.querySelector('[role=group][aria-label^="Answers to"]'), 'answers');
  const pick = (t) => must([...answers().querySelectorAll('button')].find(b => b.innerText.includes(t)), t);
  const question = (t) => must([...document.querySelectorAll('nav[aria-label="Questions"] button')].find(b => b.innerText.trim() === t), t);
  S.j0 = async (d) => {
    d.caption(''); rail('Design grills').click(); await d.need('Offline trip sync'); await d.sleep(800);
    must([...document.querySelectorAll('button,a')].find(e => e.innerText.includes('Offline trip sync')), 'grill').click();
    await d.need('When should cached trips refresh?'); await d.sleep(1500);
  };
  S.j = async (d, L) => {
    await d.sleep(1200);
    await d.caption('Design grills', 'Answer an agent\'s questions; it writes the design doc', 'message-circle-question');
    await d.ring(pick('On reconnect, in the background'), 2); await Promise.all([d.zoom(answers(), 1.35), d.sleep(2000)]);
    await d.click(pick('On reconnect, in the background')); d.unring(); await d.zoom();
    await d.click(question('What wins when a trip changed on both sides?')); await d.click(pick('The server, keeping a local copy'));
    await d.click(question('How long do we keep cached trips?')); await d.click(pick('30 days since last opened'));
    await d.click(must(d.btn('Send 3 to agent'), 'Send 3 to agent')); await d.need('That settles it'); await d.sleep(1200);
    await d.click(must(d.btn('Finish grill'), 'Finish grill'));
    await d.click(must(d.btn('Finish grill', await until(d, () => d.dialog(), 'confirmation')), 'Finish grill to confirm'));
    await d.need('Design doc written'); await d.sleep(1200);
    await end(d, 1800); L('j');
  };

  // K: `press/videos/agent.py inbox` posted the item; the inbox is open on it.
  S.k0 = async (d) => {
    d.caption(''); rail('Inbox').click(); await d.need('Ship the offline trips stack?'); await d.sleep(800);
    must([...document.querySelectorAll('[aria-label="Inbox items"] button')].find(b => b.innerText.includes('Ship the offline trips stack?')), 'inbox row').click();
    await d.need('Merge all three'); await d.sleep(1500);
  };
  S.k = async (d, L) => {
    await d.sleep(1200);
    await d.caption('Your inbox for agents', 'They ask for a decision; you answer in one click', 'inbox');
    const card = must(document.querySelector('article'), 'inbox item');
    await d.ring(card, 6); await d.sleep(2500); d.unring();
    await d.click(must([...card.querySelectorAll('button')].find(b => b.innerText.trim() === 'Merge all three'), 'Merge all three'));
    await d.need('Sent to the agent'); await d.sleep(1500);
    await until(d, () => document.body.innerText.includes('Nothing waits on you'), 'item done', 20000); await d.sleep(1200);
    await end(d, 1800); L('k');
  };

  // L: hide a PR from the list, then Undo. Its ignore button shows on hover, which the fake cursor can't give it.
  S.l0 = S.c0;
  S.l = async (d, L) => {
    const title = 'Round distances to whole kilometres on trip cards';
    await d.sleep(1200);
    await d.caption('Hide what you won\'t review', 'Ignore a pull request, or its whole repository', 'eye-off');
    const li = row(title).closest('[data-pr-key]'), btn = must(li.querySelector('button[aria-label^="Ignore "]'), 'ignore button');
    btn.style.opacity = '1';
    await d.click(btn); await d.sleep(500);
    const menu = must(document.querySelector('[role=menu]'), 'ignore menu');
    await d.ring(menu, 4); await d.sleep(1600); d.unring();
    await d.click(item('Ignore this pull request', menu));
    await until(d, () => ![...document.querySelectorAll('[data-pr-title]')].some(e => e.textContent.trim() === title), 'row hidden');
    await d.need('is hidden from the list'); await d.sleep(1800);
    await d.click(must([...document.querySelectorAll('button')].find(b => b.innerText.trim() === 'Undo'), 'Undo'));
    await until(d, () => [...document.querySelectorAll('[data-pr-title]')].some(e => e.textContent.trim() === title), 'row back');
    await d.sleep(1200);
    await end(d, 1800); L('l');
  };

  // M: the units PR's outdated thread sits outside the diff; resolving it folds the strip away. `m9` unresolves it after the take.
  const strip = () => [...document.querySelectorAll('button[aria-expanded]')].find(b => /comments? outside the visible diff/.test(b.innerText));
  S.m0 = async (d) => {
    d.caption(''); await toPR(d, 'Show distances in miles or kilometres', 'Files changed', 'File 1 of');
    const b = must(strip(), 'outside-the-diff strip'); if (b.getAttribute('aria-expanded') !== 'true') { b.click(); await d.sleep(600); }
    b.scrollIntoView({ block: 'center' }); await d.sleep(1200);
  };
  S.m = async (d, L) => {
    await d.sleep(1200);
    await d.caption('Resolved comments fold away', 'Threads outside the diff collapse once they\'re all resolved', 'list-collapse');
    const box = must(strip(), 'strip').parentElement;
    await d.ring(box, 6); await d.sleep(2200);
    const t = must([...box.querySelectorAll('button')].find(b => /Outdated/.test(b.innerText)), 'outdated thread');
    if (t.getAttribute('aria-expanded') !== 'true') { await d.click(t); await d.sleep(1500); }
    await d.click(must([...box.querySelectorAll('button')].find(b => b.innerText.trim() === 'Resolve conversation'), 'Resolve conversation'));
    await until(d, () => strip()?.getAttribute('aria-expanded') === 'false', 'strip collapsed', 20000);
    await d.sleep(2500);
    await end(d, 1800); L('m');
  };
  S.m9 = async (d) => {
    const b = must(strip(), 'strip'); if (b.getAttribute('aria-expanded') !== 'true') { b.click(); await d.sleep(600); }
    const t = [...b.parentElement.querySelectorAll('button')].find(x => /Outdated/.test(x.innerText));
    if (t && t.getAttribute('aria-expanded') !== 'true') { t.click(); await d.sleep(600); }
    must([...b.parentElement.querySelectorAll('button')].find(x => x.innerText.trim() === 'Unresolve'), 'Unresolve').click(); await d.sleep(2000);
  };

  // N: the PR stacked on the units PR conflicts with its base once the seed pushes the base's follow-up.
  S.n0 = async (d) => {
    d.caption(''); await toPR(d, 'Round distances to whole kilometres on trip cards', 'Overview', 'Round distances');
    await until(d, () => document.querySelector('[aria-label^="Merge conflicts"]'), 'Conflicts button', 20000); await d.sleep(800);
  };
  S.n = async (d, L) => {
    await d.sleep(1200);
    await d.caption('Conflicts, before you merge', '<b>Merge</b> turns into a warning when the branch conflicts', 'git-merge-conflict');
    const b = must(document.querySelector('[aria-label^="Merge conflicts"]'), 'Conflicts button');
    await d.ring(b, 4); await d.zoom(b, 1.6); await d.sleep(1500);
    await d.click(b); await d.sleep(500);
    const menu = must(document.querySelector('[role=menu]'), 'merge menu');
    d.unring(); await d.ring(menu, 4); await d.sleep(2500);
    await d.key('Escape'); d.unring(); await d.zoom(); await d.sleep(800);
    await end(d, 1800); L('n');
  };

  // O: phone layout. Resize the tab to 390×844 before o0; no caption, which is sized for the desktop frame.
  S.o0 = async (d) => {
    d.caption(''); (document.querySelector('[aria-label="Back to pull requests"]') || rail('Pull requests')).click();
    await until(d, () => document.querySelector('[data-pr-key]'), 'PR list'); await d.sleep(1500);
  };
  S.o = async (d, L) => {
    await d.sleep(1200);
    await d.click(row('Redesign the trip card')); await until(d, () => document.querySelector('nav[aria-label="App navigation"] button[aria-label^="Files"]'), 'PR tabs'); await d.sleep(1800);
    await d.click(rail('Files')); await until(d, () => document.querySelector('[role=tree]'), 'file list'); await d.sleep(1500);
    await d.click(must([...document.querySelectorAll('[role=treeitem]')].find(e => /TripCard\.vue/.test(e.innerText)), 'TripCard.vue'));
    await d.sleep(2500);
    await d.click('[aria-label="Back to files"]'); await d.sleep(1200);
    await d.click('[aria-label="Back to pull requests"]'); await until(d, () => document.querySelector('[data-pr-key]'), 'PR list');
    await end(d, 1800); L('o');
  };
  return Object.keys(S).join(',');
})()
