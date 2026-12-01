// Package tunery: nastavení satelitních tunerů – režim a družice na vstupech DiSEqC (28. 11. 2026, uživatel: „nevidím
// možnost nastavení družic – přepínačů“). Jen jednoduchý režim jako v přijímači (Nastavení → Tunery → Jednoduchý):
// nepoužito, jedna družice, toneburst A/B, DiSEqC A/B, DiSEqC A/B/C/D. Pokročilé režimy (advanced, motor, Unicable,
// propojení tunerů) se jen ukážou a nemění. Zápis: GUI se zastaví (init 4 – jinak by Enigma settings při vypnutí
// přepsala), upraví se config.Nims.N.[dvbs.]…, GUI se spustí (init 3). U FBC tunerů jdou nastavit jen ty se vstupem
// (první dva na čipu), ostatní se k nim připojují samy.
package tunery

import (
	"encoding/json"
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
	mody    []Mod
	Proc    string `json:"proc,omitempty"` // proč nejde upravit
	CT      *CT    `json:"ct,omitempty"`   // kabelový / pozemní tuner (DVBCT_V1)
}

// CT (DVBCT_V1, 30. 11. 2026, uživatel: „kabelový / pozemní tuner – proč v přijímači a ne tady“): jako Nastavení →
// Tunery v přijímači: u kombinovaného tuneru režim (config.Nims.N.multiType = číslo „Mode N“), použít / nepoužito
// (dvbt|dvbc.configMode enabled|nothing), DVB-T napájení antény 5 V (terrestrial_5V) a oblast (terrestrial = název
// z /etc/tuxbox/terrestrial.xml), DVB-C hledání (scan_type provider|bands|steps) a poskytovatel (scan_provider = název z cables.xml).
type CT struct {
	Mody     []Mod  `json:"mody"` // víc = kombinovaný tuner
	Mod      int    `json:"mod"`
	Druh     string `json:"druh"` // dvbt | dvbc (podle zvoleného režimu)
	Zap      bool   `json:"zap"`
	Napajeni bool   `json:"napajeni"`
	Oblast   string `json:"oblast"`
	Hledani  string `json:"hledani"`
	Posk     string `json:"posk"`
}

type Mod struct {
	Cislo int    `json:"cislo"`
	Typ   string `json:"typ"`
}

type Kabel struct {
	Nazev string `json:"nazev"`
	Zeme  string `json:"zeme"`
}

func druhCT(typ string) string {
	if strings.HasPrefix(typ, "DVB-C") {
		return "dvbc"
	}
	if strings.HasPrefix(typ, "DVB-T") {
		return "dvbt"
	}
	return ""
}

type Stav struct {
	Tunery  []Tuner   `json:"tunery"`
	Druzice []Druzice `json:"druzice"`
	Oblasti []Kabel   `json:"oblasti"` // DVB-T (terrestrial.xml); prázdné = soubor v přijímači není
	Kabely  []Kabel   `json:"kabely"`  // DVB-C (cables.xml)
}

const cteni = `cat /proc/bus/nim_sockets 2>/dev/null; echo "@@SET"
grep '^config\.Nims\.' /etc/enigma2/settings 2>/dev/null; echo "@@SAT"
grep -o '<sat [^>]*>' /etc/tuxbox/satellites.xml 2>/dev/null; echo "@@DVBS"
grep -ac 'dvbs' /usr/lib/enigma2/python/Components/NimManager.py* 2>/dev/null | head -n 1; echo "@@TER"
grep -o '<terrestrial [^>]*>' /etc/tuxbox/terrestrial.xml 2>/dev/null; echo "@@CAB"
grep -o '<cable [^>]*>' /etc/tuxbox/cables.xml 2>/dev/null`

var reSock = regexp.MustCompile(`^NIM Socket (\d+):`)
var reSat = regexp.MustCompile(`name="([^"]*)".*position="(-?\d+)"`)
var reSat2 = regexp.MustCompile(`position="(-?\d+)".*name="([^"]*)"`)
var reJmeno = regexp.MustCompile(`\bname="([^"]*)"`)
var reZeme = regexp.MustCompile(`countrycode="([^"]*)"`)

// seznamXML: názvy z terrestrial.xml / cables.xml, česká a slovenská nahoře (jinak pořadí souboru)
func seznamXML(txt string) []Kabel {
	r := []Kabel{}
	for _, l := range strings.Split(txt, "\n") {
		if m := reJmeno.FindStringSubmatch(l); m != nil {
			k := Kabel{Nazev: xmlText(m[1])}
			if z := reZeme.FindStringSubmatch(l); z != nil {
				k.Zeme = z[1]
			}
			r = append(r, k)
		}
	}
	por := func(z string) int { return map[string]int{"CZE": 0, "SVK": 1}[z] + map[bool]int{true: 0, false: 2}[z == "CZE" || z == "SVK"] }
	sort.SliceStable(r, func(i, j int) bool { return por(r[i].Zeme) < por(r[j].Zeme) })
	return r
}

func xmlText(x string) string {
	return strings.NewReplacer("&amp;", "&", "&quot;", "\"", "&apos;", "'", "&lt;", "<", "&gt;", ">").Replace(x)
}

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
	var terTxt, cabTxt string
	if len(r2) == 2 {
		r3 := strings.SplitN(r2[1], "@@DVBS", 2)
		satTxt = r3[0]
		if len(r3) == 2 {
			dvbsTxt = r3[1]
			if a, b, ok := strings.Cut(dvbsTxt, "@@TER"); ok {
				dvbsTxt = a
				terTxt, cabTxt, _ = strings.Cut(b, "@@CAB")
			}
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
	s.Oblasti, s.Kabely = seznamXML(terTxt), seznamXML(cabTxt)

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
			t.Rezim = "jiny"
			c := &CT{}
			for _, m := range t.mody {
				if druhCT(m.Typ) != "" {
					c.Mody = append(c.Mody, m)
				}
			}
			pref := fmt.Sprintf("config.Nims.%d.", t.Cislo)
			if len(c.Mody) > 0 {
				c.Mod = c.Mody[0].Cislo
				if v, err := strconv.Atoi(set[pref+"multiType"]); err == nil {
					c.Mod = v
				}
				for _, m := range c.Mody {
					if m.Cislo == c.Mod {
						c.Druh = druhCT(m.Typ)
					}
				}
			} else {
				c.Druh = druhCT(t.Typ)
			}
			if c.Druh == "" || !infix { // starý image bez config.Nims.N.dvbt/dvbc – jen ukázat
				t.Upravit, t.Proc = false, "kabelový / pozemní tuner ("+strings.Join(strings.Fields(map[bool]string{true: t.rezimy, false: t.Typ}[t.rezimy != ""]), ", ")+") – v tomto image ho nastav v přijímači"
			} else {
				p := pref + c.Druh + "."
				c.Zap = set[p+"configMode"] != "nothing"
				c.Napajeni = set[pref+"dvbt.terrestrial_5V"] == "true"
				c.Oblast = set[pref+"dvbt.terrestrial"]
				c.Hledani = set[pref+"dvbc.scan_type"]
				if c.Hledani == "" {
					c.Hledani = "provider"
				}
				c.Posk = set[pref+"dvbc.scan_provider"]
				t.CT, t.Upravit = c, true
			}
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
			if k, v, ok := strings.Cut(l, ":"); ok {
				t.rezimy += " " + strings.TrimSpace(v)
				n, _ := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(k, "Mode ")))
				t.mody = append(t.mody, Mod{n, strings.TrimSpace(v)})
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
	CT      *CT // DVBCT_V1: kabelový / pozemní tuner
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
		if t.CT != nil { // DVBCT_V1
			if z.CT == nil {
				return "", fmt.Errorf("tuner %d: chybí nastavení", z.Cislo)
			}
			r, k, err := zmenaCT(s, t, z.CT)
			if err != nil {
				return "", err
			}
			radky, klice = append(radky, r...), append(klice, k...)
			continue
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

// zmenaCT: řádky settings pro kabelový / pozemní tuner (DVBCT_V1); klíče, které se zapisují (staré se smažou)
func zmenaCT(s *Stav, t *Tuner, z *CT) ([]string, []string, error) {
	pref := fmt.Sprintf("config.Nims.%d.", t.Cislo)
	var radky, klice []string
	nastav := func(k, v string) { radky, klice = append(radky, pref+k+"="+v), append(klice, pref+k) }
	druh := t.CT.Druh
	if len(t.CT.Mody) > 1 {
		druh = ""
		for _, m := range t.CT.Mody {
			if m.Cislo == z.Mod {
				druh = druhCT(m.Typ)
			}
		}
		if druh == "" {
			return nil, nil, fmt.Errorf("tuner %c: neznámý režim", 'A'+t.Cislo)
		}
		nastav("multiType", strconv.Itoa(z.Mod))
	}
	if !z.Zap {
		nastav(druh+".configMode", "nothing")
		return radky, klice, nil
	}
	nastav(druh+".configMode", "enabled")
	if druh == "dvbt" {
		nastav("dvbt.terrestrial_5V", strconv.FormatBool(z.Napajeni))
		if z.Oblast != "" {
			ok := false
			for _, o := range s.Oblasti {
				ok = ok || o.Nazev == z.Oblast
			}
			if !ok {
				return nil, nil, fmt.Errorf("tuner %c: neznámá oblast", 'A'+t.Cislo)
			}
			nastav("dvbt.terrestrial", z.Oblast)
		}
		return radky, klice, nil
	}
	if z.Hledani != "provider" && z.Hledani != "bands" && z.Hledani != "steps" {
		return nil, nil, fmt.Errorf("tuner %c: neznámý způsob hledání", 'A'+t.Cislo)
	}
	nastav("dvbc.scan_type", z.Hledani)
	if z.Hledani == "provider" && z.Posk != "" {
		ok := false
		for _, k := range s.Kabely {
			ok = ok || k.Nazev == z.Posk
		}
		if !ok {
			return nil, nil, fmt.Errorf("tuner %c: neznámý poskytovatel", 'A'+t.Cislo)
		}
		nastav("dvbc.scan_provider", z.Posk)
	}
	return radky, klice, nil
}

func uvoz(r []string) string {
	var b strings.Builder
	for _, x := range r {
		b.WriteString("'" + strings.ReplaceAll(x, "'", `'\''`) + "' ")
	}
	return b.String()
}

// AUTODISEQC_V1 (30. 11. 2026, uživatel: „automatické, žádné u diseqc – automatický detect není“): jako vstup
// „automaticky“ v Nastavení → Tunery přijímače – Enigma (Screens.AutoDiseqc) na každém vstupu zkusí známé družice
// (Astra 19,2/23,5/28,2°E, Hotbird 13°E…) a nalezené sama uloží. Jde jen přes pomocníka E2 Studia (verze 6+).
const PozAuto = 3600

// AutoZjisti spustí automatické zjištění družic na tuneru a počká na výsledek.
func AutoZjisti(cislo int, diseqc string) (string, error) {
	n, ok := platneDiseqc[diseqc]
	if !ok || diseqc == "toneburst_a_b" {
		return "", fmt.Errorf("tuner %d: automatické zjištění jde jen u režimu Jedna družice, DiSEqC A/B nebo A/B/C/D", cislo)
	}
	s, _, _, err := Cti()
	if err != nil {
		return "", err
	}
	ok = false
	for _, t := range s.Tunery {
		if t.Cislo == cislo && t.Upravit && t.CT == nil {
			ok = true
		}
	}
	if !ok {
		return "", fmt.Errorf("tuner %d takhle nastavit nejde", cislo)
	}
	bezi, v := box.Pomocnik()
	if vn, _ := strconv.Atoi(v); !bezi || vn < 6 {
		return "", errors.New("automatické zjištění družic spouští v přijímači Pomocník E2 Studia – nainstaluj nebo aktualizuj ho v sekci Přijímač → Pomocník E2 Studia a zkus to znovu")
	}
	if box.Nahrava() {
		return "", errors.New("přijímač právě nahrává – tunery nastav až po skončení nahrávání")
	}
	box.Prikaz(`cp -p /etc/enigma2/settings /etc/enigma2/settings.pred-tunery-$(date +%Y%m%d) 2>/dev/null`)
	odp, ok := box.PomocnikPrikaz(fmt.Sprintf("autodiseqc %d %d", cislo, n), 5*time.Second)
	if !ok || !strings.HasPrefix(odp, "ok") {
		return "", errors.New("automatické zjištění nejde spustit: " + strings.TrimSpace(strings.TrimPrefix(odp, "chyba")))
	}
	for t := 0; t < 6*60; t += 3 { // každý vstup až ~40 s (4 družice × ladění)
		time.Sleep(3 * time.Second)
		odp, ok = box.PomocnikPrikaz("autodiseqcstav", 4*time.Second)
		if !ok || !strings.HasPrefix(odp, "ok hotovo ") {
			continue
		}
		var r struct {
			Rezim, Diseqc string
			A, B, C, D    int
		}
		if json.Unmarshal([]byte(strings.TrimPrefix(odp, "ok hotovo ")), &r) != nil {
			break
		}
		var nalez []string
		for i, p := range []int{r.A, r.B, r.C, r.D}[:n] {
			jm := "nic"
			if p != 3601 && p != PozAuto {
				jm = fmt.Sprintf("%.1f°E", float64(p)/10)
				if p > 1800 {
					jm = fmt.Sprintf("%.1f°W", float64(3600-p)/10)
				}
				jm = strings.ReplaceAll(jm, ".", ",")
				for _, d := range s.Druzice {
					if d.Poz == p {
						jm = d.Nazev
					}
				}
			}
			if n == 1 {
				nalez = append(nalez, jm)
			} else {
				nalez = append(nalez, "vstup "+string(rune('A'+i))+": "+jm)
			}
		}
		if r.Rezim != "simple" || r.A == 3601 || r.A == PozAuto {
			return "", fmt.Errorf("tuner %c: přijímač nenašel žádnou družici (zkontroluj kabel a přepínač DiSEqC); původní nastavení je v /etc/enigma2/settings.pred-tunery-<datum>", 'A'+cislo)
		}
		return fmt.Sprintf("Tuner %c: přijímač našel %s.", 'A'+cislo, strings.Join(nalez, ", ")), nil
	}
	return "", errors.New("automatické zjištění neskončilo do 6 minut – podívej se na obrazovku přijímače")
}
