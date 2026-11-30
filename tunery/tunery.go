// Package tunery: nastavení satelitních tunerů – režim a družice na vstupech DiSEqC (28. 11. 2026, uživatel: „nevidím
// možnost nastavení družic – přepínačů“). Jen jednoduchý režim jako v přijímači (Nastavení → Tunery → Jednoduchý):
// nepoužito, jedna družice, toneburst A/B, DiSEqC A/B, DiSEqC A/B/C/D. Pokročilé režimy (advanced, motor, Unicable,
// propojení tunerů) se jen ukážou a nemění. Zápis: GUI se zastaví (init 4 – jinak by Enigma settings při vypnutí
// přepsala), upraví se config.Nims.N.[dvbs.]…, GUI se spustí (init 3). U FBC tunerů jdou nastavit jen ty se vstupem
// (první dva na čipu), ostatní se k nim připojují samy.
package tunery

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"satelit-nastroj/box"
)

type Druzice struct {
	Poz   int    `json:"poz"` // jako v settings: 0–3599 (západ = 3600 − x), 3601 = žádná
	Nazev string `json:"nazev"`
}

type Tuner struct {
	Cislo   int    `json:"cislo"`
	Nazev   string `json:"nazev"`
	Typ     string `json:"typ"`
	Rezim   string `json:"rezim"`   // nothing | simple | equal | loopthrough | jiný (jen čtení)
	Spojeno int    `json:"spojeno"` // equal/loopthrough: s kterým tunerem (connectedTo)
	Diseqc  string `json:"diseqc"`  // single | toneburst_a_b | diseqc_a_b | diseqc_a_b_c_d
	Vstupy  [4]int `json:"vstupy"`  // A–D, 3601 = žádná, 0 = výchozí (v settings nic)
	Upravit bool   `json:"upravit"`
	rezimy  string // Mode N: … z /proc/bus/nim_sockets
	Proc    string `json:"proc,omitempty"` // proč nejde upravit
}

type Stav struct {
	Tunery  []Tuner   `json:"tunery"`
	Druzice []Druzice `json:"druzice"`
}

const cteni = `cat /proc/bus/nim_sockets 2>/dev/null; echo "@@SET"
grep '^config\.Nims\.' /etc/enigma2/settings 2>/dev/null; echo "@@SAT"
grep -o '<sat [^>]*>' /etc/tuxbox/satellites.xml 2>/dev/null; echo "@@DVBS"
grep -ac 'dvbs' /usr/lib/enigma2/python/Components/NimManager.py* 2>/dev/null | head -n 1`

var reSock = regexp.MustCompile(`^NIM Socket (\d+):`)
var reSat = regexp.MustCompile(`name="([^"]*)".*position="(-?\d+)"`)
var reSat2 = regexp.MustCompile(`position="(-?\d+)".*name="([^"]*)"`)

func Cti() (*Stav, map[string]string, bool, error) {
	o, err := box.Prikaz(cteni)
	if err != nil && o == "" {
		return nil, nil, false, errors.New("přijímač neodpovídá")
	}
	cast := strings.SplitN(o, "@@SET", 2)
	if len(cast) < 2 {
		return nil, nil, false, errors.New("tunery nejde přečíst")
	}
	sock := cast[0]
	r2 := strings.SplitN(cast[1], "@@SAT", 2)
	set := map[string]string{}
	for _, l := range strings.Split(r2[0], "\n") {
		if k, v, ok := strings.Cut(strings.TrimSpace(l), "="); ok {
			set[k] = v
		}
	}
	var satTxt, dvbsTxt string
	if len(r2) == 2 {
		r3 := strings.SplitN(r2[1], "@@DVBS", 2)
		satTxt = r3[0]
		if len(r3) == 2 {
			dvbsTxt = r3[1]
		}
	}
	infix := strings.TrimSpace(dvbsTxt) != "" && strings.TrimSpace(dvbsTxt) != "0"
	for k := range set {
		if strings.Contains(k, ".dvbs.") {
			infix = true
		}
	}
	s := &Stav{Tunery: []Tuner{}, Druzice: []Druzice{}}
	bylo := map[int]bool{}
	for _, l := range strings.Split(satTxt, "\n") {
		var jm, p string
		if m := reSat.FindStringSubmatch(l); m != nil {
			jm, p = m[1], m[2]
		} else if m := reSat2.FindStringSubmatch(l); m != nil {
			p, jm = m[1], m[2]
		} else {
			continue
		}
		n, _ := strconv.Atoi(p)
		if n < 0 {
			n += 3600
		}
		if n < 0 || n > 3599 || bylo[n] {
			continue
		}
		bylo[n] = true
		s.Druzice = append(s.Druzice, Druzice{n, strings.ReplaceAll(jm, "&amp;", "&")})
	}
	sort.Slice(s.Druzice, func(i, j int) bool { return vychod(s.Druzice[i].Poz) > vychod(s.Druzice[j].Poz) })

	var t *Tuner
	fbc := 0
	hotovo := func() {
		if t == nil {
			return
		}
		// kombinované tunery: typ jen v řádcích „Mode N:DVB-S2X“ (uživatel 28. 11.: „kde jsou další tunery, když jich je víc“)
		if !strings.HasPrefix(t.Typ, "DVB-S") && strings.Contains(t.rezimy, "DVB-S") {
			t.Typ = "DVB-S2 (" + strings.TrimSpace(t.rezimy) + ")"
		}
		if t.Typ != "" && !strings.HasPrefix(t.Typ, "DVB-S") {
			t.Upravit, t.Proc, t.Rezim = false, "kabelový / pozemní tuner ("+strings.Join(strings.Fields(map[bool]string{true: t.rezimy, false: t.Typ}[t.rezimy != ""]), ", ")+") – nastav ho v přijímači", "jiny"
			s.Tunery = append(s.Tunery, *t)
		}
		if strings.HasPrefix(t.Typ, "DVB-S") {
			pref := fmt.Sprintf("config.Nims.%d.", t.Cislo)
			if infix {
				pref += "dvbs."
			}
			t.Rezim = set[pref+"configMode"]
			if t.Rezim == "" {
				t.Rezim = "simple"
			}
			t.Diseqc = set[pref+"diseqcMode"]
			if t.Diseqc == "" {
				t.Diseqc = "single"
			}
			for i, x := range []string{"A", "B", "C", "D"} {
				t.Vstupy[i], _ = strconv.Atoi(set[pref+"diseqc"+x])
			}
			t.Spojeno, _ = strconv.Atoi(set[pref+"connectedTo"])
			t.Upravit = true
			switch {
			case strings.Contains(t.Nazev, "FBC"):
				if fbc%8 >= 2 {
					t.Upravit, t.Proc = false, "Automaticky (propojený tuner FBC) – nastaví se sám podle tuneru se vstupem"
				}
				fbc++
			}
			if t.Upravit && t.Rezim != "simple" && t.Rezim != "nothing" && t.Rezim != "equal" && t.Rezim != "loopthrough" {
				t.Upravit, t.Proc = false, "v přijímači je nastavený pokročile ("+t.Rezim+") – měň ho v menu přijímače"
			}
			if t.Upravit && set[pref+"simpleDiSEqCSetVoltageTone"] == "" && strings.Contains(t.Diseqc, "positioner") {
				t.Upravit, t.Proc = false, "motor – měň v menu přijímače"
			}
			s.Tunery = append(s.Tunery, *t)
		}
		t = nil
	}
	for _, l := range strings.Split(sock, "\n") {
		l = strings.TrimSpace(l)
		if m := reSock.FindStringSubmatch(l); m != nil {
			hotovo()
			n, _ := strconv.Atoi(m[1])
			t = &Tuner{Cislo: n}
			continue
		}
		if t == nil {
			continue
		}
		if strings.HasPrefix(l, "Mode ") {
			if _, v, ok := strings.Cut(l, ":"); ok {
				t.rezimy += " " + strings.TrimSpace(v)
			}
		} else if v, ok := strings.CutPrefix(l, "Type:"); ok {
			t.Typ = strings.TrimSpace(v)
		} else if v, ok := strings.CutPrefix(l, "Name:"); ok {
			t.Nazev = strings.TrimSpace(v)
		}
	}
	hotovo()
	return s, set, infix, nil
}

// vychod: řazení družic od východu na západ (19,2°E… 0,8°W)
func vychod(p int) int {
	if p > 1800 {
		return p - 3600
	}
	return p
}

type Zmena struct {
	Cislo   int
	Spojeno int // equal/loopthrough
	Rezim   string
	Diseqc  string
	Vstupy  [4]int
}

var platneDiseqc = map[string]int{"single": 1, "toneburst_a_b": 2, "diseqc_a_b": 2, "diseqc_a_b_c_d": 4}

// Uloz zapíše nové nastavení tunerů: GUI se zastaví, settings se upraví, GUI se spustí.
func Uloz(zmeny []Zmena) (string, error) {
	s, _, infix, err := Cti()
	if err != nil {
		return "", err
	}
	if box.Nahrava() {
		return "", errors.New("přijímač právě nahrává – tunery nastav až po skončení nahrávání")
	}
	sat := map[int]bool{3601: true}
	for _, d := range s.Druzice {
		sat[d.Poz] = true
	}
	var radky []string
	klice := []string{}
	for _, z := range zmeny {
		var t *Tuner
		for i := range s.Tunery {
			if s.Tunery[i].Cislo == z.Cislo {
				t = &s.Tunery[i]
			}
		}
		if t == nil || !t.Upravit {
			return "", fmt.Errorf("tuner %d takhle nastavit nejde", z.Cislo)
		}
		pref := fmt.Sprintf("config.Nims.%d.", z.Cislo)
		if infix {
			pref += "dvbs."
		}
		klice = append(klice, pref+"configMode", pref+"diseqcMode", pref+"diseqcA", pref+"diseqcB", pref+"diseqcC", pref+"diseqcD", pref+"connectedTo")
		if z.Rezim == "nothing" {
			radky = append(radky, pref+"configMode=nothing")
			continue
		}
		if z.Rezim == "equal" || z.Rezim == "loopthrough" { // stejné jako / propojeno s jiným satelitním tunerem
			ok := false
			for _, x := range s.Tunery {
				if x.Cislo == z.Spojeno && x.Cislo != z.Cislo && x.Upravit && x.Rezim == "simple" { // jako v přijímači: jen k tuneru s vlastním nastavením
					ok = true
				}
			}
			if !ok {
				return "", fmt.Errorf("tuner %d: vyber tuner s vlastním nastavením družic, se kterým je spojený", z.Cislo)
			}
			radky = append(radky, pref+"configMode="+z.Rezim, fmt.Sprintf("%sconnectedTo=%d", pref, z.Spojeno))
			continue
		}
		n, ok := platneDiseqc[z.Diseqc]
		if z.Rezim != "simple" || !ok {
			return "", fmt.Errorf("neplatný režim tuneru %d", z.Cislo)
		}
		radky = append(radky, pref+"configMode=simple", pref+"diseqcMode="+z.Diseqc)
		for i, x := range []string{"A", "B", "C", "D"} {
			v := z.Vstupy[i]
			if i >= n {
				v = 3601
			}
			if !sat[v] {
				return "", fmt.Errorf("tuner %d: neznámá družice na vstupu %s", z.Cislo, x)
			}
			if i == 0 && v == 3601 {
				return "", fmt.Errorf("tuner %d: vyber družici na vstupu A", z.Cislo)
			}
			radky = append(radky, fmt.Sprintf("%sdiseqc%s=%d", pref, x, v))
		}
	}
	if len(radky) == 0 {
		return "", errors.New("není co uložit")
	}
	// awk: staré řádky těchto klíčů pryč, nové na konec; záloha settings jen jednou za den
	vzor := "^(" + strings.ReplaceAll(strings.Join(klice, "|"), ".", "\\.") + ")="
	prikaz := `S=/etc/enigma2/settings; cp -p $S /etc/enigma2/settings.pred-tunery-$(date +%Y%m%d) 2>/dev/null
` + box.ZastavGUI + `
grep -vE '` + vzor + `' $S > $S.e2s && printf '%s\n' ` + uvoz(radky) + ` >> $S.e2s && mv -f $S.e2s $S && sync && echo E2S_OK
init 3`
	o, _ := box.Prikaz(prikaz)
	if strings.Contains(o, "E2S_GUI_BEZI") {
		return "", errors.New("GUI přijímače se nezastavilo, nastavení jsem neměnil – zkus to znovu")
	}
	if !strings.Contains(o, "E2S_OK") {
		box.Prikaz("init 3")
		return "", errors.New("nastavení tunerů nejde uložit: " + box.Zkrat(o))
	}
	for t := 0; t < 120; t += 5 {
		time.Sleep(5 * time.Second)
		if t >= 10 && strings.Contains(box.API("/web/about"), "e2about") {
			return "Tunery jsou nastavené, GUI znovu běží. Původní nastavení je v /etc/enigma2/settings.pred-tunery-<datum>.", nil
		}
	}
	return "Tunery jsou nastavené, GUI se ještě spouští (může to trvat pár minut).", nil
}

func uvoz(r []string) string {
	var b strings.Builder
	for _, x := range r {
		b.WriteString("'" + x + "' ")
	}
	return b.String()
}
