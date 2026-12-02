package balicky

// Úprava konfigurace emulátorů (28. 11. 2026, uživatel: „možnost editovat emulátory“): složky OSCamu/NCamu (z běžícího
// procesu i obvyklých míst), jejich soubory v editoru, záloha původního souboru před první změnou, log.

import (
	"errors"
	"regexp"
	"sort"
	"strings"

	"satelit-nastroj/box"
	"satelit-nastroj/soubory"
)

type SlozkaEmu struct {
	Cesta   string   `json:"cesta"`
	Bezi    bool     `json:"bezi"`
	Soubory []string `json:"soubory"`
	Log     string   `json:"log,omitempty"`
}

const hledejEmu = `for p in /proc/[0-9]*; do
 n=$(tr '\0' '\n' < $p/cmdline 2>/dev/null); case "$(basename "$(echo "$n" | head -n 1)")" in oscam*|ncam*)
  d=$(echo "$n" | grep -A1 -E '^(-c|--config-dir)$' | tail -1); case "$d" in ""|-*) d=$(echo "$n" | sed -n 's/^--config-dir=//p;s/^-c//p' | head -n 1);; esac
  [ -n "$d" ] && echo "B $d";; esac
done
for f in /etc/init.d/softcam.* /etc/init.d/cardserver.*; do [ -f "$f" ] || continue; case "$f" in *.None) continue;; esac
 d=$(tr ' \t' '\n\n' < "$f" | grep -A1 -E '^(-c|--config-dir)$' | grep -vE '^(-c|--config-dir|--)$' | head -n 1); case "$d" in /*) echo "N $d";; esac
done
for f in $(find /etc/tuxbox /etc /usr/keys /var/keys /var/tuxbox -maxdepth 3 \( -name oscam.conf -o -name ncam.conf -o -name CCcam.cfg -o -name newcamd.list \) 2>/dev/null | head -n 20); do echo "N $(dirname $f)"; done
true`

var reSoubor = regexp.MustCompile(`^[A-Za-z0-9._+-]{1,80}$`)

// Konfigurace najde složky emulátorů a jejich soubory.
func Konfigurace() ([]SlozkaEmu, error) {
	o, err := box.Prikaz(hledejEmu)
	if err != nil && o == "" {
		return nil, errors.New("přijímač neodpovídá")
	}
	poradi, bezi := []string{}, map[string]bool{}
	for _, r := range strings.Split(o, "\n") {
		k, d, ok := strings.Cut(strings.TrimSpace(r), " ")
		d = strings.TrimRight(d, "/")
		if !ok || !box.PlatnaSlozka(d) {
			continue
		}
		if _, byl := bezi[d]; !byl {
			poradi = append(poradi, d)
			bezi[d] = false
		}
		if k == "B" {
			bezi[d] = true
		}
	}
	sort.SliceStable(poradi, func(i, j int) bool { return bezi[poradi[i]] && !bezi[poradi[j]] })
	out := []SlozkaEmu{}
	for _, d := range poradi {
		s := SlozkaEmu{Cesta: d, Bezi: bezi[d], Soubory: []string{}}
		l, _ := box.Prikaz(`cd "` + d + `" && for f in *; do [ -f "$f" ] && echo "$f"; done | head -n 80`)
		for _, f := range strings.Fields(l) {
			if reSoubor.MatchString(f) && !strings.HasSuffix(f, ".pred-e2studio") && !strings.HasSuffix(f, ".e2s-part") {
				s.Soubory = append(s.Soubory, f)
			}
		}
		s.Log = logEmu(d)
		out = append(out, s)
	}
	return out, nil
}

// logEmu: cesta k logu podle „logfile =“ v oscam.conf/ncam.conf (0 = vypnutý)
func logEmu(d string) string {
	o, _ := box.Prikaz(`grep -hiE '^[[:space:]]*logfile[[:space:]]*=' "` + d + `/oscam.conf" "` + d + `/ncam.conf" 2>/dev/null | head -n 1 | cut -d= -f2-`)
	o = strings.TrimSpace(strings.SplitN(o, ";", 2)[0])
	switch {
	case o == "0" || strings.EqualFold(o, "stdout") || strings.EqualFold(o, "syslog"):
		return ""
	case o == "":
		if x, _ := box.Prikaz(`for f in /tmp/oscam.log /var/log/oscam.log /tmp/ncam.log /var/log/ncam.log; do [ -f $f ] && echo $f && break; done`); strings.TrimSpace(x) != "" {
			return strings.TrimSpace(x)
		}
		return ""
	}
	if box.PlatnaSlozka(o) {
		return o
	}
	return ""
}

func platnaKonf(c string) bool {
	return box.PlatnaSlozka(c) && reSoubor.MatchString(c[strings.LastIndex(c, "/")+1:])
}

func CtiKonf(c string) (string, error) {
	if !platnaKonf(c) {
		return "", errors.New("neplatný soubor")
	}
	return soubory.CtiText("box", c)
}

// UlozKonf: před první změnou zazálohuje původní soubor (<soubor>.pred-e2studio), pak uloží.
func UlozKonf(c, obsah string) error {
	if !platnaKonf(c) {
		return errors.New("neplatný soubor")
	}
	box.Prikaz(`[ -f "` + c + `" ] && [ ! -f "` + c + `.pred-e2studio" ] && cp -p "` + c + `" "` + c + `.pred-e2studio"`)
	return soubory.UlozText("box", c, obsah)
}

// VratKonf vrátí soubor ze zálohy před první změnou.
func VratKonf(c string) error {
	if !platnaKonf(c) {
		return errors.New("neplatný soubor")
	}
	o, _ := box.Prikaz(`[ -f "` + c + `.pred-e2studio" ] && cp -p "` + c + `.pred-e2studio" "` + c + `" && echo OK`)
	if !strings.Contains(o, "OK") {
		return errors.New("záloha tohoto souboru není (program ho ještě neměnil)")
	}
	return nil
}

// Log: posledních 300 řádků logu emulátoru
func Log(c string) (string, error) {
	if !box.PlatnaSlozka(c) {
		return "", errors.New("neplatná cesta logu")
	}
	o, err := box.Prikaz(`tail -n 300 "` + c + `" 2>&1`)
	if err != nil {
		return "", errors.New("log nejde přečíst: " + box.Zkrat(o))
	}
	return o, nil
}
