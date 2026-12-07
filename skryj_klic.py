#!/usr/bin/env python3
"""Pro sestavit.sh: z ~/.config/e2studio/picony_klice (řádky „číslo hex_klíč“, platí poslední) vypíše
„číslo hex(klíč XOR maska)“ – maska stejná jako v picony/podpis.go. Klíč sám do repozitáře nikdy nejde."""
import os, sys
MASKA = b"e2s/picony\x00\x17\x9c\xd3\x41\x08\xee\x5a\x2b\x90\x7c\x13\xf4\x66\x0d\xb8\x29\x51\xca\x84\x3e\x07"
p = os.path.expanduser("~/.config/e2studio/picony_klice")
if not os.path.exists(p):
    sys.exit(0)
r = [x.split() for x in open(p) if x.strip() and not x.startswith("#")]
cid, k = r[-1][0], bytes.fromhex(r[-1][1])
print(cid, bytes(b ^ MASKA[i % len(MASKA)] for i, b in enumerate(k)).hex())
