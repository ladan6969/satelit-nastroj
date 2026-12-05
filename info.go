// E2 Studio (dříve CANAL+ a picony, 8. 11. 2026): program pro Windows s oknem v prohlížeči na 127.0.0.1, který přes SSH
// spravuje přijímač s Enigma2 – Fast Scan, picony, jména kanálů pro OSCam, editor kanálů a terminál.
// Moduly jsou v balíčcích (box, fastscan, picony, softcam, editor, terminal); tady je jen start, okno a spojení modulů.
package main

import (
	"bufio"
	"errors"
	"satelit-nastroj/box"
	"satelit-nastroj/editor"
	"satelit-nastroj/fastscan"
	"satelit-nastroj/picony"
	"satelit-nastroj/prubeh"
	"satelit-nastroj/softcam"
	"sort"
	"strconv"
	"strings"
)

var verze = "0.15.37" // var kvůli -ldflags -X (zkušební sestavení)
const nazev = "E2 Studio"

// ── stav přijímače ───────────────────────────────────────────────────────
func info() (map[string]any, error) {
	e := box.Etc()
	o, err := box.Prikaz(box.IVInfo + `echo "model=$(cat /etc/hostname 2>/dev/null)"
ei() { sed -n "s/^$1=//p" /usr/lib/enigma.info 2>/dev/null | head -n 1 | tr -d "'\""; }
echo "nazev=$(echo "$(ei displaybrand) $(ei displaymodel)" | sed 's/^ *//;s/ *$//')"
echo "image=$(ivinfo '' | cut -d'|' -f1 | cut -d' ' -f1)"
{ [ -f ` + e + `/userbouquet.SkylinkCzechRepublic.tv ] || [ -f ` + e + `/userbouquet.SkylinkCZ.tv ]; } && echo "cz=1"
{ [ -f ` + e + `/userbouquet.SkylinkSlovakRepublic.tv ] || [ -f ` + e + `/userbouquet.SkylinkSK.tv ]; } && echo "sk=1"
[ -x ` + fastscan.Skript + ` ] && echo "nazvy=1"
# složky piconů: existující + běžná místa, kde je Enigma hledá (i když ještě nejsou – uživatel 28. 11.: bez disku nešlo
# vybrat, kam picony dát); poslední pole 1 = složka zatím není, vytvoří se
K="/media/hdd/picon /media/usb/picon /media/mmc/picon"
for mp in $(awk '$1 ~ /^\/dev\// && $2 ~ /^\/media\// {print $2}' /proc/mounts); do K="$K $mp/picon"; done
K="$K /usr/share/enigma2/picon /picon"; B=" "
for d in $K; do
 c=$(readlink -f "$d" 2>/dev/null); [ -n "$c" ] || c=$d; case "$B" in *" $c "*) continue;; esac; B="$B$c "
 if [ -d "$d" ]; then
  n=$(ls -1 "$d" | wc -l); f=$(df -k "$d" | tail -1 | awk '{print $(NF-2)}'); z=$(ls -1 "$d".zaloha-*.tar.gz 2>/dev/null | wc -l)
  v=$(ls -1 "$d" | grep -m1 png); r=$(hexdump -s 16 -n 8 -e '8/1 "%u "' "$d/$v" 2>/dev/null || dd if="$d/$v" bs=1 skip=16 count=8 2>/dev/null | od -An -tu1 | tr -s ' ')
  echo "dir=$d|$n|$f|$z|$r|0"
 else
  [ "$d" = /picon ] && continue; p=${d%/picon}; [ -d "$p" ] || continue
  case "$d" in /media/*) grep -q " $p " /proc/mounts || continue;; esac
  echo "dir=$d|0|$(df -k "$p" | tail -1 | awk '{print $(NF-2)}')|0||1"
 fi
done
[ -d /media/hdd ] && echo "hdd=1"
for p in /proc/[0-9]*; do
 n=$(tr '\0' '\n' < $p/cmdline 2>/dev/null); case "$(echo "$n" | head -n 1)" in */oscam*|*/ncam*|oscam*|ncam*)
  d=$(echo "$n" | grep -A1 -E '^(-c|--config-dir)$' | tail -1); case "$d" in ""|-*) d=$(echo "$n" | sed -n 's/^--config-dir=//p;s/^-c//p' | head -n 1);; esac
  [ -n "$d" ] && echo "osc=$d|1";; esac
done
find / -xdev \( -path /proc -o -path /sys -o -path /dev -o -path /tmp -o -path /media -o -path /mnt \) -prune -o \( -name oscam.conf -o -name ncam.conf \) -print 2>/dev/null | head -n 12 | while read f; do echo "osc=$(dirname "$f")|0"; done
find /media /mnt -maxdepth 5 \( -name oscam.conf -o -name ncam.conf \) 2>/dev/null | head -n 8 | while read f; do echo "osc=$(dirname "$f")|0"; done
S=/etc/enigma2/settings
B=/usr/lib/enigma2/python/Plugins/SystemPlugins/FastScan
# OBRAZ_V1: čerstvý image nemá stažený seznam balíků (opkg update) – pak Fast Scan nabídnout, instalace seznam stáhne
if opkg list-installed 2>/dev/null | grep -qi fastscan || [ -d $B ]; then echo "fs_ma=1"; elif opkg list 2>/dev/null | grep -qi '^enigma2-plugin-systemplugins-fastscan' || [ -z "$(ls /var/lib/opkg/lists/ 2>/dev/null)" ]; then echo "fs_feed=1"; fi
grep -qE '^config\.Nims\.[0-9]+\..*(=235$|\.235\.)' $S 2>/dev/null && echo "s235=1"
if [ -d $B ] && ! grep -qiE "^config.(misc.fastscan|plugins.FastScan).auto=false" $S 2>/dev/null; then echo "fastscan=1"; fi`)
	if err != nil && o == "" {
		return nil, errors.New("přijímač na příkazy neodpovídá")
	}
	m := map[string]any{"cz": false, "sk": false, "nazvy": false}
	dirs := []map[string]any{}
	osc := []map[string]any{}
	bylo := map[string]int{}
	sc := bufio.NewScanner(strings.NewReader(o))
	for sc.Scan() {
		k, v, ok := strings.Cut(sc.Text(), "=")
		if !ok {
			continue
		}
		switch k {
		case "model", "image", "nazev": // NAZEV_MODELU_V1: celý název modelu (displaybrand + displaymodel)
			m[k] = v
		case "cz", "sk", "nazvy", "hdd", "fastscan", "fs_ma", "fs_feed", "s235":
			m[k] = true
		case "osc":
			d, b, _ := strings.Cut(v, "|")
			d = strings.TrimRight(d, "/")
			if d == "" {
				continue
			}
			if i, ok := bylo[d]; ok {
				if b == "1" {
					osc[i]["bezi"] = true
				}
				continue
			}
			bylo[d] = len(osc)
			osc = append(osc, map[string]any{"cesta": d, "bezi": b == "1"})
		case "dir":
			p := strings.Split(v, "|")
			if len(p) < 5 {
				continue
			}
			n, _ := strconv.Atoi(p[1])
			fr, _ := strconv.Atoi(p[2])
			z, _ := strconv.Atoi(p[3])
			w, h := 0, 0
			if b := strings.Fields(p[4]); len(b) == 8 {
				a, _ := strconv.Atoi(b[2])
				c, _ := strconv.Atoi(b[3])
				w = a*256 + c
				a, _ = strconv.Atoi(b[6])
				c, _ = strconv.Atoi(b[7])
				h = a*256 + c
			}
			dirs = append(dirs, map[string]any{"cesta": p[0], "pocet": n, "volnoMB": fr / 1024, "zaloh": z, "sirka": w, "vyska": h, "nova": len(p) > 5 && p[5] == "1"})
		}
	}
	m["dirs"] = dirs
	sort.SliceStable(osc, func(i, j int) bool { return osc[i]["bezi"].(bool) && !osc[j]["bezi"].(bool) })
	m["oscamy"] = osc
	fastscan.Info(m)
	return m, nil
}

// Volby úprav z okna programu (pole odpovídají JSON z index.html)
type Volby struct {
	Srvid        bool
	OscamDir     string
	Srvid2       bool // SRVID2_NOVY_V1: vytvořit oscam.srvid2, i když ještě není
	InstalovatFS bool
	ProviderFS   string
	FastScan     bool
	FS           fastscan.Volby
	Nazvy        bool
	Cz, Sk       string
	Picony       bool
	Rozliseni    string
	Styl         string
	Rozsah       string
	Dir          string
	Zaloha       bool
}

// uprav provede zaškrtnuté úpravy v pořadí Fast Scan → názvy → picony → srvid.
func uprav(v Volby, p *prubeh.Prubeh) error {
	var err error
	if v.InstalovatFS {
		err = fastscan.Instaluj(v.ProviderFS, p)
	}
	fastscan.ZacniBeh()
	// FS_INSTALACE_VSE_V1 (30. 11. 2026, uživatel: „fastscan bez pomocníka nainstaluje jen první provider“): po instalaci
	// pluginu dřív jen jeden sken (ProviderFS) a další zaškrtnuté země se přeskočily – teď stejně jako u nainstalovaného
	if err == nil && v.InstalovatFS && len(v.FS.Zeme) == 0 {
		fastscan.Spust(p)
		fastscan.UklidPoSkenu(p)
	} else if err == nil && (v.FastScan || v.InstalovatFS) {
		for _, z := range v.FS.Zeme { // FS_VYBER_V1: každá zaškrtnutá země zvlášť a v pořadí, jako ruční Fast Scan v přijímači
			f := v.FS
			f.Posk = z
			if err = fastscan.Nastav(f, p); err != nil {
				break
			}
			fastscan.Spust(p)
		}
		if err == nil {
			fastscan.UklidPoSkenu(p)
		}
		if err == nil && len(v.FS.Zeme) > 1 { // FS_PORADI_V1: přehledy zemí nahoru ve zvoleném pořadí
			var tv, ra []string
			for _, z := range v.FS.Zeme {
				tv = append(tv, fastscan.SouborPrehledu(z)+".tv")
				ra = append(ra, fastscan.SouborPrehledu(z)+".radio")
			}
			if e := editor.Nahoru("tv", tv); e != nil {
				p.Zapis("Pořadí přehledů se nepodařilo upravit: " + e.Error())
			} else {
				editor.Nahoru("radio", ra)
				o := []string{}
				for _, z := range v.FS.Zeme {
					o = append(o, fastscan.Jmeno(z))
				}
				p.Zapis("Přehledy nahoře v pořadí: " + strings.Join(o, ", ") + ".")
			}
		}
	}
	if err == nil && v.Nazvy {
		err = fastscan.Prejmenuj(v.Cz, v.Sk, p)
	}
	if err == nil && v.Picony {
		err = picony.Spustit(picony.Volby{Rozliseni: v.Rozliseni, Styl: v.Styl, Rozsah: v.Rozsah, Dir: v.Dir, Zaloha: v.Zaloha}, p)
	}
	if err == nil && v.Srvid {
		err = softcam.Nahraj(v.OscamDir, v.Srvid2, p)
	}
	return err
}
