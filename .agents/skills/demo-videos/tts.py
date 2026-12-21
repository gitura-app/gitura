# /// script
# requires-python = "==3.11.*"
# dependencies = ["chatterbox-tts", "openai-whisper", "setuptools<81", "truststore"]
# ///
"""Chatterbox voice-over worker for `video.py voice`; runs in its own uv environment (torch, CUDA).

Reads a JSON job file: {"ref": voice reference wav or null, "jobs": [{"parts", "outs", "voice": {"exaggeration", "cfg_weight", "seed", "sps"}}]}.
A job's parts (one narration entry split at its [pause]s) are read as one take, then cut between the parts at Whisper's word
timestamps into one clip each; when no take cuts cleanly, each part is voiced on its own.
Each take is transcribed back with Whisper and re-generated with the next seed when a word is wrong, its pace is clearly off
"sps" (syllables a second), or a statement ends on a rising pitch, which makes it sound like a question.
"""
import difflib, json, re, sys
import truststore

truststore.inject_into_ssl()  # uv's Python ships its own CA bundle; a proxy CA is only in the system store
import librosa, numpy as np, torch, torchaudio, whisper
from chatterbox.tts import ChatterboxTTS

TRIES = 6
RISE = 3.0  # semitones a statement's last quarter may sit above the rest; Chatterbox's uptalk on lists measures 4-7
PACE, PACE_WARN = 1.2, 1.5  # syllables/s off "sps" that re-roll a take / still warn; tighter flattens natural pace variation
QUIET = -35  # dB below the take's loudest 20 ms that counts as silence; a cut goes mid-way through the longest such gap
NUMBERS = {w: str(i) for i, w in enumerate('zero one two three four five six seven eight nine ten eleven twelve'.split())}


def syllables(s):
    """Vowel groups per word, less a silent final e: rough, but steadier than word counts for pacing."""
    n = 0
    n += len(re.findall(r'\d', s))  # bin codes like A2-02 are read digit by digit
    for w in re.findall(r"[a-z']+", s.lower()):
        g = len(re.findall(r'[aeiouy]+', w))
        n += max(1, g - (w.endswith('e') and not w.endswith(('le', 'ee')) and g > 1))
    return n


def spoken(s):
    """Letters and digits only, so Whisper's spelling choices ("2" for "two", "A1-0-1", "apart") still match."""
    return ''.join(NUMBERS.get(w, w) for w in re.sub(r'[^a-z0-9]+', ' ', s.lower().replace("'", '')).split())


def end_rise(y):
    """Semitones the last quarter of voicing (16 kHz audio) sits above the rest, with octave-error frames dropped."""
    f0, voiced, prob = librosa.pyin(y, fmin=60, fmax=400, sr=16000, frame_length=1024, hop_length=160)
    f = f0[voiced & (prob > 0.3)]
    if len(f) < 40:
        return 0.0
    med = np.median(f); f = f[(f > med * 0.6) & (f < med * 1.75)]
    n = max(8, len(f) // 4)
    return float(12 * np.log2(np.median(f[-n:]) / np.median(f[:-n])))


def split(y, words, parts):
    """16 kHz sample offsets cutting take y between its parts, mid-way through the quiet gap between the two heard
    words either side; None when a boundary doesn't fall between two cleanly heard words or isn't silent there."""
    words, heard, starts = [w for w in words if spoken(w['word'])], '', []
    for w in words:
        starts.append(len(heard)); heard += spoken(w['word'])
    m = difflib.SequenceMatcher(None, spoken(' '.join(parts)), heard, autojunk=False)
    pos = {a + i: b + i for a, b, n in m.get_matching_blocks() for i in range(n)}
    db = 10 * np.log10(np.convolve(y ** 2, np.ones(320) / 320, 'same') + 1e-12)  # 20 ms mean power around each sample
    cuts, b = [], 0
    for p in parts[:-1]:
        b += len(spoken(p))
        h = pos.get(b)
        if h is None or pos.get(b - 1) != h - 1 or h not in starts:
            return None
        prev, nxt = words[starts.index(h) - 1], words[starts.index(h)]
        # Whisper's word edges are often 0.1-0.2 s off, so search a little past them.
        lo = max(int((min(prev['end'], nxt['start']) - 0.15) * 16000), cuts[-1] + 1 if cuts else 1)
        hi = min(int((max(prev['end'], nxt['start']) + 0.15) * 16000), len(y) - 1)
        if hi <= lo:
            return None
        quiet = db[lo:hi] < db.max() + QUIET
        if not quiet.any():
            return None
        s, e = max(np.flatnonzero(np.diff(np.r_[0, quiet, 0])).reshape(-1, 2), key=lambda r: r[1] - r[0])
        cuts.append(lo + (s + e) // 2)
    return cuts


def takes(parts, v):
    """Best of TRIES takes of the parts read as one, as (score, [wav per part], heard, miss, off, rise); None when there
    are several parts and no take cuts cleanly between them."""
    text, best = ' '.join(parts), None
    want, syl = spoken(text), syllables(text)
    for k in range(TRIES):
        torch.manual_seed(v['seed'] + k)
        wav = tts.generate(text, exaggeration=v['exaggeration'], cfg_weight=v['cfg_weight'])
        y = torchaudio.functional.resample(wav, tts.sr, 16000)[0].numpy()
        r = asr.transcribe(y, fp16=device == 'cuda', word_timestamps=len(parts) > 1)
        at = split(y, [w for s in r['segments'] for w in s['words']], parts) if len(parts) > 1 else []
        if at is None:
            continue
        b16 = [0, *at, len(y)]
        b = [round(x * tts.sr / 16000) for x in b16[:-1]] + [wav.shape[-1]]
        score = difflib.SequenceMatcher(None, want, spoken(r['text'])).ratio()
        # A few syllables are too short to measure pace.
        off = abs(syl / (wav.shape[-1] / tts.sr) - v['sps']) if syl >= 8 else 0
        rise = max(0.0 if p.rstrip().endswith('?') else end_rise(y[s:e]) for p, s, e in zip(parts, b16, b16[1:]))
        miss = max(0, off - PACE) + max(0, rise - RISE) / 3
        if best is None or (score, -miss) > (best[0], -best[3]):
            clips = [wav[:, s:e].clone() for s, e in zip(b, b[1:])]
            fade = torch.linspace(0, 1, tts.sr // 100)  # 10 ms at each cut, so a breath cut mid-way can't click
            for c in clips[1:]:
                c[:, :len(fade)] *= fade
            for c in clips[:-1]:
                c[:, -len(fade):] *= fade.flip(0)
            best = (score, clips, r['text'], miss, off, rise)
        if score == 1 and miss == 0:
            break
    return best


spec = json.load(open(sys.argv[1]))
device = 'cuda' if torch.cuda.is_available() else 'cpu'
tts, asr = ChatterboxTTS.from_pretrained(device=device), whisper.load_model('small.en', device=device)
if spec.get('ref'):
    tts.prepare_conditionals(spec['ref'])  # generate() keeps these conditionals and only swaps in each job's exaggeration
for job in spec['jobs']:
    parts, v = job['parts'], job['voice']
    best = takes(parts, v)
    if best is None:
        print(f'no take of "{" ".join(parts)}" cut cleanly at its pauses; voicing each part on its own', file=sys.stderr)
    wavs = []
    for ps, best in [(parts, best)] if best else [([p], takes([p], v)) for p in parts]:
        text = ' '.join(ps)
        if best[0] < 1:
            print(f'⚠ best of {TRIES} takes heard "{best[2].strip()}" for "{text}"', file=sys.stderr)
        elif best[4] > PACE_WARN:
            print(f'⚠ best of {TRIES} takes is {best[4]:.1f} syllables/s off pace: "{text}"', file=sys.stderr)
        elif best[5] > RISE:
            print(f'⚠ best of {TRIES} takes still ends {best[5]:.1f} semitones up, like a question: "{text}"', file=sys.stderr)
        wavs += best[1]
    for out, wav in zip(job['outs'], wavs):
        torchaudio.save(out, wav, tts.sr)
        print('voiced', out, file=sys.stderr, flush=True)
