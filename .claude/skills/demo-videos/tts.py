# /// script
# requires-python = "==3.11.*"
# dependencies = ["chatterbox-tts", "openai-whisper", "setuptools<81", "truststore"]
# ///
"""Chatterbox voice-over worker for `video.py voice`; runs in its own uv environment (torch, CUDA).

Reads a JSON job file: {"jobs": [{"text", "out", "voice": {"exaggeration", "cfg_weight", "seed", "sps"}}]}.
Each line is transcribed back with Whisper and re-generated with the next seed when a word is wrong, its pace is off "sps"
(syllables a second), or a statement ends on a rising pitch, which makes it sound like a question.
"""
import difflib, json, re, sys
import truststore

truststore.inject_into_ssl()  # uv's Python ships its own CA bundle; a proxy CA is only in the system store
import librosa, numpy as np, torch, torchaudio, whisper
from chatterbox.tts import ChatterboxTTS

TRIES = 6
RISE = 3.0  # semitones a statement's last quarter may sit above the rest; Chatterbox's uptalk on lists measures 4-7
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


spec = json.load(open(sys.argv[1]))
device = 'cuda' if torch.cuda.is_available() else 'cpu'
tts, asr = ChatterboxTTS.from_pretrained(device=device), whisper.load_model('small.en', device=device)
for job in spec['jobs']:
    want, best, v, syl = spoken(job['text']), None, job['voice'], syllables(job['text'])
    question = job['text'].rstrip().endswith('?')
    for k in range(TRIES):
        torch.manual_seed(v['seed'] + k)
        wav = tts.generate(job['text'], exaggeration=v['exaggeration'], cfg_weight=v['cfg_weight'])
        y = torchaudio.functional.resample(wav, tts.sr, 16000)[0].numpy()
        heard = asr.transcribe(y, fp16=device == 'cuda')['text']
        score = difflib.SequenceMatcher(None, want, spoken(heard)).ratio()
        # Pace varies a lot between takes; a few syllables are too short to measure it.
        off = abs(syl / (wav.shape[-1] / tts.sr) - v['sps']) if syl >= 8 else 0
        rise = 0.0 if question else end_rise(y)
        miss = max(0, off - 0.5) + max(0, rise - RISE) / 3
        if best is None or (score, -miss) > (best[0], -best[3]):
            best = (score, wav, heard, miss, off, rise)
        if score == 1 and miss == 0:
            break
    if best[0] < 1:
        print(f'⚠ best of {TRIES} takes heard "{best[2].strip()}" for "{job["text"]}"', file=sys.stderr)
    elif best[4] > 0.75:  # takes within 0.5 end the search early; warn only when clearly off
        print(f'⚠ best of {TRIES} takes is {best[4]:.1f} syllables/s off pace: "{job["text"]}"', file=sys.stderr)
    elif best[5] > RISE:
        print(f'⚠ best of {TRIES} takes still ends {best[5]:.1f} semitones up, like a question: "{job["text"]}"', file=sys.stderr)
    torchaudio.save(job['out'], best[1], tts.sr)
    print('voiced', job['out'], file=sys.stderr, flush=True)
