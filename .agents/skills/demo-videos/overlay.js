(() => {
  document.getElementById('demo-root')?.remove(); document.getElementById('demo-css')?.remove();
  // gitura's zinc neutrals and the logo's emerald. A is reserved for the ring and click ripple on app frames;
  // E (the logo dot) appears only on full-screen cards, where no ring is ever up.
  const Z9 = '#18181b', Z8 = '#27272a', Z95 = '#09090b', Z4 = '#a1a1aa', Z0 = '#fafafa', E = '#34d399', A = '#10b981';
  const SANS = '"Inter Variable",Inter,system-ui,sans-serif', MONO = '"JetBrains Mono Variable","JetBrains Mono",ui-monospace,monospace';
  // Lucide paths (24×24, stroke 2), as rendered by @lucide/vue.
  const I = {
    'git-pull-request': '<circle cx="18" cy="18" r="3"/><circle cx="6" cy="6" r="3"/><path d="M13 6h3a2 2 0 0 1 2 2v7"/><line x1="6" x2="6" y1="9" y2="21"/>',
    'git-merge': '<circle cx="18" cy="18" r="3"/><circle cx="6" cy="6" r="3"/><path d="M6 21V9a9 9 0 0 0 9 9"/>',
    'git-branch': '<path d="M15 6a9 9 0 0 0-9 9V3"/><circle cx="18" cy="6" r="3"/><circle cx="6" cy="18" r="3"/>',
    'message-square': '<path d="M22 17a2 2 0 0 1-2 2H6.828a2 2 0 0 0-1.414.586l-2.202 2.202A.71.71 0 0 1 2 21.286V5a2 2 0 0 1 2-2h16a2 2 0 0 1 2 2z"/>',
    'files': '<path d="M15 2h-4a2 2 0 0 0-2 2v11a2 2 0 0 0 2 2h8a2 2 0 0 0 2-2V8"/><path d="M16.706 2.706A2.4 2.4 0 0 0 15 2v5a1 1 0 0 0 1 1h5a2.4 2.4 0 0 0-.706-1.706z"/><path d="M5 7a2 2 0 0 0-2 2v11a2 2 0 0 0 2 2h8a2 2 0 0 0 1.732-1"/>',
    'file-diff': '<path d="M6 22a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h8a2.4 2.4 0 0 1 1.704.706l3.588 3.588A2.4 2.4 0 0 1 20 8v12a2 2 0 0 1-2 2z"/><path d="M9 10h6"/><path d="M12 13V7"/><path d="M9 17h6"/>',
    'check': '<path d="M20 6 9 17l-5-5"/>',
    'circle-check': '<circle cx="12" cy="12" r="10"/><path d="m16 9-5.5 5.5L8 12"/>',
    'eye': '<path d="M2.062 12.348a1 1 0 0 1 0-.696 10.75 10.75 0 0 1 19.876 0 1 1 0 0 1 0 .696 10.75 10.75 0 0 1-19.876 0"/><circle cx="12" cy="12" r="3"/>',
    'list-tree': '<path d="M8 5h13"/><path d="M13 12h8"/><path d="M13 19h8"/><path d="M3 10a2 2 0 0 0 2 2h3"/><path d="M3 5v12a2 2 0 0 0 2 2h3"/>',
    'search': '<path d="m21 21-4.34-4.34"/><circle cx="11" cy="11" r="8"/>',
    'keyboard': '<path d="M10 8h.01"/><path d="M12 12h.01"/><path d="M14 8h.01"/><path d="M16 12h.01"/><path d="M18 8h.01"/><path d="M6 8h.01"/><path d="M7 16h10"/><path d="M8 12h.01"/><rect width="20" height="16" x="2" y="4" rx="2"/>',
    'terminal': '<path d="M12 19h8"/><path d="m4 17 6-6-6-6"/>',
    'bot': '<path d="M12 8V4H8"/><rect width="16" height="12" x="4" y="8" rx="2"/><path d="M2 14h2"/><path d="M20 14h2"/><path d="M15 13v2"/><path d="M9 13v2"/>',
    'sparkles': '<path d="M11.017 2.814a1 1 0 0 1 1.966 0l1.051 5.558a2 2 0 0 0 1.594 1.594l5.558 1.051a1 1 0 0 1 0 1.966l-5.558 1.051a2 2 0 0 0-1.594 1.594l-1.051 5.558a1 1 0 0 1-1.966 0l-1.051-5.558a2 2 0 0 0-1.594-1.594l-5.558-1.051a1 1 0 0 1 0-1.966l5.558-1.051a2 2 0 0 0 1.594-1.594z"/><path d="M20 2v4"/><path d="M22 4h-4"/><circle cx="4" cy="20" r="2"/>',
    'settings': '<path d="M9.671 4.136a2.34 2.34 0 0 1 4.659 0 2.34 2.34 0 0 0 3.319 1.915 2.34 2.34 0 0 1 2.33 4.033 2.34 2.34 0 0 0 0 3.831 2.34 2.34 0 0 1-2.33 4.033 2.34 2.34 0 0 0-3.319 1.915 2.34 2.34 0 0 1-4.659 0 2.34 2.34 0 0 0-3.32-1.915 2.34 2.34 0 0 1-2.33-4.033 2.34 2.34 0 0 0 0-3.831A2.34 2.34 0 0 1 6.35 6.051a2.34 2.34 0 0 0 3.319-1.915"/><circle cx="12" cy="12" r="3"/>',
    'lightbulb': '<path d="M15 14c.2-1 .7-1.7 1.5-2.5 1-.9 1.5-2.2 1.5-3.5A6 6 0 0 0 6 8c0 1 .2 2.2 1.5 3.5.7.7 1.3 1.5 1.5 2.5"/><path d="M9 18h6"/><path d="M10 22h4"/>',
    'star': '<path d="M11.525 2.295a.53.53 0 0 1 .95 0l2.31 4.679a2.123 2.123 0 0 0 1.595 1.16l5.166.756a.53.53 0 0 1 .294.904l-3.736 3.638a2.123 2.123 0 0 0-.611 1.878l.882 5.14a.53.53 0 0 1-.771.56l-4.618-2.428a2.122 2.122 0 0 0-1.973 0L6.396 21.01a.53.53 0 0 1-.77-.56l.881-5.139a2.122 2.122 0 0 0-.611-1.879L2.16 9.795a.53.53 0 0 1 .294-.906l5.165-.755a2.122 2.122 0 0 0 1.597-1.16z"/>',
    'chevron-right': '<path d="m9 18 6-6-6-6"/>',
    'git-commit': '<circle cx="12" cy="12" r="3"/><line x1="3" x2="9" y1="12" y2="12"/><line x1="15" x2="21" y1="12" y2="12"/>',
    'folder-git-2': '<path d="M18 19a5 5 0 0 1-5-5v8"/><path d="M9 20H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h3.9a2 2 0 0 1 1.69.9l.81 1.2a2 2 0 0 0 1.67.9H20a2 2 0 0 1 2 2v5"/><circle cx="13" cy="12" r="2"/><circle cx="20" cy="19" r="2"/>',
    'volume-x': '<path d="M11 4.702a.7.7 0 0 0-1.203-.498L6.413 7.587A1.4 1.4 0 0 1 5.416 8H3a1 1 0 0 0-1 1v6a1 1 0 0 0 1 1h2.416a1.4 1.4 0 0 1 .997.413l3.383 3.384A.7.7 0 0 0 11 19.298z"/><path d="m16.5 14.5 5-5"/><path d="m16.5 9.5 5 5"/>',
    'inbox': '<polyline points="22 12 16 12 14 15 10 15 8 12 2 12"/><path d="M5.45 5.11 2 12v6a2 2 0 0 0 2 2h16a2 2 0 0 0 2-2v-6l-3.45-6.89A2 2 0 0 0 16.76 4H7.24a2 2 0 0 0-1.79 1.11z"/>',
    'message-circle-question': '<path d="M2.992 16.342a2 2 0 0 1 .094 1.167l-1.065 3.29a1 1 0 0 0 1.236 1.168l3.413-.998a2 2 0 0 1 1.099.092 10 10 0 1 0-4.777-4.719"/><path d="M9 9.5a3 2.5 0 016 0c0 2-2 2-3 3.5"/><path d="M12 17h.01"/>',
    'smartphone': '<rect width="14" height="20" x="5" y="2" rx="2" ry="2"/><path d="M12 18h.01"/>',
    'eye-off': '<path d="M10.733 5.076a10.744 10.744 0 0 1 11.205 6.575 1 1 0 0 1 0 .696 10.747 10.747 0 0 1-1.444 2.49"/><path d="M14.084 14.158a3 3 0 0 1-4.242-4.242"/><path d="M17.479 17.499a10.75 10.75 0 0 1-15.417-5.151 1 1 0 0 1 0-.696 10.75 10.75 0 0 1 4.446-5.143"/><path d="m2 2 20 20"/>',
    'git-merge-conflict': '<path d="M12 6h4a2 2 0 0 1 2 2v7"/><path d="M6 12v9"/><path d="m8.5 3.5-5 5"/><path d="m8.5 8.5-5-5"/><circle cx="18" cy="18" r="3"/>',
    'list-collapse': '<path d="M10 5h11"/><path d="M10 12h11"/><path d="M10 19h11"/><path d="m3 10 3-3-3-3"/><path d="m3 20 3-3-3-3"/>',
    'rotate-ccw-clock':'<path d="M3 12a9 9 0 1 0 9-9 9.75 9.75 0 0 0-6.74 2.74L3 8"/><path d="M3 3v5h5"/><path d="M12 7v5l4 2"/>',
  };
  const icon = (name, size = 24) => {
    if (!I[name]) throw new Error('no icon: ' + name + ' (add its Lucide paths to overlay.js)');
    return `<svg width="${size}" height="${size}" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">${I[name]}</svg>`;
  };
  // frontend/src/assets/images/logo.svg with its gradient id renamed, so it cannot collide with the app's own copy.
  const logo = `<svg viewBox="0 0 824 824"><defs><linearGradient id="demo-logo-bg" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="${Z8}"/><stop offset="1" stop-color="${Z95}"/></linearGradient></defs>` +
    `<rect width="824" height="824" rx="184" fill="url(#demo-logo-bg)"/><rect x="2" y="2" width="820" height="820" rx="182" fill="none" stroke="#fff" stroke-opacity="0.12" stroke-width="4"/>` +
    `<g fill="none" stroke="${Z0}" stroke-width="76" stroke-linecap="round"><circle cx="412" cy="295" r="130"/><path d="M542 165V505Q542 635 412 635H340"/></g><circle cx="312" cy="635" r="62" fill="${E}"/></svg><span>gitura</span>`;
  const css = document.createElement('style');
  css.id = 'demo-css';
  css.textContent = `
    [data-slot=dialog-overlay],[data-slot=sheet-overlay]{background-color:rgba(9,9,11,.22)!important}
    #demo-root{font-family:${SANS}}
    #demo-root svg{display:block}
    #demo-cap{position:fixed;left:50%;bottom:30px;z-index:2147483646;display:flex;align-items:stretch;max-width:880px;
      transform:translate(-50%,24px);opacity:0;transition:opacity .35s,transform .45s cubic-bezier(.2,.9,.25,1.15);pointer-events:none;
      background:${Z9};border:1px solid rgba(255,255,255,.12);border-radius:14px;box-shadow:0 18px 50px rgba(0,0,0,.35),0 2px 6px rgba(0,0,0,.15);overflow:hidden}
    #demo-cap.on{opacity:1;transform:translate(-50%,0)}
    #demo-cap .ic{display:flex;align-items:center;justify-content:center;width:62px;background:${Z8};color:${Z0}}
    #demo-cap .tx{padding:13px 22px 13px 18px}
    #demo-cap .tx>b{display:block;font:650 21px/1.3 ${SANS};letter-spacing:-.01em;color:${Z0}}
    #demo-cap small{display:block;font:400 15.5px/1.4 ${SANS};color:${Z4};margin-top:3px}
    #demo-cap code,#demo-stage code{font-family:${MONO};font-size:.9em}
    #demo-chip{position:fixed;left:50%;top:7px;z-index:2147483646;display:flex;align-items:center;gap:10px;height:34px;padding:0 16px 0 4px;border-radius:999px;
      background:${Z9};border:1px solid rgba(255,255,255,.14);color:${Z0};box-shadow:0 6px 18px rgba(0,0,0,.3);
      transform:translate(-50%,-60px);transition:transform .5s cubic-bezier(.2,.9,.25,1.2);pointer-events:none}
    #demo-chip.on{transform:translate(-50%,0)}
    #demo-chip .n{display:flex;align-items:center;justify-content:center;width:26px;height:26px;border-radius:50%;background:${Z0};color:${Z9};font:700 13px ${MONO}}
    #demo-chip .t{font:600 15px/1 ${SANS};letter-spacing:.01em}
    #demo-key{position:fixed;right:36px;bottom:36px;z-index:2147483646;display:flex;gap:6px;opacity:0;transform:translateY(10px);transition:opacity .2s,transform .3s;pointer-events:none}
    #demo-key.on{opacity:1;transform:none}
    #demo-key kbd{min-width:44px;height:44px;padding:0 12px;display:flex;align-items:center;justify-content:center;border-radius:10px;
      background:${Z9};color:${Z0};border:1px solid rgba(255,255,255,.14);border-bottom-width:4px;font:600 18px ${MONO};box-shadow:0 10px 30px rgba(0,0,0,.3)}
    #demo-prog{position:fixed;left:0;top:0;height:3px;width:0;z-index:2147483647;background:${Z4};transition:width .8s ease;pointer-events:none}
    #demo-ring{position:fixed;z-index:2147483645;border:3px solid ${A};border-radius:12px;pointer-events:none;opacity:0;
      transition:left .45s cubic-bezier(.2,.8,.2,1),top .45s cubic-bezier(.2,.8,.2,1),width .45s cubic-bezier(.2,.8,.2,1),height .45s cubic-bezier(.2,.8,.2,1),opacity .3s;
      animation:demoGlow 1.6s ease-in-out infinite}
    @keyframes demoGlow{0%,100%{box-shadow:0 0 0 3px rgba(16,185,129,.18),0 0 22px rgba(16,185,129,.25)}50%{box-shadow:0 0 0 7px rgba(16,185,129,.10),0 0 34px rgba(16,185,129,.45)}}
    #demo-ring .tag{position:absolute;right:-3px;top:-30px;background:${A};color:#fff;font:600 13px ${SANS};padding:5px 10px;border-radius:8px 8px 0 8px;white-space:nowrap}
    #demo-ring .tag:empty{display:none}
    #demo-cursor{position:fixed;z-index:2147483646;width:28px;height:28px;pointer-events:none;left:-40px;top:-40px}
    #demo-cursor svg{filter:drop-shadow(0 3px 4px rgba(0,0,0,.35))}
    .demo-click{position:fixed;z-index:2147483646;width:44px;height:44px;margin:-22px 0 0 -22px;border-radius:50%;pointer-events:none;
      background:radial-gradient(circle,rgba(16,185,129,.45) 0,rgba(16,185,129,.15) 55%,transparent 70%);border:3px solid ${A};animation:demoPulse .65s ease-out forwards}
    @keyframes demoPulse{from{transform:scale(.25);opacity:1}to{transform:scale(1.7);opacity:0}}
    #demo-stage{position:fixed;inset:0;z-index:2147483647;opacity:0;pointer-events:none;transition:opacity .45s;overflow:hidden;color:${Z0};
      background:radial-gradient(ellipse at 78% 12%,rgba(52,211,153,.22),transparent 55%),linear-gradient(160deg,${Z8} 0%,${Z9} 45%,${Z95} 100%)}
    #demo-stage.on{opacity:1}
    #demo-stage .grid{position:absolute;inset:-50%;background-image:linear-gradient(rgba(255,255,255,.045) 1px,transparent 1px),linear-gradient(90deg,rgba(255,255,255,.045) 1px,transparent 1px);
      background-size:48px 48px;transform:rotate(-8deg);animation:demoGrid 18s linear infinite}
    @keyframes demoGrid{to{background-position:48px 48px}}
    #demo-stage .blob{position:absolute;border-radius:50%;filter:blur(70px);opacity:.28;animation:demoFloat 9s ease-in-out infinite alternate}
    #demo-stage .b1{width:520px;height:520px;background:${E};right:-120px;top:-160px}
    #demo-stage .b2{width:440px;height:440px;background:#2dd4bf;left:-140px;bottom:-200px;opacity:.16;animation-delay:-3s}
    @keyframes demoFloat{to{transform:translate(-60px,40px) scale(1.12)}}
    #demo-stage .wrap{position:absolute;inset:0;display:flex;flex-direction:column;align-items:center;justify-content:center;text-align:center;padding:0 80px}
    #demo-stage .in{opacity:0;transform:translateY(26px)}
    #demo-stage.on .in{animation:demoIn .7s cubic-bezier(.2,.9,.25,1.1) forwards}
    @keyframes demoIn{to{opacity:1;transform:none}}
    #demo-stage .logo{display:flex;align-items:center;gap:18px;margin-bottom:30px;font:700 56px/1 ${SANS};letter-spacing:-.04em}
    #demo-stage .logo svg{height:72px;width:72px;filter:drop-shadow(0 10px 30px rgba(0,0,0,.4))}
    #demo-stage h1{font:800 80px/1 ${SANS};letter-spacing:-.035em;margin:0 0 18px;text-shadow:0 6px 30px rgba(0,0,0,.3)}
    #demo-stage h1 em{font-style:normal;color:${E}}
    #demo-stage p{font:400 24px/1.45 ${SANS};margin:0;color:#d4d4d8;max-width:860px}
    #demo-stage .chips{display:flex;gap:16px;align-items:center;margin-top:44px}
    #demo-stage .chips .c{display:flex;align-items:center;gap:12px;padding:12px 20px;border-radius:12px;background:rgba(255,255,255,.07);border:1px solid rgba(255,255,255,.16);backdrop-filter:blur(6px);font:600 22px ${SANS}}
    #demo-stage .chips .c svg{color:${E}}
    #demo-stage .chips .arr{color:rgba(255,255,255,.5)}
    #demo-stage .chap{display:flex;align-items:center;gap:48px;text-align:left}
    #demo-stage .num{font:700 210px/0.8 ${MONO};letter-spacing:-.04em;color:transparent;-webkit-text-stroke:3px rgba(255,255,255,.85);position:relative}
    #demo-stage .num span{position:absolute;inset:0;color:${E};-webkit-text-stroke:0;clip-path:inset(100% 0 0 0);animation:demoFill 1s .35s cubic-bezier(.6,0,.2,1) forwards}
    @keyframes demoFill{to{clip-path:inset(0 0 0 0)}}
    #demo-stage .icon{width:132px;height:132px;border-radius:30px;display:flex;align-items:center;justify-content:center;background:${Z0};color:${Z9};box-shadow:0 20px 50px rgba(0,0,0,.4)}
    #demo-stage .kick{font:600 18px ${MONO};letter-spacing:3px;text-transform:uppercase;color:${E};margin-bottom:10px}
    #demo-stage .chap h1{font-size:88px;margin:0 0 12px}
    #demo-stage .chap p{font-size:24px;max-width:640px}
    #demo-stage .chap .icon.in{transform:scale(.4) rotate(-12deg)}
    #demo-stage.on .chap .icon.in{animation:demoPop .7s .15s cubic-bezier(.2,1.4,.4,1) forwards}
    @keyframes demoPop{to{opacity:1;transform:none}}
    #demo-stage .cta{margin-top:40px;display:inline-flex;align-items:center;gap:12px;padding:14px 26px;border-radius:999px;background:${Z0};color:${Z9};font:600 22px ${SANS};box-shadow:0 14px 40px rgba(0,0,0,.35)}
    #demo-stage .bar2{width:120px;height:6px;border-radius:3px;background:${E};margin:22px 0 0}
  `;
  document.head.appendChild(css);
  // On <html>, not <body>: zoom() transforms body, and the overlay must stay unscaled.
  const root = document.createElement('div'); root.id = 'demo-root'; document.documentElement.appendChild(root);
  const mk = (id, html = '') => { const d = document.createElement('div'); d.id = id; d.innerHTML = html; root.appendChild(d); return d; };
  const cap = mk('demo-cap', '<div class="ic"></div><div class="tx"></div>');
  const chip = mk('demo-chip', '<div class="n"></div><div class="t"></div>');
  const keycap = mk('demo-key');
  const prog = mk('demo-prog');
  const ring = mk('demo-ring', '<div class="tag"></div>');
  const stage = mk('demo-stage');
  const cur = mk('demo-cursor', `<svg width="28" height="28" viewBox="0 0 24 24"><path d="M3 2l7 19 2.5-7.5L20 11z" fill="#fff" stroke="${Z9}" stroke-width="1.7" stroke-linejoin="round"/></svg>`);
  // window.__fast = true replays scenes off camera to rebuild app state. Holds collapse to 1 s, which still covers a save and the reload after it.
  const sleep = (ms) => new Promise(r => setTimeout(r, window.__fast ? Math.min(ms, 1000) : ms));
  // The camera: body's transform, which maps an untransformed viewport point p to s·p + t (body is fixed at 0,0 while zoomed).
  const cam = () => { const t = getComputedStyle(document.body).transform; return t === 'none' ? new DOMMatrix() : new DOMMatrix(t); };
  let zoomSeq = 0, zoomed = false;
  const setCam = (s, x, y, ms) => {
    const seq = ++zoomSeq, B = document.body.style;
    // Fixed so the scaled body adds no scrollable overflow that scrollIntoView could scroll the page by.
    if (s !== 1) Object.assign(B, { position: 'fixed', inset: '0', transformOrigin: '0 0' });
    B.transition = ms ? `transform ${ms}ms cubic-bezier(.65,0,.35,1)` : 'none';
    B.transform = `translate(${x}px,${y}px) scale(${s})`; zoomed = s !== 1;
    return new Promise(res => setTimeout(() => {
      // Even an identity transform makes body the containing block of fixed elements, so drop it once fully out.
      if (seq === zoomSeq && s === 1) Object.assign(B, { position: '', inset: '', transformOrigin: '', transform: '', transition: '' });
      res();
    }, ms));
  };
  // A re-injection must not inherit a zoom the previous overlay left on body.
  if (document.body.style.transform) setCam(1, 0, 0, 0);
  const resetCam = () => { const seq = zoomSeq; if (document.body.style.transform) setTimeout(() => { if (seq === zoomSeq) setCam(1, 0, 0, 0); }, 460); };
  const visible = async (el) => {
    let r = el.getBoundingClientRect();
    if (zoomed) {
      const x = r.left + r.width / 2, y = r.top + r.height / 2;
      if (x >= 0 && x <= innerWidth && y >= 0 && y <= innerHeight) return;
      await api.zoom(); r = el.getBoundingClientRect();
    }
    if (r.top < 50 || r.bottom > innerHeight - 10) {
      el.scrollIntoView({ block: 'center', behavior: 'smooth' });
      // Smooth scrolls start a few frames late and outlast any fixed delay: wait for movement, then for two still samples.
      let last = el.getBoundingClientRect().top, moved = false, still = 0;
      for (let i = 0; i < 60; i++) {
        await new Promise(res => setTimeout(res, 50)); const t = el.getBoundingClientRect().top;
        if (t !== last) { moved = true; still = 0; } else if ((moved || i > 6) && ++still >= 2) break;
        last = t;
      }
    }
  };
  // The ring follows its element every frame, so a scroll or reflow after ring() cannot leave it outlining empty space.
  // The cursor lives in untransformed coordinates and is drawn through the camera, so it stays on its spot as the camera moves.
  let ringEl = null, ringPad = 6, cx = -40, cy = -40, move = null;
  const frame = (now) => {
    if (ringEl?.isConnected) {
      const r = ringEl.getBoundingClientRect();
      Object.assign(ring.style, { left: r.left - ringPad + 'px', top: r.top - ringPad + 'px', width: r.width + ringPad * 2 + 'px', height: r.height + ringPad * 2 + 'px' });
    }
    if (move) {
      const t = Math.min(1, (now - move.t0) / move.ms), e = t < .5 ? 4 * t ** 3 : 1 - (-2 * t + 2) ** 3 / 2;
      // The bump overshoots past the target near the end and returns to 0 at t = 1, so the cursor settles onto it.
      const u = e + move.over * Math.sin(Math.PI * t) ** 2 * t * t, a = (1 - u) ** 2, b = 2 * (1 - u) * u, c = u * u;
      cx = a * move.x0 + b * move.qx + c * move.x1; cy = a * move.y0 + b * move.qy + c * move.y1;
      if (t === 1) { move.done(); move = null; }
    }
    const p = cam().transformPoint({ x: cx, y: cy });
    cur.style.left = p.x + 'px'; cur.style.top = p.y + 'px';
    requestAnimationFrame(frame);
  };
  requestAnimationFrame(frame);
  const moveTo = (x1, y1) => new Promise(done => {
    const dx = x1 - cx, dy = y1 - cy, dist = Math.hypot(dx, dy), bend = (Math.random() < .5 ? -1 : 1) * (.08 + Math.random() * .14);
    move?.done();
    move = { x0: cx, y0: cy, x1, y1, qx: cx + dx / 2 - dy * bend, qy: cy + dy / 2 + dx * bend, over: .2 + Math.random() * .1,
      ms: window.__fast ? 100 : Math.min(1000, 350 + dist * .55), t0: performance.now(), done };
  });
  // A hidden ring snaps to its target; a visible one glides there, then tracks with no position transition so it never trails a scroll.
  let glide, glideEnd = 0;
  const showRing = (place) => {
    const hidden = ring.style.opacity !== '1';
    ring.style.transition = hidden ? 'opacity .3s' : '';
    place(); if (hidden) void ring.offsetWidth;
    ring.style.opacity = 1;
    glideEnd = Date.now() + (hidden ? 0 : 500);
    clearTimeout(glide); glide = setTimeout(() => { ring.style.transition = 'opacity .3s'; }, hidden ? 0 : 500);
  };
  const find = (q) => {
    if (q instanceof Element) return q;
    if (typeof q === 'string' && q.startsWith('text=')) {
      const t = q.slice(5).trim();
      const pick = (sel) => [...document.querySelectorAll(sel)].filter(e => e.offsetParent !== null && !e.closest('#demo-root'));
      const is = (e) => (e.innerText || e.value || '').trim() === t;
      // Controls first: a wrapper div whose only text is "Save" precedes its button in document order.
      const all = pick('button,a,[role=tab],[role=button],label,li,span,div,td,th,h1,h2,h3,input,select');
      return pick('button,a,[role=tab],[role=button],[role=menuitem],[role=option],input,select').find(is) || all.find(is) || all.find(e => (e.innerText || '').trim().startsWith(t));
    }
    return typeof q === 'string' ? document.querySelector(q) : q;
  };
  // One body observer per key, kept across re-injections, so repeating a call or a scene never stacks them.
  const watchers = (window.__demoWatch ||= {});
  const watch = (key, fn) => { watchers[key]?.disconnect(); fn(); (watchers[key] = new MutationObserver(fn)).observe(document.body, { subtree: true, childList: true, characterData: true }); };
  const logCap = (kind, a, b = '') => { try { const l = JSON.parse(localStorage.__caps || '[]'); l.push({ t: Date.now(), kind, a: String(a).replace(/<[^>]+>/g, ''), b: String(b).replace(/<[^>]+>/g, '') }); localStorage.__caps = JSON.stringify(l); } catch (e) {} };
  const bg = '<div class="grid"></div><div class="blob b1"></div><div class="blob b2"></div>';
  let keyTimer;
  const api = {
    sleep, find, icon,
    async caption(text, sub = '', ic = 'lightbulb') {
      if (!text) { cap.classList.remove('on'); return; }
      if (cap.classList.contains('on')) { cap.classList.remove('on'); await sleep(260); }
      cap.querySelector('.ic').innerHTML = ic ? icon(ic, 26) : ''; cap.querySelector('.ic').style.display = ic ? '' : 'none';
      cap.querySelector('.tx').innerHTML = `<b>${text}</b>` + (sub ? `<small>${sub}</small>` : '');
      void cap.offsetWidth; cap.classList.add('on'); logCap('caption', text, sub);
    },
    // Speaks narration line `key` (from __voice.js): resolves when it ends, so start it, act, then await it.
    say(key) {
      const s = (window.__voice || {})[key];
      if (s == null) throw new Error('no voice line: ' + key + ' (inject __voice.js after running video.py voice)');
      logCap('voice', key); return sleep(s * 1000);
    },
    step(label, n = '') {
      if (!label) { chip.classList.remove('on'); return; }
      chip.querySelector('.n').innerHTML = n === '' ? icon('star', 13) : n; chip.querySelector('.t').textContent = label; chip.classList.add('on');
    },
    progress(f) { prog.style.width = Math.max(0, Math.min(1, f)) * 100 + '%'; },
    showStage(html) { stage.innerHTML = bg + `<div class="wrap">${html}</div>`; stage.classList.remove('on'); void stage.offsetWidth; stage.classList.add('on'); },
    hideStage() { stage.classList.remove('on'); logCap('stage', ''); },
    intro(h, p, chips = [], cta = '') {
      const c = chips.map((x, i) => (i ? `<span class="arr in" style="animation-delay:${0.9 + i * .25 - .12}s">${icon('chevron-right', 22)}</span>` : '') +
        `<div class="c in" style="animation-delay:${0.9 + i * .25}s">${icon(x[0], 26)}${x[1]}</div>`).join('');
      cap.classList.remove('on'); chip.classList.remove('on'); api.unring(); resetCam(); logCap('card', h, p);
      api.showStage(`<div class="logo in" style="animation-delay:.1s">${logo}</div><h1 class="in" style="animation-delay:.3s">${h}</h1>` +
        `<p class="in" style="animation-delay:.55s">${p}</p>` + (c ? `<div class="chips">${c}</div>` : '') +
        (cta ? `<div class="cta in" style="animation-delay:${1 + chips.length * .25}s">${cta}</div>` : ''));
    },
    async chapter(n, title, sub, ic, ms = 2800, kick = '') {
      cap.classList.remove('on'); api.unring(); resetCam(); logCap('chapter', (kick || 'Step ' + n) + ' · ' + title, sub);
      const num = n === null ? '' : `<div class="num in" style="animation-delay:.05s">${String(n).padStart(2, '0')}<span>${String(n).padStart(2, '0')}</span></div>`;
      api.showStage(`<div class="chap">${num}<div><div class="icon in">${icon(ic, 64)}</div></div>` +
        `<div><div class="kick in" style="animation-delay:.3s">${kick || 'Step ' + n}</div><h1 class="in" style="animation-delay:.42s">${title}</h1><p class="in" style="animation-delay:.6s">${sub}</p><div class="bar2 in" style="animation-delay:.75s"></div></div></div>`);
      await sleep(ms); api.hideStage(); await sleep(450);
    },
    async ring(q, pad = 6, tag = '') {
      const el = find(q); if (!el) { ring.style.opacity = 0; return null; }
      await visible(el);
      ring.querySelector('.tag').textContent = tag;
      showRing(() => { ringEl = el; ringPad = pad; const r = el.getBoundingClientRect(); Object.assign(ring.style, { left: r.left - pad + 'px', top: r.top - pad + 'px', width: r.width + pad * 2 + 'px', height: r.height + pad * 2 + 'px' }); });
      return el;
    },
    ringRect(r, tag = '') {
      ringEl = null; ring.querySelector('.tag').textContent = tag;
      showRing(() => Object.assign(ring.style, { left: r.left + 'px', top: r.top + 'px', width: r.width + 'px', height: r.height + 'px' }));
    },
    unring() { ringEl = null; ring.style.opacity = 0; },
    async point(q) {
      const el = find(q); if (!el) return null;
      await visible(el); const r = el.getBoundingClientRect();
      const p = cam().inverse().transformPoint({ x: r.left + r.width / 2, y: r.top + r.height / 2 });
      await moveTo(p.x, p.y); await sleep(window.__fast ? 50 : 120 + Math.random() * 180); return el;
    },
    // Eases the camera toward `q` (no target: back to 1), keeping the zoomed page over the whole viewport.
    async zoom(q, scale = 1.6, ms = 900) {
      if (window.__fast) ms = 0;
      // Let a ring finish gliding first: a glide's CSS transition would trail the moving target.
      await new Promise(r => setTimeout(r, Math.max(0, glideEnd - Date.now())));
      if (q == null) return document.body.style.transform ? setCam(1, 0, 0, ms) : undefined;
      const el = find(q); if (!el) throw new Error('not found: ' + q);
      await visible(el);
      const r = el.getBoundingClientRect(), m = cam().inverse();
      const a = m.transformPoint({ x: r.left, y: r.top }), b = m.transformPoint({ x: r.right, y: r.bottom });
      // Centre the element on each axis it fits on; on one it overflows (a full-width row), frame its start, where its label is.
      const fit = (lo, hi, V) => Math.min(0, Math.max(V - scale * V, (hi - lo) * scale <= V - 64 ? V / 2 - scale * (lo + hi) / 2 : 32 - scale * lo));
      return setCam(scale, fit(a.x, b.x, innerWidth), fit(a.y, b.y, innerHeight), ms);
    },
    async click(q) {
      const el = await api.point(q); if (!el) throw new Error('not found: ' + q);
      const r = el.getBoundingClientRect();
      const p = document.createElement('div'); p.className = 'demo-click';
      p.style.left = r.left + r.width / 2 + 'px'; p.style.top = r.top + r.height / 2 + 'px';
      root.appendChild(p); setTimeout(() => p.remove(), 700); logCap('click', '');
      el.click(); await sleep(400); return el;
    },
    async type(q, text, delay = 60) {
      // el.click() doesn't focus, and d.key sends to the focused element (a field's own Ctrl+Enter handler, say).
      const el = await api.click(q); el.focus();
      const setter = Object.getOwnPropertyDescriptor(el.tagName === 'TEXTAREA' ? HTMLTextAreaElement.prototype : HTMLInputElement.prototype, 'value').set;
      setter.call(el, ''); el.dispatchEvent(new Event('input', { bubbles: true }));
      for (const ch of String(text)) {
        setter.call(el, el.value + ch); el.dispatchEvent(new Event('input', { bubbles: true }));
        await sleep(delay * (.6 + Math.random() * .8) + (/[\s.,;:!?]/.test(ch) ? delay * (.8 + Math.random()) : 0));
      }
      el.dispatchEvent(new Event('change', { bubbles: true })); return el;
    },
    // Presses a shortcut (`'n'`, `'v'`, `{ key: 'M', ctrlKey: true, shiftKey: true }`) and shows it as a keycap.
    // gitura's shortcuts listen on window, so a synthetic keydown from the focused element reaches them.
    async key(k, label) {
      const o = typeof k === 'string' ? { key: k } : k;
      const caps = label ? [label] : [o.ctrlKey && 'Ctrl', o.altKey && 'Alt', o.shiftKey && 'Shift', o.key.length === 1 ? o.key.toUpperCase() : o.key].filter(Boolean);
      keycap.innerHTML = caps.map(c => `<kbd>${c}</kbd>`).join(''); keycap.classList.add('on');
      clearTimeout(keyTimer); keyTimer = setTimeout(() => keycap.classList.remove('on'), 1400);
      const t = document.activeElement || document.body;
      logCap('click', '', 'key');
      t.dispatchEvent(new KeyboardEvent('keydown', { bubbles: true, cancelable: true, ...o }));
      t.dispatchEvent(new KeyboardEvent('keyup', { bubbles: true, cancelable: true, ...o }));
      await sleep(400);
    },
    dialog() { return [...document.querySelectorAll('[role=dialog]')].pop(); },
    btn(text, root = document) { return [...root.querySelectorAll('button,a,[role=tab],[role=menuitem],[role=option]')].filter(b => b.offsetParent && !b.closest('#demo-root')).find(b => b.innerText.trim() === text); },
    async waitText(t, ms = 20000) { for (let i = 0; i < ms / 250 && !document.body.innerText.includes(t); i++) await sleep(250); return document.body.innerText.includes(t); },
    async need(t, ms = 45000) { if (!(await api.waitText(t, ms))) throw new Error('missing: ' + t); },
    css(text, id = 'demo-extra') {
      let s = document.getElementById(id); if (!s) { s = document.createElement('style'); s.id = id; document.head.appendChild(s); }
      s.textContent = text;
    },
    // On-screen only: rewrites matching text wherever it appears, now and after every re-render.
    replaceText(pattern, value) {
      const fix = () => { const w = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT); let t; while ((t = w.nextNode())) { if (t.nodeValue.search(pattern) >= 0) t.nodeValue = t.nodeValue.replace(pattern, value); } };
      watch('text:' + pattern, fix);
    },
  };
  window.__demo = api;
  window.__S = window.__S || {};
  // Card-only scenes: cards cover the whole screen, so a re-shot card splices into any video seamlessly.
  window.__S.card = async (d, L, h, p, chips = [], cta = '', ms = 6000) => { d.intro(h, p, chips, cta); await sleep(ms); };
  window.__S.chapterCard = async (d, L, n, title, sub, ic, ms = 2800, kick = '') => { await d.chapter(n, title, sub, ic, ms, kick); };
  // preview_evaluate times out at 15 s, so scenes run detached and are polled via __scene / __log.
  // __run('ch4') or __run(['ch4', 'ch5', …], ...args): a list plays in order within one clip.
  window.__run = (names, ...args) => {
    window.__scene = 'running'; window.__log = [];
    const L = (m) => window.__log.push(m);
    // The recording's first frame lags preview_recording_start by up to a second: `video.py save` finds this magenta
    // flash in the video and shifts the clip's log by the difference, so narration lands on the frame it was logged at.
    const sync = async () => { const m = document.createElement('div'); m.style.cssText = 'position:fixed;left:0;top:0;width:48px;height:48px;background:#f0f;z-index:2147483647'; root.appendChild(m);
      // Log once the flash is painted, not when it is added: a busy first frame can paint a few hundred ms late.
      await new Promise(r => requestAnimationFrame(() => requestAnimationFrame(r))); logCap('sync', ''); await sleep(300); m.remove(); };
    (async () => { await sync(); for (const n of [].concat(names)) { L('▶ ' + n); await window.__S[n](api, L, ...args); } })()
      .then(() => { window.__scene = 'done'; }, (e) => { setCam(1, 0, 0, 0); window.__scene = 'error: ' + e.message + ' after ' + window.__log.slice(-1); });
    return 'started';
  };
  return 'ok';
})()
