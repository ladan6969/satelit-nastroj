#!/usr/bin/env python3
# JAZYKY_V1: sloučí přeložené části sk1–4.json do web/sk.json (jen klíče, které jsou v texty.json; nepřeložené vynechá)
import json, glob, re, sys
texty = json.load(open('texty.json'))
sk = {}
for f in sorted(glob.glob('sk[0-9]*.json')) + sorted(glob.glob('sk-doplnek*.json')):
    sk.update(json.load(open(f)))
chybi = [k for k in texty if k not in sk]
dopl = {}
for f in sorted(glob.glob('sk-doplnek*.json')): dopl.update(json.load(open(f)))
vyst = {k: v for k, v in sk.items() if (k in texty or k in dopl) and v and v != k}
# kontrola mezer na krajích (fragmenty se skládají)
spatne = [k for k, v in vyst.items() if (k[:1].isspace() != v[:1].isspace()) or (k[-1:].isspace() != v[-1:].isspace())]
json.dump(vyst, open('../web/sk.json', 'w'), ensure_ascii=False, indent=0, sort_keys=True)
print('slovník', len(vyst), '| bez překladu', len(chybi), '| špatné okraje', len(spatne))
for k in chybi[:15]: print('  CHYBÍ', repr(k))
for k in spatne[:10]: print('  OKRAJ', repr(k), '->', repr(vyst[k]))
