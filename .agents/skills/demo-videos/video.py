"""Cut, assemble and time demo/tutorial recordings. Run `python3 video.py -h`.

Work dir layout: <clip>.mp4 + <clip>_caps.json per recorded clip, and a cuts.json:
  {"videos": {"gitura-Demo": [["dA", "dA", 1.0, 36.0], ["dL", "dL", 0.3, -0.2]], "gitura-Clip-Merge": [["cM", "cM", 0.9, -0.2]]}}
Each part is [part name, clip, start s, end s]; an end <= 0 counts back from the clip's end.
An optional top-level "framed": ["gitura-Demo"] composites those titles with remotion/ (needs Node): the app in a window on the
card background, filling the frame during cards and chapters.

<title>.narration.json holds the spoken script. Audio-first videos key it by the scene's d.say('key') calls; older ones by the
logged caption/card text. Either way `script` and `voice` re-time it from the logs after any edit:
  {"_heading": "gitura — Demo",
   "intro": {"screen": "Title card", "say": "This is gitura, a desktop app for reviewing pull requests."},
   "files": {"screen": "Files tab", "say": "Every changed file, one key away."}}
A list adds rows "+" seconds after the caption (caption-keyed videos only). In "say", [pause] or [pause 1.2] is a beat of silence (default 0.6 s), and an
entry's "voice": {"exaggeration": 0.6} overrides VOICE for that row.
"""
import argparse, datetime, hashlib, json, os, random, re, subprocess, sys
from pathlib import Path

W, H, FPS = 1920, 1200, 30
MAX_HOLD, KEEP, XF = 6.0, 5.0, 0.4
# The recorder writes full-range yuvj420p; players treat untagged video as limited range and wash it out.
TV = 'setparams=range=tv:color_primaries=bt709:color_trc=bt709:colorspace=bt709'
COLOR = 'scale={}:{}:flags=lanczos:in_range=full:out_range=limited,format=yuv420p,' + TV
# Chatterbox settings the team picked by ear; voiced lines are cached under voice/ by text + these.
WPS = 2.8  # the voice's pace in words, for `script`'s line-length estimate
# sps: target syllables a second; tts.py re-rolls only takes clearly off it (PACE there), keeping natural take-to-take variation.
VOICE = {'exaggeration': 0.4, 'cfg_weight': 0.2, 'seed': 7, 'sps': 4.1}
VOICE_FX = ('highpass=f=80,equalizer=f=250:t=q:w=1:g=-2,equalizer=f=3500:t=q:w=1.2:g=2,deesser=i=0.4,'
            'acompressor=threshold=0.2:ratio=2.5:attack=15:release=200:knee=4,aecho=1:1:11|19|31|43|59|79:0.08|0.07|0.06|0.05|0.035|0.025')
# Fallbacks for <dir>/sfx/<kind>*: a mouse press and release, a soft key thock, a card whoosh; and each kind's level in dB.
SFX = {'click': ("anoisesrc=d=0.12:c=white:r=48000:s=1,highpass=f=1500,lowpass=f=7000,aeval='val(0)*if(lt(t,0.07),exp(-300*t),0.5*exp(-400*(t-0.07)))'", 0),
       'key': ("anoisesrc=d=0.1:c=pink:r=48000:s=2,highpass=f=200,lowpass=f=1500,aeval='0.8*val(0)*exp(-120*t)+0.2*sin(2*PI*230*t)*exp(-80*t)'", -3),
       'whoosh': ("anoisesrc=d=0.6:c=pink:r=48000:s=3,highpass=f=250,lowpass=f=2500,aeval='val(0)*if(lt(t,0.38),pow(t/0.38,3),exp(-14*(t-0.38)))'", 0)}
PAUSE, PAUSE_S, MAX_SILENCE = re.compile(r'\[pause(?: ([0-9.]+))?\]'), 0.6, 3.0
ENC = ['-c:v', 'libx264', '-preset', 'slow', '-tune', 'stillimage', '-pix_fmt', 'yuv420p',
       '-color_range', 'tv', '-colorspace', 'bt709', '-color_primaries', 'bt709', '-color_trc', 'bt709']


def dur(p):
    return float(subprocess.check_output(['ffprobe', '-v', 'error', '-show_entries', 'format=duration', '-of', 'csv=p=0', str(p)]))


def size(p):
    """W×H for desktop recordings; any other shape (a phone-sized tab) keeps its own size."""
    w, h = map(int, subprocess.check_output(['ffprobe', '-v', 'error', '-select_streams', 'v', '-show_entries', 'stream=width,height', '-of', 'csv=p=0', str(p)]).split(b','))
    return (W, H) if w * H == h * W else (w // 2 * 2, h // 2 * 2)  # yuv420p needs even sides


def started_ms(iso):
    return datetime.datetime.fromisoformat(iso.replace('Z', '+00:00')).timestamp() * 1000


def freezes(p, a, b):
    out = subprocess.run(['ffmpeg', '-ss', str(a), '-t', str(b - a), '-i', str(p), '-vf', 'scale=640:-1,freezedetect=n=0.002:d=1.5', '-map', '0:v', '-f', 'null', '-'],
                         capture_output=True, text=True).stderr
    s = [float(x) + a for x in re.findall(r'freeze_start: ([0-9.]+)', out)]
    e = [float(x) + a for x in re.findall(r'freeze_end: ([0-9.]+)', out)]
    return list(zip(s, e + [b] * (len(s) - len(e))))


def keep_segments(p, a, b, spoken=()):
    """Shorten every still hold longer than MAX_HOLD to KEEP seconds, unless a narration line plays over the cut."""
    segs, cur = [], a
    for s, e in freezes(p, a, b):
        if e - s > MAX_HOLD and not any(x < e - 0.3 and y > s + KEEP for x, y in spoken):
            segs.append((cur, s + KEEP)); cur = max(s + KEEP, e - 0.3)
    if cur < b - 0.1:
        segs.append((cur, b))
    return segs


def spoken(d, clip):
    """(start, end) clip seconds of every d.say() line played while `clip` was recorded."""
    lp = d / 'voice' / 'lengths.json'
    lens = json.loads(lp.read_text()) if lp.exists() else {}
    log = json.loads((d / f'{clip}_caps.json').read_text()); s0 = started_ms(log['startedAt'])
    return [((c['t'] - s0) / 1000, (c['t'] - s0) / 1000 + lens.get(c['a'], 0)) for c in log['caps'] if c['kind'] == 'voice']


def sync_lag(video, caps, started_at):
    """(seconds the first frame came after started_at, video second the flash's last frame shows) from __run's magenta flash; Nones without one."""
    sync = next((c['t'] for c in caps if c['kind'] == 'sync'), None)
    if sync is None:
        return None, None
    out = subprocess.run(['ffmpeg', '-t', '15', '-i', str(video), '-vf', 'crop=iw/40:ih/40:0:0,format=gbrp,showinfo', '-f', 'null', '-'], capture_output=True, text=True).stderr
    ts = [float(t) for t, g, b, r in re.findall(r'pts_time:([0-9.]+).*?mean:\[(\d+) (\d+) (\d+)\]', out) if int(g) < 80 and int(b) > 180 and int(r) > 180]
    if not ts:
        return None, None
    end = ts[0]
    for t in ts[1:]:
        if t - end > 0.2:
            break
        end = t
    return ts[0] - (sync - started_ms(started_at)) / 1000, end


def render(d, name, clip, a, b):
    src = d / f'{clip}.mp4'
    out, stamp = d / f'_{name}.mp4', d / f'_{name}.key'
    # An edit re-encodes only the parts whose cut, source or spoken spans changed.
    st, sp = src.stat(), spoken(d, clip)
    key = f'{clip}|{a}|{b}|{st.st_size}|{st.st_mtime_ns}|{COLOR}|{MAX_HOLD}|{KEEP}|{FPS}|{ENC}|{sp}'
    if out.exists() and stamp.exists() and stamp.read_text() == key:
        print(name, 'cached', file=sys.stderr)
        return out
    b = b if b > 0 else dur(src) + b
    segs = keep_segments(src, a, b, sp)
    (d / f'_{name}_segs.json').write_text(json.dumps(segs))
    print(name, [(round(x, 1), round(y, 1)) for x, y in segs], file=sys.stderr)
    fc = ''.join(f'[0:v]trim={x}:{y},setpts=PTS-STARTPTS,fps={FPS}[s{i}];' for i, (x, y) in enumerate(segs))
    fc += ''.join(f'[s{i}]' for i in range(len(segs))) + f'concat=n={len(segs)}:v=1:a=0,' + COLOR.format(*size(src)) + '[v]'
    subprocess.run(['ffmpeg', '-v', 'error', '-y', '-i', str(src), '-filter_complex', fc, '-map', '[v]', *ENC, '-crf', '12', str(out)], check=True)
    stamp.write_text(key)
    return out


def full_spans(d, parts, total):
    """[start, end] seconds on the final clock of every full-screen card or chapter, each up to the next `stage` (hideStage)
    or the end of its part, whichever comes first: a cut can drop the `stage` row, and a re-shot card never logs one."""
    ends, spans = seams(d, parts) + [total], []
    for t, c in timeline(d, parts)[0]:
        if spans and spans[-1][1] is None and t >= spans[-1][2]:
            spans[-1][1] = spans[-1][2]
        if c['kind'] in ('card', 'chapter') and not (spans and spans[-1][1] is None):
            a = 0.0 if t < 1.5 else t
            spans.append([a, None, next((e for e in ends if e > a), total)])
        elif c['kind'] == 'stage' and spans and spans[-1][1] is None:
            spans[-1][1] = t
    return [[a, b if b is not None else end] for a, b, end in spans]


def frame(d, title, parts, raw, out):
    """Composite raw onto the branded background in a window that fills the frame during cards (remotion/)."""
    rd = Path(__file__).with_name('remotion')
    if not (rd / 'node_modules').is_dir():
        subprocess.run(['npm', 'ci', '--no-audit', '--no-fund'], cwd=rd, check=True)
    n = round(dur(raw) * FPS)
    props = d / f'_{title}-props.json'
    props.write_text(json.dumps({'src': raw.name, 'fps': FPS, 'width': W, 'height': H, 'durationInFrames': n, 'full': full_spans(d, parts, n / FPS)}))
    cmd = ['npx', 'remotion', 'render', 'src/index.ts', 'Framed', str(out.resolve()), f'--props={props.resolve()}', f'--public-dir={d.resolve()}',
           '--codec=h264', '--crf=18', '--pixel-format=yuv420p', '--color-space=bt709', '--image-format=png', '--log=warn']
    subprocess.run(cmd, cwd=rd, check=True)


def build(d, title, parts, framed=False):
    files = [render(d, *p) for p in parts]
    ds = [dur(f) for f in files]
    inputs = sum((['-i', str(f)] for f in files), [])
    fc, prev, t = '', '[0:v]', 0
    for i in range(1, len(files)):
        t += ds[i - 1] - XF
        fc += f'{prev}[{i}:v]xfade=transition=fade:duration={XF}:offset={t:.3f}[x{i}];'
        prev = f'[x{i}]'
    total = sum(ds) - XF * (len(ds) - 1)
    fc += f'{prev}fade=t=in:st=0:d=0.4,fade=t=out:st={total - 0.6:.3f}:d=0.6,{TV}[v]'
    out, small = d / f'{title}.mp4', d / f'{title}-small.mp4'
    raw = d / f'_{title}-raw.mp4' if framed else out
    subprocess.run(['ffmpeg', '-v', 'error', '-y', *inputs, '-filter_complex', fc, '-map', '[v]', *ENC, '-crf', '18', '-movflags', '+faststart', str(raw)], check=True)
    if framed:
        frame(d, title, parts, raw, out)
    subprocess.run(['ffmpeg', '-v', 'error', '-y', '-i', str(out), '-vf', f'scale=trunc(iw*3/8)*2:-2:flags=lanczos,{TV}', *ENC, '-crf', '24', '-movflags', '+faststart', str(small)], check=True)
    for f in (out, small):
        print(f, subprocess.check_output(['ffprobe', '-v', 'error', '-show_entries', 'stream=color_range:format=duration,size', '-of', 'compact=p=0', str(f)]).decode().strip())


def timeline(d, parts):
    """Caption log entries mapped onto the assembled video's clock."""
    offs, off = [], 0.0
    for name, *_ in parts:
        offs.append(off); off += dur(d / f'_{name}.mp4') - XF
    rows = []
    for clip in dict.fromkeys(p[1] for p in parts):
        log = json.loads((d / f'{clip}_caps.json').read_text()); s0 = started_ms(log['startedAt'])
        for c in log['caps']:
            t, shown = (c['t'] - s0) / 1000, set()
            for (name, c2, start, end), o in zip(parts, offs):
                # A caption logged just before a cut opens the part, unless an earlier part cut elsewhere already
                # shows it; one logged well before it belongs to a span the cut dropped (a re-taken chapter).
                lead = 1.5 if not shown or (start, end) in shown else 0
                if c2 != clip or t < start - lead:
                    continue
                pos = 0.0
                for a, b in json.loads((d / f'_{name}_segs.json').read_text()):
                    if t < b:
                        rows.append((o + pos + max(0.0, t - a), c)); shown.add((start, end)); break
                    pos += b - a
    rows.sort(key=lambda r: r[0])
    # A splice logs the same card in both clips' logs; keep the later one. One log entry reused by two parts is deliberate.
    rows = [r for i, r in enumerate(rows) if r[1]['kind'] in ('click', 'stage') or not any(q[1] is not r[1] and q[1]['a'] == r[1]['a'] and 0 < q[0] - r[0] < 2 for q in rows[i + 1:])]
    return rows, off + XF


def fmt(t):
    t = round(t)
    return f'{t // 60}:{t % 60:02d}'


def seams(d, parts):
    t, out = 0.0, []
    for name, *_ in parts[:-1]:
        t += dur(d / f'_{name}.mp4') - XF
        out.append(t + XF / 2)
    return out


def frames(video, times, out):
    """Contact sheet of single frames at the given seconds, 4 across."""
    if not times:
        sys.exit('frames: no seams in a one-part video; pass the seconds to grab')
    ins, fc = [], ''
    for i, t in enumerate(times):
        ins += ['-ss', f'{t:.2f}', '-i', str(video)]
        fc += f"[{i}:v]trim=end_frame=1,scale=480:-1,drawtext=text='{t:.1f}s':x=5:y=5:fontsize=20:fontcolor=red:box=1[f{i}];"
    layout = '|'.join(f'{(k % 4) * 480}_{(k // 4) * 300}' for k in range(len(times)))
    if len(times) > 1:
        fc += ''.join(f'[f{i}]' for i in range(len(times))) + f'xstack=inputs={len(times)}:layout={layout}:fill=black[out]'
    else:
        fc = fc.replace('[f0];', '[out]')  # xstack needs at least two inputs
    subprocess.run(['ffmpeg', '-v', 'error', '-y', *ins, '-filter_complex', fc, '-map', '[out]', '-frames:v', '1', str(out)], check=True)
    print(out)


def narration(d, title, parts):
    """<title>.narration.json on the final clock: sections of (t, screen, say, voice overrides) rows, and the video length."""
    nar = json.loads((d / f'{title}.narration.json').read_text())
    rows, total = timeline(d, parts)
    used, sections = set(), [['', []]]
    chapters = any(c['kind'] == 'chapter' for _, c in rows)
    audio_first = any(c['kind'] == 'voice' for _, c in rows)
    for t, c in rows:
        if c['kind'] == 'chapter':
            sections.append([c['a'], []])
        elif chapters and c['kind'] == 'card':
            sections.append(['Intro' if len(sections) == 1 else 'Outro', []])
        if c['kind'] in ('click', 'stage') or audio_first != (c['kind'] == 'voice'):
            continue
        entry = nar.get(c['a'])
        if entry is None:
            print(f'⚠ no narration for {c["kind"]} "{c["a"]}" at {fmt(t)}', file=sys.stderr)
            entry = {'screen': c['a'], 'say': f'TODO ({c["b"]})'}
        used.add(c['a'])
        for e in (entry if isinstance(entry, list) else [entry]):
            sections[-1][1].append((t + e.get('+', 0), e['screen'], e['say'], e.get('voice', {})))
    for k in nar.keys() - used - {'_heading'}:
        print(f'⚠ narration key "{k}" matched no caption or d.say()', file=sys.stderr)
    return nar, sections, total


def flat_rows(sections):
    return sorted((r for _, rs in sections for r in rs), key=lambda r: r[0])


def write_script(d, title, parts):
    nar, sections, total = narration(d, title, parts)
    flat = flat_rows(sections)
    # Audio-first videos hold each beat for its measured line, and `voice` reports real overruns; estimating adds noise.
    audio_first = any(c['kind'] == 'voice' for _, c in timeline(d, parts)[0])
    for (t, _, say, _), nxt in zip([] if audio_first else flat, [r[0] for r in flat[1:]] + [total]):
        bits = PAUSE.split(re.sub(r'[*`]', '', say))
        need = len(' '.join(bits[::2]).split()) / WPS + sum(float(g or PAUSE_S) for g in bits[1::2])
        if need > nxt - t + 0.5:
            print(f'⚠ {fmt(t)} needs {need:.1f}s to read, has {nxt - t:.1f}s', file=sys.stderr)
    out = [f"# {nar.get('_heading', title)} ({fmt(total)}) narration script", '',
           f'Timestamps are where each line starts in `{title}.mp4`. Each line fits before the next timestamp at the voice-over pace (about {WPS} words a second). Words in **bold** are UI names as the screen shows them; *(pause)* marks a beat of silence.', '']
    for name, rs in sections:
        if not rs:
            continue
        if name:
            out += [f'## {name}', '']
        out += ['| Time | On screen | Narration |', '| --- | --- | --- |'] + [f'| {fmt(t)} | {sc} | {PAUSE.sub('*(pause)*', say)} |' for t, sc, say, _ in rs] + ['']
    path = d / f'{title}-script.md'
    path.write_text('\n'.join(out))
    print(path)


def speakable(say):
    return re.sub(r'\s*→\s*', ', then ', re.sub(r'[*`]', '', say)).strip()


def segments(say, over, vdir, jobs, ref=None):
    """One line as [[clip, seconds of silence after it], …], split at [pause]; queues the line in jobs unless all its clips
    exist. tts.py voices the whole line as one take and cuts it at the pauses; ref is voice-ref.wav's hash."""
    settings, bits, texts, segs = {**VOICE, **over}, PAUSE.split(speakable(say)), [], []
    for k, text in enumerate(bits[::2]):
        if text.strip():
            texts.append(text.strip()); segs.append([None, 0.0])
        if k < len(bits) // 2 and segs:
            segs[-1][1] += float(bits[2 * k + 1] or PAUSE_S)
    # A one-part line without a reference keeps its pre-split cache key, so existing voice/ clips stay valid.
    h = hashlib.sha1(json.dumps([texts[0] if len(texts) == 1 else texts, settings, *([ref] if ref else [])]).encode()).hexdigest()[:12]
    for i, s in enumerate(segs):
        s[0] = vdir / (f'{h}.wav' if len(segs) == 1 else f'{h}-{i}.wav')
    if not all(s[0].exists() for s in segs):
        jobs[h] = {'parts': texts, 'outs': [str(s[0]) for s in segs], 'voice': settings}
    return segs


def voice(d, title, parts=None):
    """Voice <title>.narration.json with Chatterbox (tts.py) and write each line's length for d.say() (voice/lengths.json,
    __voice.js). Once <title>.mp4 is built, mix the lines, click sounds and room tone into it, and the same plus a music bed
    ducked under the voice (<dir>/music.*) into <title>-music.mp4. <dir>/voice-ref.wav, when present, is the voice to clone;
    <dir>/sfx/click*, key* and whoosh* replace the synthesised click, keypress and card sounds."""
    nar = json.loads((d / f'{title}.narration.json').read_text())
    vdir, ref = d / 'voice', d / 'voice-ref.wav'
    vdir.mkdir(exist_ok=True)
    jobs, firsts, rh = {}, {}, hashlib.sha1(ref.read_bytes()).hexdigest()[:12] if ref.exists() else None
    for k, v in nar.items():
        if k != '_heading':
            for i, e in enumerate(v if isinstance(v, list) else [v]):
                segs = segments(e['say'], e.get('voice', {}), vdir, jobs, rh)
                if i == 0:
                    firsts[k] = segs
    if jobs:
        spec = vdir / '_jobs.json'
        spec.write_text(json.dumps({'ref': str(ref.resolve()) if rh else None, 'jobs': list(jobs.values())}))
        env = dict(os.environ)
        if Path('/run/opengl-driver/lib').is_dir():  # NixOS keeps libcuda out of the default loader path
            env['LD_LIBRARY_PATH'] = '/run/opengl-driver/lib:' + env.get('LD_LIBRARY_PATH', '')
            env['TRITON_LIBCUDA_PATH'] = '/run/opengl-driver/lib'  # Whisper's word timestamps use Triton, which looks libcuda up with /sbin/ldconfig
        subprocess.run(['uv', 'run', '--script', str(Path(__file__).with_name('tts.py')), str(spec)], check=True, env=env)
    lp = vdir / 'lengths.json'
    lengths = {**(json.loads(lp.read_text()) if lp.exists() else {}), **{k: round(sum(dur(p) + g for p, g in ss), 2) for k, ss in firsts.items()}}
    lp.write_text(json.dumps(lengths, ensure_ascii=False, indent=1))
    (d / '__voice.js').write_text('window.__voice = ' + json.dumps(lengths, ensure_ascii=False) + ';\n')
    print(f'{title}: {len(firsts)} lines, {len(jobs)} voiced, lengths in {d / "__voice.js"}')
    if not parts or not (d / f'{title}.mp4').exists():
        return

    _, sections, total = narration(d, title, parts)
    rows, _ = timeline(d, parts)
    ins, fc, vo, end = [], '', [], 0.0
    lines = [(t, ' '.join(speakable(PAUSE.sub(' ', say)).split()), segments(say, over, vdir, jobs, rh)) for t, _, say, over in flat_rows(sections) if not say.startswith('TODO (')]
    for (t, text, segs), nxt in zip(lines, [x[0] for x in lines[1:]] + [total]):
        if t - end > MAX_SILENCE:
            print(f'⚠ {fmt(end)} {t - end:.1f}s of silence before "{text}"', file=sys.stderr)
        at = t
        for p, gap in segs:
            fc += f'[{len(vo)}:a]aresample=48000,adelay={round(at * 1000)}:all=1[a{len(vo)}];'
            vo.append(p); end, at = at + dur(p), at + dur(p) + gap
        if end > nxt + 0.3:
            print(f'⚠ {fmt(t)} runs {end - nxt:.1f}s into the next line: "{text}"', file=sys.stderr)
    if total - end > MAX_SILENCE + 1:
        print(f'⚠ {fmt(end)} {total - end:.1f}s of silence to the end', file=sys.stderr)
    sfx = {}
    for kind, (synth, _) in SFX.items():
        sfx[kind] = sorted(p for p in (d / 'sfx').glob(f'{kind}*') if p.is_file())
        if not sfx[kind]:
            p = vdir / f"_{kind}-{hashlib.sha1(synth.encode()).hexdigest()[:8]}.wav"
            if not p.exists():
                subprocess.run(['ffmpeg', '-v', 'error', '-y', '-f', 'lavfi', '-i', synth, str(p)], check=True)
            sfx[kind] = [p]
    events = [(t, 'whoosh' if c['kind'] != 'click' else 'key' if c['b'] == 'key' else 'click') for t, c in rows if c['kind'] in ('click', 'card', 'chapter')]
    clicks = [e for e in events if e[1] != 'whoosh']
    music = next(iter(sorted(d.glob('music.*'))), None)
    n, T, ST = len(vo), f'{total:.3f}', 'aformat=channel_layouts=stereo'
    ins = sum((['-i', str(p)] for p in vo), [])
    rng, seen = random.Random(0), {}
    for i, (t, kind) in enumerate(events):
        seen[kind] = seen.get(kind, -1) + 1
        rate = round(48000 * rng.uniform(0.96, 1.04))
        ins += ['-i', str(sfx[kind][seen[kind] % len(sfx[kind])])]
        fc += f'[{n + i}:a]aresample=48000,asetrate={rate},aresample=48000,volume={SFX[kind][1] + rng.uniform(-3, 3):.1f}dB,{ST},adelay={round(t * 1000)}:all=1[e{i}];'
    m = n + len(events)
    ins += ['-stream_loop', '-1', '-i', str(music)] if music else []
    fc += ''.join(f'[a{i}]' for i in range(n)) + f'amix=inputs={n}:normalize=0,{VOICE_FX},{ST},apad=whole_dur={T},loudnorm=I=-18:TP=-2,asplit=3[vA][vB][vK];'
    fc += f'aevalsrc=0:d={T}:s=48000,{ST}[e0z];[e0z]' + ''.join(f'[e{i}]' for i in range(len(events))) + f'amix=inputs={len(events) + 1}:normalize=0,volume=0.3,apad=whole_dur={T},asplit=2[cA][cB];'
    fc += f'anoisesrc=d={T}:c=brown:a=0.01:r=48000,lowpass=f=250,volume=0.3,{ST}[tone];'
    fc += '[vA][cA][tone]amix=inputs=3:normalize=0,loudnorm=I=-16:TP=-1.5:LRA=11[base];[vK]anullsink;'
    outs = ['-map', '[base]', '-ar', '48000', str(d / f'_voice_{title}.wav')]
    if music:
        fc = fc.replace('[vK]anullsink;', '')
        fc += (f'[{m}:a]atrim=0:{T},asetpts=N/SR/TB,aresample=48000,{ST},loudnorm=I=-30:TP=-6,afade=t=in:d=1.5,afade=t=out:st={total - 3:.3f}:d=3[mu];'
               '[mu][vK]sidechaincompress=threshold=0.015:ratio=6:attack=30:release=600[duck];'
               '[vB][cB][duck]amix=inputs=3:normalize=0,loudnorm=I=-16:TP=-1.5:LRA=11[mix]')
        outs += ['-map', '[mix]', '-ar', '48000', str(d / f'_voice_music_{title}.wav')]
    else:
        fc = fc.replace('asplit=3[vA][vB][vK]', 'asplit=2[vA][vB]').replace('[vK]anullsink;', '') + '[vB]anullsink;[cB]anullsink'
    fc = fc.rstrip(';')
    subprocess.run(['ffmpeg', '-v', 'error', '-y', *ins, '-filter_complex', fc, *outs], check=True)
    for track, suffix in [('_voice_', '')] + ([('_voice_music_', '-music')] if music else []):
        for size in ('', '-small'):
            video, out = d / f'{title}{size}.mp4', d / f'{title}{suffix}{size}.mp4'
            tmp = out.with_suffix('.tmp.mp4')
            subprocess.run(['ffmpeg', '-v', 'error', '-y', '-i', str(video), '-i', str(d / f'{track}{title}.wav'), '-map', '0:v', '-map', '1:a', '-c:v', 'copy',
                            '-c:a', 'aac', '-b:a', '192k', '-shortest', '-movflags', '+faststart', str(tmp)], check=True)
            tmp.replace(out)
            print(out, f'{len(lines)} lines, {len(clicks)} clicks')


def gif(video, out):
    # One palette for the whole clip: a UI recording has few colours, and per-frame palettes flicker on gradients.
    fc = 'fps=15,scale=min(960\\,iw/2):-1:flags=lanczos,split[a][b];[a]palettegen=stats_mode=diff[p];[b][p]paletteuse=dither=sierra2_4a'
    # Skip build's fade in and out, so the loop goes app frame to app frame instead of through black.
    subprocess.run(['ffmpeg', '-v', 'error', '-y', '-ss', '0.4', '-t', f'{dur(video) - 1.0:.3f}', '-i', str(video), '-filter_complex', fc, '-loop', '0', str(out)], check=True)
    print(out, f'{out.stat().st_size / 1e6:.1f} MB')


def main():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    sub = ap.add_subparsers(dest='cmd', required=True)
    s = sub.add_parser('save', help='copy a recording into the work dir and store its caption log (JSON array on stdin)')
    s.add_argument('dir'); s.add_argument('clip'); s.add_argument('recording'); s.add_argument('started_at')
    s = sub.add_parser('offsets', help="print a clip's captions in clip seconds, to pick cut points")
    s.add_argument('dir'); s.add_argument('clip')
    s = sub.add_parser('strip', help='12-frame contact sheet with timestamps, to find exact cut points')
    s.add_argument('dir'); s.add_argument('clip'); s.add_argument('start', type=float); s.add_argument('length', type=float)
    s = sub.add_parser('frames', help='contact sheet of a built video: both sides of every seam, or the given seconds')
    s.add_argument('dir'); s.add_argument('title'); s.add_argument('at', nargs='*', type=float)
    s = sub.add_parser('build', help='assemble the videos in cuts.json (+ -small copies)')
    s.add_argument('dir'); s.add_argument('only', nargs='*')
    s = sub.add_parser('times', help='raw caption table on the final clock, to draft <title>.narration.json (run after build)')
    s.add_argument('dir'); s.add_argument('only', nargs='*')
    s = sub.add_parser('script', help='write <title>-script.md from <title>.narration.json on the final clock (run after build)')
    s.add_argument('dir'); s.add_argument('only', nargs='*')
    s = sub.add_parser('voice', help='voice <title>.narration.json with Chatterbox: line lengths for d.say() before recording, the mixed track after build (needs uv and a GPU)')
    s.add_argument('dir'); s.add_argument('only', nargs='*')
    s = sub.add_parser('gif', help='<title>.gif from the built <title>.mp4 (960 px wide, 15 fps), for the silent feature clips')
    s.add_argument('dir'); s.add_argument('title', nargs='+')
    a = ap.parse_args()
    d = Path(a.dir)

    if a.cmd == 'save':
        subprocess.run(['cp', a.recording, str(d / f'{a.clip}.mp4')], check=True)
        caps = json.loads(sys.stdin.read() or '[]')
        started, (lag, flash_end) = a.started_at, sync_lag(d / f'{a.clip}.mp4', caps, a.started_at)
        if lag is not None:
            started = datetime.datetime.fromtimestamp(started_ms(started) / 1000 - lag, datetime.timezone.utc).isoformat()
        (d / f'{a.clip}_caps.json').write_text(json.dumps({'startedAt': started, 'lag': lag, 'flashEnd': flash_end, 'caps': caps}, ensure_ascii=False, indent=1))
        print(f'{a.clip}: {dur(d / f"{a.clip}.mp4"):.1f}s, {len(caps)} captions, ' + ('no sync flash found: log times may run up to 1 s early' if lag is None else f'first frame {lag:.2f}s late, log shifted'))
    elif a.cmd == 'offsets':
        log = json.loads((d / f'{a.clip}_caps.json').read_text()); s0 = started_ms(log['startedAt'])
        if log.get('flashEnd'):
            # The flash can stay on screen up to ~1 s, well past its logged 0.3 s; start the first part after this.
            print(f"{log['flashEnd']:7.1f}  flash    last magenta frame")
        for c in log['caps']:
            print(f"{(c['t'] - s0) / 1000:7.1f}  {c['kind']:8} {c['a']}")
        print(f"{dur(d / f'{a.clip}.mp4'):7.1f}  end")
    elif a.cmd == 'strip':
        out = d / f'strip_{a.clip}_{a.start:g}.png'
        vf = f"fps={12 / a.length:.4f},scale=320:-1,drawtext=text='%{{pts\\:hms\\:{a.start}}}':x=5:y=5:fontsize=22:fontcolor=red:box=1,tile=6x2"
        subprocess.run(['ffmpeg', '-v', 'error', '-y', '-ss', str(a.start), '-t', str(a.length), '-i', str(d / f'{a.clip}.mp4'), '-vf', vf, '-frames:v', '1', str(out)], check=True)
        print(out)
    elif a.cmd == 'frames':
        parts = json.loads((d / 'cuts.json').read_text())['videos'][a.title]
        at = a.at or [x for s0 in seams(d, parts) for x in (s0 - 0.35, s0 + 0.35)]
        frames(d / f'{a.title}.mp4', at, d / f'{a.title}.frames.png')
    elif a.cmd == 'voice':
        # Every narration is voiced, so a video not yet in cuts.json gets its line lengths before it is recorded.
        videos = json.loads((d / 'cuts.json').read_text())['videos'] if (d / 'cuts.json').exists() else {}
        for f in sorted(d.glob('*.narration.json')):
            if not a.only or f.name[:-15] in a.only:
                voice(d, f.name[:-15], videos.get(f.name[:-15]))
    elif a.cmd == 'gif':
        for title in a.title:
            gif(d / f'{title}.mp4', d / f'{title}.gif')
    else:
        cuts = json.loads((d / 'cuts.json').read_text())
        for title, parts in cuts['videos'].items():
            if a.only and title not in a.only:
                continue
            if a.cmd == 'build':
                build(d, title, parts, title in cuts.get('framed', ()))
            elif a.cmd == 'script':
                write_script(d, title, parts)
            else:
                rows, total = timeline(d, parts)
                print(f'## {title} ({int(total // 60)}:{total % 60:04.1f})\n\n| Time | On screen | Narration |\n| --- | --- | --- |')
                for t, c in (r for r in rows if r[1]['kind'] not in ('click', 'stage')):
                    print(f"| {fmt(t)} | {c['kind']}: {c['a']} | {c['b']} |")
                print()


if __name__ == '__main__':
    main()
