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

// OBRAZY_V1: plugin Fast Scan v OpenPLi zná poskytovatele pod krátkými jmény („Skylink CZ“), openATV pod dlouhými
// („Skylink Czech Republic“). V okně se používají dlouhá, do přijímače se zapíše jméno, které zná jeho plugin.
var fsKratke bool

var kratkaJmena = map[string]string{"Skylink Czech Republic": "Skylink CZ", "Skylink Slovak Republic": "Skylink SK",
	"FreeSAT Czech Republic": "FreeSAT CZ", "FreeSAT Slovak Republic": "FreeSAT SK"}

// SouborPrehledu: userbouquet.<jméno bez mezer> podle jména, pod kterým poskytovatele zná plugin (bez .tv/.radio)
func SouborPrehledu(posk string) string {
	return "userbouquet." + strings.ReplaceAll(JmenoProPlugin(posk), " ", "")
}

// JmenoProPlugin: jméno poskytovatele tak, jak ho zná plugin Fast Scan v připojeném přijímači
func JmenoProPlugin(posk string) string {
	if k, ok := kratkaJmena[posk]; ok && fsKratke {
		return k
	}
	return posk
}

// Skript pro přijímač: tunery s družicemi, současné volby
const fsInfoSkript = `S=/etc/enigma2/settings
f=$(ls /usr/lib/enigma2/python/Plugins/SystemPlugins/FastScan/plugin.py* 2>/dev/null | head -n 1)
[ -n "$f" ] && ! grep -aq "Skylink Czech Republic" "$f" && grep -aq "Skylink CZ" "$f" && echo "fsjm=kratke"
grep -h '^config.misc.fastscan.last_configuration=' $S 2>/dev/null | head -n 1 | sed 's/^config.misc.fastscan.last_configuration=/fsk=/'
# OBRAZY_V1: openATV config.Nims.N.dvbs.…, OpenPLi (FBC bez multitype) config.Nims.N.… – obojí
for n in $(grep -oE '^config\.Nims\.[0-9]+\.' $S | cut -d. -f3 | sort -un); do
 grep -qE "^config\.Nims\.$n\.(dvbs\.)?configMode=nothing" $S && continue
 poz=$(grep -E "^config\.Nims\.$n\.(dvbs\.)?(diseqc[ABCD]|longitude|orbital_position|advanced\.sat\.[0-9]+\.)" $S | grep -oE '=[0-9]+$|\.sat\.[0-9]+\.' | tr -d '=.sat' | grep -vE '^(3601|3600|0|)$' | sort -un | tr '\n' ',')
 echo "fst=$n|$(sed -n "/^NIM Socket $n:/,/^NIM Socket/{s/^[[:space:]]*Name: //p}" /proc/bus/nim_sockets 2>/dev/null | head -n 1)|$poz"
done`

var reFsKonf = regexp.MustCompile(`^\(\s*'(\d+)',\s*'([^']+)',\s*(True|False),\s*(True|False),\s*(True|False),\s*(True|False)\s*\)$`)

// Info doplní do informací o přijímači volby Fast Scanu
func Info(m map[string]any) {
	o, _ := box.Prikaz(fsInfoSkript)
	tunery := []map[string]any{}
	fsTunerPoz = map[string][]int{}
	fsKratke = strings.Contains(o, "fsjm=kratke")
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
				posk := x[2]
				for dl, kr := range kratkaJmena {
					if posk == kr {
						posk = dl
					}
				}
				konf = map[string]any{"tuner": x[1], "posk": posk, "hd": x[3] == "True", "cisla": x[4] == "True", "nazvy": x[5] == "True", "radio": x[6] == "True"}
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
	hodnota := fmt.Sprintf("('%s', '%s', %s, %s, %s, %s)", v.Tuner, JmenoProPlugin(v.Posk), pyBool(v.HD), pyBool(v.Cisla), pyBool(v.NazvyFS), pyBool(v.Radio))
	nove := noveVolby(v)
	reOK := regexp.MustCompile(`"result":\s*true`)
	ulozit := func(k, h string) bool {
		return reOK.MatchString(box.APIPost("/api/saveconfig", "key="+k+"&value="+url.QueryEscape(h)))
	}
	ok := false
	for i := 0; i < 5 && !ok; i++ { // přijímač po skenu nebo probuzení chvíli neodpovídá
		if i > 0 {
			Spani(4 * time.Second)
		}
		stara := ulozit("config.misc.fastscan.last_configuration", hodnota)
		// openATV 8: přepsaný plugin bere poskytovatele z config.plugins.FastScan.* a starou volbu ignoruje (28. 11.:
		// druhý poskytovatel se „zasekl“ – přijímač v pohotovosti skenoval znovu prvního); starší image tyto volby nemají
		nova := len(nove) > 0
		for _, kv := range nove {
			if !ulozit(kv[0], kv[1]) {
				nova = false
			}
		}
		ok = stara || nova
	}
	if !ok {
		// OpenWebif chybí, je zaheslovaný, nebo Enigma volby Fast Scanu ještě nezná (plugin nainstalovaný bez restartu
		// GUI) – zapsat přímo do settings při zastaveném GUI (uživatel 28. 11.: „přijímač nemá webové rozhraní OpenWebif“)
		p.Krok("Zapisuji volby Fast Scanu do nastavení přijímače (GUI se na chvíli restartuje)…", 12)
		if err := zapisDoSettings(hodnota, nove); err != nil {
			return err
		}
		p.Zapis("Volby Fast Scanu jsou zapsané přímo v nastavení přijímače (webové rozhraní je nepřijalo), GUI se restartovalo.")
	}
	p.Zapis("Fast Scan: " + Jmeno(v.Posk) + ", tuner " + string(rune('A'+atoi(v.Tuner))) + ".")
	fsSoubor = SouborPrehledu(v.Posk) + ".tv"
	return nil
}

// zapisDoSettings: config.misc.fastscan.last_configuration do /etc/enigma2/settings při zastaveném GUI (init 4/3 –
// běžící Enigma by settings při vypnutí přepsala) a čekání, až GUI zase odpovídá
func zapisDoSettings(hodnota string, nove [][2]string) error {
	radky := "config.misc.fastscan.last_configuration=" + hodnota + "\n"
	vzor := `^config\.misc\.fastscan\.last_configuration=`
	for _, kv := range nove {
		radky += kv[0] + "=" + kv[1] + "\n"
		vzor += `|^` + strings.ReplaceAll(kv[0], ".", `\.`) + `=`
	}
	o, _ := box.PrikazVstup(`S=/etc/enigma2/settings; cat > /tmp/e2s-fs-radky
`+box.ZastavGUI+`
grep -vE '`+vzor+`' $S > $S.e2s && cat /tmp/e2s-fs-radky >> $S.e2s && mv -f $S.e2s $S && sync && echo E2S_OK; rm -f /tmp/e2s-fs-radky
init 3`, strings.NewReader(radky))
	if strings.Contains(o, "E2S_GUI_BEZI") {
		return errors.New("GUI přijímače se nezastavilo, nastavení jsem neměnil – zkus to znovu")
	}
	if !strings.Contains(o, "E2S_OK") {
		box.Prikaz("init 3")
		return errors.New("volby Fast Scanu se nepodařilo zapsat do nastavení přijímače: " + box.Zkrat(o))
	}
	for t := 0; t < 180; t += 5 {
		Spani(5 * time.Second)
		if t >= 10 && strings.Contains(box.API("/web/about"), "e2about") {
			return nil
		}
		if t >= 60 && strings.Contains(o, "E2S_OK") { // bez OpenWebif nejde poznat, kdy GUI naběhlo – stačí chvíle
			if ps, _ := box.Prikaz("pidof enigma2"); strings.TrimSpace(ps) != "" {
				Spani(20 * time.Second)
				return nil
			}
		}
	}
	return errors.New("GUI se po zápisu voleb Fast Scanu nespustilo do 3 minut – zkontroluj přijímač")
}

// čísla poskytovatelů nového pluginu Fast Scan (openATV 8, FastScanHelper.PROVIDERS)
var fsCisla = map[string]string{"Canal Digitaal": "900", "TV Vlaanderen": "910", "TéléSAT": "920", "HD Austria": "950", "Diveo": "960", "KabelKiosk": "970",
	"Skylink Czech Republic": "30", "Skylink Slovak Republic": "31", "FreeSAT Czech Republic": "82", "FreeSAT Slovak Republic": "83", "FocusSAT Thor": "84", "UPC Direct Thor": "81"}

// noveVolby: config.plugins.FastScan.* pro nový plugin (auto=true – sken v pohotovosti podle provider)
func noveVolby(v Volby) [][2]string {
	c, ok := fsCisla[v.Posk]
	if !ok {
		return nil
	}
	b := func(x bool) string { return map[bool]string{true: "True", false: "False"}[x] }
	return [][2]string{{"config.plugins.FastScan.provider", c}, {"config.plugins.FastScan.tuner", v.Tuner}, {"config.plugins.FastScan.hd", b(v.HD)},
		{"config.plugins.FastScan.keepNumbering", b(v.Cisla)}, {"config.plugins.FastScan.keepSettings", b(v.NazvyFS)},
		{"config.plugins.FastScan.createRadioBouquet", b(v.Radio)}, {"config.plugins.FastScan.auto", "true"}}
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
