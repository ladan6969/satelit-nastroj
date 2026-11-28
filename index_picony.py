#!/usr/bin/env python3
"""Vytvoří index.json s nabídkou sestavených balíků piconů. Použití: index_picony.py SLOZKA ZAKLAD_URL"""
import json, os, sys
d, z = sys.argv[1], sys.argv[2].rstrip('/')
a = [{"name": f, "browser_download_url": f"{z}/{f}", "size": os.path.getsize(os.path.join(d, f))}
     for f in sorted(os.listdir(d)) if f.endswith('.ipk')]
json.dump({"vydani": "2026-11-09", "assets": a}, open(os.path.join(d, 'index.json'), 'w'), indent=1)
print(len(a), 'balíků,', sum(x['size'] for x in a) // 1048576, 'MB')
