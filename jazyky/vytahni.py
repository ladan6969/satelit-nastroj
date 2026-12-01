#!/usr/bin/env python3
# JAZYKY_V1: vytáhne české texty (index.html, web/*.js, Go hlášky) do jazyky/texty.json – podklad pro slovník web/sk.json
import re, glob, json, html
CZ = re.compile(r'[ěščřžýáíéúůňťďĚŠČŘŽÝÁÍÉÚŮŇŤĎ]')
SLOVO = re.compile(r'[A-Za-zÀ-ž]{3}')
out = {}
def pridej(t, zdroj):
    for f in re.split(r'%[-+ #0-9.]*[a-zA-Z]|\\n|\\t', t):   # Go/printf proměnné a \n dělí na části
        f = html.unescape(f)
        if len(f.strip()) < 3 or not SLOVO.search(f): continue
        if not (CZ.search(f) or ' ' in f.strip()): continue
        if zdroj != 'html' and re.search(r'^[#/]|^\.[a-z]|[{}<>=;]|^\w+\(|https?:|\$\(|\w+\.\w+\(', f.strip()): continue
        out.setdefault(f, zdroj)
h = open('web/index.html').read()
body = re.sub(r'<script>[\s\S]*?</script>|<style>[\s\S]*?</style>', '', h)
for x in re.split(r'<[^>]+>', body): pridej(x.strip(), 'html')
for a in re.findall(r'(?:title|placeholder|alt)="([^"]+)"', body): pridej(a, 'html')
js = ''.join(re.findall(r'<script>([\s\S]*?)</script>', h))
for f in ['web/sprava.js', 'web/editor.js', 'web/image.js']: js += open(f).read()
js = re.sub(r'^\s*//.*$', '', js, flags=re.M)
for m in re.finditer(r"'((?:[^'\\\n]|\\.)*)'|\"((?:[^\"\\\n]|\\.)*)\"", js):
    t = (m.group(1) if m.group(1) is not None else m.group(2)).replace("\\'", "'").replace('\\"', '"')
    if '<' in t:   # kousky HTML v JS
        for x in re.split(r'<[^>]+>', t): pridej(x, 'js')
    else: pridej(t, 'js')
for f in glob.glob('**/*.go', recursive=True):
    if f.endswith('_test.go'): continue
    src = re.sub(r'//.*', '', open(f).read())
    for m in re.finditer(r'"((?:[^"\\\n]|\\.)*)"|`([^`]*)`', src):
        t = m.group(1) if m.group(1) is not None else ''
        if m.group(2) is not None:
            if '\n' in m.group(2): continue   # shell skripty
            t = m.group(2)
        t = t.replace('\\"', '"')
        if CZ.search(t): pridej(t, 'go')
json.dump(out, open('jazyky/texty.json', 'w'), ensure_ascii=False, indent=0)
print(len(out), 'textů,', sum(len(k.split()) for k in out), 'slov')
