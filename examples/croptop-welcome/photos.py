"""Make the welcome posts' photographs and the two films made from them.

Usage: python3 photos.py <picked.json> <print-size dir>
picked.json maps post keys to Cleveland Museum of Art Open Access (CC0) photographs; the print-size
directory holds <accession>.jpg for the Muybridge and Marey plates. Every photograph gets the same tone
as the cards: levels from the 2nd to 98th percentile, lifted shadows, warm paper white.
"""
import json, subprocess, sys, tempfile
from pathlib import Path
from PIL import Image

root = Path(__file__).parent
picked = json.loads(Path(sys.argv[1]).read_text()); prints = Path(sys.argv[2])
PAPER = (246, 244, 238)

def tone(im):
    g = im.convert('L'); hist = g.histogram(); n = sum(hist)
    def pct(p):
        acc = 0
        for v, c in enumerate(hist):
            acc += c
            if acc >= n * p: return v
    lo, hi = pct(.02), pct(.98)
    lut = [min(1, max(0, (v - lo) / max(1, hi - lo))) * .84 + .1 for v in range(256)]
    return Image.merge('RGB', [g.point([round(l * c + 3) for l in lut]) for c in PAPER])

def save(im, path, size=1100):
    im = tone(im); im.thumbnail((size, size)); im.save(path, quality=78, optimize=True, progressive=True)

(root / 'photo').mkdir(exist_ok=True)
src = Path(sys.argv[1]).parent
for key, p in picked.items(): save(Image.open(src / p['src']), root / 'photo' / f'{key}.jpg', 900)
(root / 'photo' / 'credits.json').write_text(json.dumps({k: {f: p[f] for f in ('title', 'by', 'date', 'link')} for k, p in picked.items()}, indent=1))

def ffmpeg(*args): subprocess.run(['ffmpeg', '-y', '-loglevel', 'error', *args], check=True)

# Video: Muybridge's "Dread" trotting, front and rear cameras side by side, twelve exposures each, looped.
plate = Image.open(prints / '1978.97.jpg')
cols = [(200, 690), (705, 1195), (1210, 1700), (1715, 2210), (2225, 2710), (2725, 3220)]
rows = [(215, 920), (975, 1680), (1735, 2360), (2430, 3050)]
cw, ch = 470, 600
cell = lambda r, c: plate.crop((cols[c][0] + 8, rows[r][0] + 8, cols[c][0] + 8 + cw, rows[r][0] + 8 + ch))
with tempfile.TemporaryDirectory() as tmp:
    for i in range(12):
        frame = Image.new('RGB', (cw * 2 + 24, ch), (0, 0, 0))
        frame.paste(cell(i // 6, i % 6), (0, 0)); frame.paste(cell(2 + i // 6, i % 6), (cw + 24, 0))
        tone(frame).save(f'{tmp}/f{i:02}.png')
        if i == 0: tone(frame).resize((482, 300)).save(root / 'media' / 'dread-trotting.jpg', quality=80)
    ffmpeg('-framerate', '8', '-stream_loop', '5', '-i', f'{tmp}/f%02d.png', '-t', '8', '-vf', 'scale=720:-2,hqdn3d=3:3:0:0,format=yuv420p',
           '-c:v', 'libx264', '-preset', 'veryslow', '-crf', '31', '-level', '5.1', '-x264-params', 'ref=13:keyint=96:bframes=0:scenecut=0', '-movflags', '+faststart', '-an', str(root / 'media' / 'dread-trotting.mp4'))

# Film: a slow pan along Marey's herons, over the film's existing twelve-second soundtrack.
with tempfile.TemporaryDirectory() as tmp:
    tone(Image.open(prints / '2009.349.jpg')).save(f'{tmp}/herons.png')
    Image.open(f'{tmp}/herons.png').crop((0, 160, 1900, 1229)).resize((640, 360)).save(root / 'media' / 'herons.jpg', quality=80)
    ffmpeg('-loop', '1', '-framerate', '24', '-i', f'{tmp}/herons.png', '-i', str(root / 'media' / 'paper-sun.mp4'),
           '-map', '0:v', '-map', '1:a', '-t', '12', '-vf', "crop=1900:1069:(in_w-1900)*t/12:160,scale=960:540,hqdn3d=3:3:2:2,format=yuv420p",
           '-c:v', 'libx264', '-preset', 'veryslow', '-crf', '30', '-c:a', 'copy', '-movflags', '+faststart', str(root / 'media' / 'herons.mp4'))
