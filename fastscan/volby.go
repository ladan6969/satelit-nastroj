// Volby Fast Scanu jako v přijímači (17. 11. 2026): poskytovatel, tuner, HD list, číslování a názvy podle Fast Scanu, rádia zvlášť.
// Nabízí se jen CANAL+ Česko a Slovensko (Skylink Czech/Slovak Republic, 23,5°E).
// Volby se zapíšou do config.misc.fastscan.last_configuration přes OpenWebif /api/saveconfig – Enigma2 je má hned v paměti
// i v settings (bez restartu GUI); automatický sken ve standby z nich vychází.
package fastscan

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"satelit-nastroj/box"
	"satelit-nastroj/prubeh"
	"strconv"
	"strings"
	"time"
)

type FsPosk struct {
	Nazev string `json:"nazev"`
	HD    bool   `json:"hd"`  // poskytovatel nabízí volbu HD list
	Poz   int    `json:"poz"` // družice (orbitální pozice ×10, 3592 = 0,8°W)
}

// FS_POZICE_V1: seznam z pluginu openATV 7 (transpondéry 0 = 19,2°E, 1 = 23,5°E, 2 = 0,8°W); nabízí se jen poskytovatelé
// na družicích, které má přijímač na tunerech (uživatel 17. 11.: „ne mimo naše pozice – poskytovatel = výběr“)
var fsVestavene = []FsPosk{{"Skylink Czech Republic", false, 235}, {"Skylink Slovak Republic", false, 235}, {"Canal Digitaal", true, 235}, {"TV Vlaanderen", true, 235},
	{"TéléSAT", true, 192}, {"HD Austria", false, 192}, {"Diveo", false, 192}, {"KabelKiosk", false, 192},
	{"FreeSAT Czech Republic", false, 3592}, {"FreeSAT Slovak Republic", false, 3592}, {"FocusSAT Thor", false, 3592}, {"UPC Direct Thor", false, 3592}}

var fsTunerPoz = map[string][]int{} // tuner → družice (z posledního připojení)

// Skript pro přijímač: tunery s družicemi, současné volby
const fsInfoSkript = `S=/etc/enigma2/settings
grep -h '^config.misc.fastscan.last_configuration=' $S 2>/dev/null | head -1 | sed 's/^config.misc.fastscan.last_configuration=/fsk=/'
for n in $(grep -o '^config\.Nims\.[0-9]*\.dvbs\.' $S | cut -d. -f3 | sort -un); do
 grep -q "^config\.Nims\.$n\.dvbs\.configMode=nothing" $S && continue
 poz=$(grep -E "^config\.Nims\.$n\.dvbs\.(diseqc[ABCD]|longitude|orbital_position|advanced\.sat\.[0-9]+\.)" $S | grep -oE '=[0-9]+$|\.sat\.[0-9]+\.' | tr -d '=.sat' | grep -vE '^(3601|3600|0|)$' | sort -un | tr '\n' ',')
 echo "fst=$n|$(sed -n "/^NIM Socket $n:/,/^NIM Socket/{s/^[[:space:]]*Name: //p}" /proc/bus/nim_sockets 2>/dev/null | head -1)|$poz"
done`

var reFsKonf = regexp.MustCompile(`^\(\s*'(\d+)',\s*'([^']+)',\s*(True|False),\s*(True|False),\s*(True|False),\s*(True|False)\s*\)$`)

// Info doplní do informací o přijímači volby Fast Scanu
func Info(m map[string]any) {
	o, _ := box.Prikaz(fsInfoSkript)
	tunery := []map[string]any{}
	fsTunerPoz = map[string][]int{}
	konf := map[string]any{}
	for _, r := range strings.Split(o, "\n") {
		k, v, ok := strings.Cut(strings.TrimSpace(r), "=")
		if !ok {
			continue
		}
		switch k {
		case "fst":
			p := strings.SplitN(v, "|", 3)
			if len(p) < 3 {
				continue
			}
			c, _ := strconv.Atoi(p[0])
			var dr []string
			fsTunerPoz[p[0]] = nil
			for _, x := range strings.Split(p[2], ",") {
				if g, e := strconv.Atoi(x); e == nil && g > 0 {
					fsTunerPoz[p[0]] = append(fsTunerPoz[p[0]], g)
					if g > 1800 {
						dr = append(dr, fmt.Sprintf("%.1f°W", float64(3600-g)/10))
					} else {
						dr = append(dr, fmt.Sprintf("%.1f°E", float64(g)/10))
					}
				}
			}
			tunery = append(tunery, map[string]any{"cislo": p[0], "nazev": fmt.Sprintf("Tuner %c", 'A'+rune(c)), "typ": p[1], "druzice": strings.ReplaceAll(strings.Join(dr, ", "), ".", ",")})
		case "fsk":
			if x := reFsKonf.FindStringSubmatch(strings.TrimSpace(v)); x != nil {
				konf = map[string]any{"tuner": x[1], "posk": x[2], "hd": x[3] == "True", "cisla": x[4] == "True", "nazvy": x[5] == "True", "radio": x[6] == "True"}
			}
		}
	}
	maPoz := map[int]bool{}
	for _, pz := range fsTunerPoz {
		for _, g := range pz {
			maPoz[g] = true
		}
	}
	posk := []FsPosk{}
	for _, x := range fsVestavene {
		if maPoz[x.Poz] {
			posk = append(posk, x)
		}
	}
	m["fs_posk"], m["fs_tunery"], m["fs_konf"] = posk, tunery, konf
}

type Volby struct {
	Zeme                      []string // zaškrtnuté země, skenují se postupně
	Tuner, Posk               string
	HD, Cisla, NazvyFS, Radio bool
}

func pyBool(b bool) string {
	if b {
		return "True"
	}
	return "False"
}

// Nastav zapíše volby do běžící Enigmy (OpenWebif), stejně jako tlačítko „Spustit“ ve Fast Scanu přijímače
func Nastav(v Volby, p *prubeh.Prubeh) error {
	poz := 0
	for _, x := range fsVestavene {
		if x.Nazev == v.Posk {
			poz = x.Poz
		}
	}
	if poz == 0 {
		return errors.New("neznámý poskytovatel Fast Scanu")
	}
	ma := func(t string) bool {
		for _, g := range fsTunerPoz[t] {
			if g == poz {
				return true
			}
		}
		return false
	}
	if !ma(v.Tuner) { // zvolený tuner družici poskytovatele nevidí → první, který ano
		v.Tuner = ""
		for t := 0; t < 32 && v.Tuner == ""; t++ {
			if ma(strconv.Itoa(t)) {
				v.Tuner = strconv.Itoa(t)
			}
		}
		if v.Tuner == "" {
			return errors.New(v.Posk + ": žádný tuner nemá jeho družici")
		}
	}
	hodnota := fmt.Sprintf("('%s', '%s', %s, %s, %s, %s)", v.Tuner, v.Posk, pyBool(v.HD), pyBool(v.Cisla), pyBool(v.NazvyFS), pyBool(v.Radio))
	data := "key=config.misc.fastscan.last_configuration&value=" + url.QueryEscape(hodnota)
	ok := false
	for i := 0; i < 5 && !ok; i++ { // přijímač po skenu nebo probuzení chvíli neodpovídá
		if i > 0 {
			Spani(4 * time.Second)
		}
		o, _ := box.Prikaz(`wget -q -T 10 -O - --post-data='` + data + `' "http://127.0.0.1/api/saveconfig"`)
		ok = regexp.MustCompile(`"result":\s*true`).MatchString(o)
	}
	if !ok {
		return errors.New("volby Fast Scanu se nepodařilo nastavit (přijímač nemá webové rozhraní OpenWebif), nastav je v přijímači v menu Fast Scan")
	}
	p.Zapis("Fast Scan: " + Jmeno(v.Posk) + ", tuner " + string(rune('A'+atoi(v.Tuner))) + ".")
	fsSoubor = "userbouquet." + strings.ReplaceAll(v.Posk, " ", "") + ".tv"
	return nil
}

func Jmeno(p string) string {
	switch p {
	case "Skylink Czech Republic":
		return "CANAL+ Česko"
	case "Skylink Slovak Republic":
		return "CANAL+ Slovensko"
	}
	return p
}

func atoi(s string) int { n, _ := strconv.Atoi(s); return n }

// soubor, jehož změnu čeká fastScan (výchozí: oba Skylinky jako dřív)
var fsSoubor string

// ZacniBeh: nový běh úprav – čeká se zase na oba přehledy Skylink, dokud Nastav nevybere poskytovatele.
func ZacniBeh() { fsSoubor = "" }
