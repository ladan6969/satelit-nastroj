// Úprava kanálů v přehledech Enigma2 (17. 11. 2026): přehledy (bouquets.tv/.radio → userbouquet.*), v nich kanály –
// pořadí, přejmenování (#DESCRIPTION), odebrání, přidání kanálu z lamedb, oddělovače; nový/smazaný přehled, pořadí přehledů.
// Před prvním uložením v každém připojení se zazálohují všechny přehledy (jen poslední záloha), Vrátit je obnoví.
package editor

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"satelit-nastroj/balicky"
	"satelit-nastroj/box"
	"satelit-nastroj/kanaly"
	"satelit-nastroj/web"
	"sort"
	"strconv"
	"strings"
	"sync"
	"unicode"
)

const zalohaEditace = ".zaloha-editace-kanalu.tar.gz"

var reOdkaz = regexp.MustCompile(`FROM BOUQUET "([^"]+)"`)

type Polozka struct {
	Ref   string `json:"ref"`
	Nazev string `json:"nazev"`
	Popis string `json:"popis,omitempty"`   // vlastní #DESCRIPTION (přejmenování)
	Druh  string `json:"druh"`              // kanal | znacka | cislo (skryté volné číslo) | iptv | prehled | jine
	Puvod string `json:"puvod,omitempty"`   // název z lamedb (pro „vrátit původní název“)
	Chybi bool   `json:"chybi,omitempty"`   // kanál v lamedb není (po novém skenu zmizel)
	Posk  string `json:"posk,omitempty"`    // poskytovatel z lamedb (řazení)
	Poz   string `json:"poz,omitempty"`     // družice podle namespace (19,2°E, DVB-T…)
	PozN  int    `json:"pozn,omitempty"`    // družice číselně pro řazení (desetiny stupně, západ záporně)
	Vlast bool   `json:"vlastni,omitempty"` // kanál má vlastní picon z editoru
}

type PrehledInfo struct {
	Soubor   string `json:"soubor"`
	Nazev    string `json:"nazev"`
	Pocet    int    `json:"pocet"`
	Varovani string `json:"varovani,omitempty"`
}

type sluzba struct{ Ref, Nazev, Posk string }

var edMu sync.Mutex
var edLamedb struct {
	nazvy     map[string]string
	sluzby    []sluzba
	posk      map[string]string // klíč|typ → poskytovatel
	fsPosk    string            // poskytovatelé Fast Scanu bez mezer, malými písmeny, „|a|b“ (z nastavení přijímače)
	fsNacteno bool
}
var edZalohovano bool // záloha už v tomto připojení proběhla

func Reset() {
	edMu.Lock()
	edLamedb.nazvy, edLamedb.sluzby, edLamedb.posk, edLamedb.fsPosk, edLamedb.fsNacteno, edZalohovano = nil, nil, nil, "", false, false
	edMu.Unlock()
}

func edNactiLamedb() {
	edMu.Lock()
	hotovo := edLamedb.nazvy != nil
	edMu.Unlock()
	if hotovo {
		return
	}
	ld, _ := box.Prikaz("cat " + box.Etc() + "/lamedb 2>/dev/null")
	n, s := kanaly.NazvyLamedb(ld), sluzbyLamedb(ld)
	pk := map[string]string{}
	for _, x := range s {
		if x.Posk != "" {
			if _, k, t, _ := rozeberRef(x.Ref); k != "" {
				pk[k+"|"+t] = x.Posk
			}
		}
	}
	edMu.Lock()
	edLamedb.nazvy, edLamedb.sluzby, edLamedb.posk = n, s, pk
	edMu.Unlock()
}

// sluzbyLamedb: všechny služby z lamedb (v4) s hotovým odkazem pro přehled
func sluzbyLamedb(text string) []sluzba {
	var out []sluzba
	r := strings.Split(text, "\n")
	i := 0
	for i < len(r) && strings.TrimSpace(r[i]) != "services" {
		i++
	}
	for i++; i+2 < len(r); i++ {
		f := strings.Split(strings.TrimSpace(r[i]), ":")
		if len(f) < 5 {
			if strings.TrimSpace(r[i]) == "end" {
				break
			}
			continue
		}
		sid, ns, tsid, onid := kanaly.HexKlic(f[0]), kanaly.HexKlic(f[1]), kanaly.HexKlic(f[2]), kanaly.HexKlic(f[3])
		t, e := strconv.ParseUint(strings.TrimSpace(f[4]), 10, 32)
		if sid == "" || ns == "" || tsid == "" || onid == "" || e != nil {
			continue
		}
		posk := strings.TrimSpace(r[i+2])
		if strings.HasPrefix(posk, "p:") {
			posk = strings.SplitN(posk[2:], ",", 2)[0]
		} else {
			posk = ""
		}
		out = append(out, sluzba{Ref: fmt.Sprintf("1:0:%X:%s:%s:%s:%s:0:0:0:", t, sid, tsid, onid, ns), Nazev: strings.TrimSpace(r[i+1]), Posk: posk})
		i += 2
	}
	return out
}

// rozeberRef: druh položky a klíč do lamedb
func rozeberRef(ref string) (druh, klic, typ, text string) {
	f := strings.Split(ref, ":")
	if len(f) < 10 {
		return "jine", "", "", ""
	}
	if len(f) > 10 {
		text = strings.Join(f[10:], ":")
	}
	fl, _ := strconv.Atoi(f[1])
	switch {
	case fl&64 != 0 && fl&256 != 0:
		// CISLA_V1: skrytá „volná čísla“ (1:320, 1:832) – Fast Scan jimi drží číslování kanálů podle Skylinku
		return "cislo", "", "", text
	case fl&64 != 0:
		return "znacka", "", "", text
	case f[1] == "7" || strings.Contains(ref, "FROM BOUQUET"):
		return "prehled", "", "", text
	case f[0] == "4097" || f[0] == "5001" || f[0] == "5002" || f[0] == "8193" || strings.Contains(strings.ToLower(ref), "%3a//"):
		i := strings.LastIndex(ref, ":")
		return "iptv", "", "", ref[i+1:]
	}
	k := kanaly.HexKlic(f[3]) + "_" + kanaly.HexKlic(f[4]) + "_" + kanaly.HexKlic(f[5]) + "_" + kanaly.HexKlic(f[6])
	if t, e := strconv.ParseUint(f[2], 16, 32); e == nil {
		typ = strconv.FormatUint(t, 10)
	}
	return "kanal", k, typ, ""
}

func prehledPolozky(text string, nazvy map[string]string) (string, []Polozka) {
	var nazev string
	var out []Polozka
	radky := strings.Split(strings.ReplaceAll(text, "\r", ""), "\n")
	for i := 0; i < len(radky); i++ {
		r := strings.TrimSpace(radky[i])
		switch {
		case strings.HasPrefix(r, "#NAME "):
			nazev = strings.TrimSpace(r[6:])
		case strings.HasPrefix(r, "#SERVICE "):
			p := Polozka{Ref: strings.TrimSpace(r[9:])}
			if i+1 < len(radky) && strings.HasPrefix(strings.TrimSpace(radky[i+1]), "#DESCRIPTION") {
				p.Popis = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(radky[i+1]), "#DESCRIPTION"))
				i++
			}
			druh, klic, typ, text := rozeberRef(p.Ref)
			p.Druh = druh
			if druh == "kanal" {
				p.Puvod = nazvy[klic+"|"+typ]
				if p.Puvod == "" {
					p.Puvod = nazvy[klic]
				}
				p.Chybi = p.Puvod == "" && len(nazvy) > 0
			} else {
				p.Puvod = text
			}
			p.Nazev = p.Popis
			if p.Nazev == "" {
				p.Nazev = p.Puvod
			}
			if p.Nazev == "" {
				p.Nazev = p.Ref
			}
			out = append(out, p)
		}
	}
	return nazev, out
}

func cestaPrehledu(soubor string) (string, error) {
	if !kanaly.ReSoubor.MatchString(soubor) || strings.Contains(soubor, "..") {
		return "", errors.New("neplatný název souboru přehledu")
	}
	return box.Etc() + "/" + soubor, nil
}

var reFSPosk = regexp.MustCompile(`config\.misc\.fastscan\.last_configuration=\('[^']*',\s*'([^']+)'`)

// varovani: FASTSCAN_V2 – upozornění jen u přehledů, které přijímač opravdu přepisuje: Fast Scan (enigma2 eFastScan) zapisuje
// userbouquet.<poskytovatel bez mezer>.tv/.radio podle posledního nastavení; userbouquet.LastScanned.tv přepisuje každé ladění
func varovani(soubor string) string {
	if strings.EqualFold(soubor, "userbouquet.LastScanned.tv") {
		return "Tento přehled přepisuje každé ladění kanálů. Úpravy dělej ve vlastním přehledu (Nový přehled a přidat kanály)."
	}
	edMu.Lock()
	posk, nacteno := edLamedb.fsPosk, edLamedb.fsNacteno
	edMu.Unlock()
	if !nacteno {
		// poslední ruční sken (last_configuration) + automatický sken ve standby (autoproviders, čárkami oddělení poskytovatelé)
		o, _ := box.Prikaz("grep -h -e '^config.misc.fastscan.last_configuration=' -e '^config.misc.fastscan.autoproviders=' " + box.Etc() + "/settings /etc/enigma2/settings 2>/dev/null")
		mn := map[string]bool{}
		for _, r := range strings.Split(o, "\n") {
			if m := reFSPosk.FindStringSubmatch(r); m != nil {
				mn[strings.ReplaceAll(m[1], " ", "")] = true
			} else if v, ok := strings.CutPrefix(strings.TrimSpace(r), "config.misc.fastscan.autoproviders="); ok {
				for _, x := range strings.Split(v, ",") {
					if x = strings.ReplaceAll(strings.Trim(strings.TrimSpace(x), `"'()[]`), " ", ""); x != "" {
						mn[x] = true
					}
				}
			}
		}
		posk = ""
		for x := range mn {
			posk += "|" + strings.ToLower(x)
		}
		edMu.Lock()
		edLamedb.fsPosk, edLamedb.fsNacteno = posk, true
		edMu.Unlock()
	}
	jm := strings.ToLower(strings.TrimSuffix(strings.TrimSuffix(strings.TrimPrefix(soubor, "userbouquet."), ".tv"), ".radio"))
	if posk != "" && strings.HasPrefix(strings.ToLower(soubor), "userbouquet.") && strings.Contains(posk+"|", "|"+jm+"|") {
		return "Tento přehled vytváří Fast Scan. Při dalším Fast Scanu se přepíše a úpravy zmizí. Trvalé úpravy dělej ve vlastním přehledu (Nový přehled a přidat kanály)."
	}
	return ""
}

// edPrehledy: přehledy v pořadí z bouquets.tv / bouquets.radio
func edPrehledy(druh string) ([]PrehledInfo, error) {
	if druh != "tv" && druh != "radio" {
		return nil, errors.New("neznámý druh")
	}
	o, err := box.Prikaz("cat " + box.Etc() + "/bouquets." + druh)
	if err != nil {
		return nil, errors.New("přijímač nemá soubor bouquets." + druh)
	}
	var out []PrehledInfo
	for _, r := range strings.Split(o, "\n") {
		m := reOdkaz.FindStringSubmatch(r)
		if m == nil || !kanaly.ReSoubor.MatchString(m[1]) {
			continue
		}
		t, _ := box.Prikaz("cat " + box.Etc() + "/" + m[1] + " 2>/dev/null")
		nazev, pol := prehledPolozky(t, nil)
		n := 0
		for _, p := range pol {
			if p.Druh != "znacka" && p.Druh != "cislo" {
				n++
			}
		}
		if nazev == "" {
			nazev = m[1]
		}
		out = append(out, PrehledInfo{Soubor: m[1], Nazev: nazev, Pocet: n, Varovani: varovani(m[1])})
	}
	return out, nil
}

func edPrehled(soubor string) (map[string]any, error) {
	c, err := cestaPrehledu(soubor)
	if err != nil {
		return nil, err
	}
	t, err := box.Prikaz("cat " + c)
	if err != nil {
		return nil, errors.New("přehled se nepodařilo načíst")
	}
	edNactiLamedb()
	edMu.Lock()
	nazvy, posk := edLamedb.nazvy, edLamedb.posk
	edMu.Unlock()
	nazev, pol := prehledPolozky(t, nazvy)
	doplnPolohu(pol, posk)
	if v := maVlastni(); len(v) > 0 {
		for i := range pol {
			if j, err := jmenoPiconu(pol[i].Ref); err == nil && v[j] {
				pol[i].Vlast = true
			}
		}
	}
	return map[string]any{"soubor": soubor, "nazev": nazev, "polozky": pol, "varovani": varovani(soubor)}, nil
}

// doplnPolohu: poskytovatel a družice ke kanálům (pro řazení a kontrolu)
func doplnPolohu(pol []Polozka, posk map[string]string) {
	for i := range pol {
		if pol[i].Druh != "kanal" {
			continue
		}
		_, k, t, _ := rozeberRef(pol[i].Ref)
		pol[i].Posk = posk[k+"|"+t]
		f := strings.Split(pol[i].Ref, ":")
		if ns, err := strconv.ParseUint(f[6], 16, 32); err == nil {
			pol[i].Poz, pol[i].PozN = druzice(ns >> 16)
		}
	}
}

func druzice(n uint64) (string, int) {
	switch {
	case n == 0xEEEE:
		return "DVB-T", 9000
	case n == 0xFFFF:
		return "DVB-C", 9001
	case n > 3600:
		return "", 9002
	case n > 1800:
		return strings.Replace(fmt.Sprintf("%.1f°W", float64(3600-n)/10), ".", ",", 1), -int(3600 - n)
	}
	return strings.Replace(fmt.Sprintf("%.1f°E", float64(n)/10), ".", ",", 1), int(n)
}

// klicRef: odkaz bez názvu a velkými písmeny – pro hledání duplicit
func klicRef(ref string) string {
	f := strings.Split(strings.TrimSpace(ref), ":")
	if len(f) > 10 {
		f = f[:10]
	}
	return strings.ToUpper(strings.Join(f, ":"))
}

type KontrolaPrehledu struct {
	Soubor    string `json:"soubor"`
	Nazev     string `json:"nazev"`
	Chybi     int    `json:"chybi"`
	Duplicity int    `json:"duplicity"`
	Kanalu    int    `json:"kanalu"`
}

// edKontrola: projde všechny přehledy (TV nebo rádio) – kanály, které v lamedb nejsou, a duplicity
func edKontrola(druh string) ([]KontrolaPrehledu, error) {
	pr, err := edPrehledy(druh)
	if err != nil {
		return nil, err
	}
	edNactiLamedb()
	edMu.Lock()
	nazvy := edLamedb.nazvy
	edMu.Unlock()
	out := []KontrolaPrehledu{}
	for _, p := range pr {
		t, _ := box.Prikaz("cat " + box.Etc() + "/" + p.Soubor + " 2>/dev/null")
		_, pol := prehledPolozky(t, nazvy)
		k := KontrolaPrehledu{Soubor: p.Soubor, Nazev: p.Nazev}
		bylo := map[string]bool{}
		for _, x := range pol {
			if x.Druh != "kanal" && x.Druh != "iptv" {
				continue
			}
			k.Kanalu++
			if x.Chybi {
				k.Chybi++
			}
			if r := klicRef(x.Ref); bylo[r] {
				k.Duplicity++
			} else {
				bylo[r] = true
			}
		}
		if k.Chybi > 0 || k.Duplicity > 0 {
			out = append(out, k)
		}
	}
	return out, nil
}

// edKopiruj přidá položky na konec jiného přehledu (co tam už je, se přeskočí)
func edKopiruj(cil string, pol []Polozka) (string, error) {
	c, err := cestaPrehledu(cil)
	if err != nil {
		return "", err
	}
	t, err := box.Prikaz("cat " + c)
	if err != nil {
		return "", errors.New("cílový přehled se nepodařilo načíst")
	}
	nazev, puv := prehledPolozky(t, nil)
	if nazev == "" {
		nazev = cil
	}
	ma := map[string]bool{}
	for _, x := range puv {
		ma[klicRef(x.Ref)] = true
	}
	n := 0
	for _, x := range pol {
		if x.Druh == "cislo" || x.Druh == "prehled" || !platnyRef(x.Ref) {
			continue
		}
		if x.Druh != "znacka" && ma[klicRef(x.Ref)] {
			continue
		}
		ma[klicRef(x.Ref)] = true
		puv = append(puv, x)
		n++
	}
	if n == 0 {
		return "Všechny vybrané kanály už v přehledu „" + nazev + "“ jsou.", nil
	}
	if _, err := edUloz(cil, nazev, puv); err != nil {
		return "", err
	}
	return fmt.Sprintf("Do přehledu „%s“ přidáno %d položek na konec. %s", nazev, n, edObnovSeznam()), nil
}

func edHledej(q string, radio bool) []sluzba {
	edNactiLamedb()
	edMu.Lock()
	vse := edLamedb.sluzby
	edMu.Unlock()
	q = kanaly.BezDia(strings.TrimSpace(q))
	var out []sluzba
	for _, s := range vse {
		t := strings.Split(s.Ref, ":")[2]
		jeRadio := t == "2" || t == "A"
		if jeRadio != radio || s.Nazev == "" {
			continue
		}
		if q == "" || strings.Contains(kanaly.BezDia(s.Nazev), q) || strings.Contains(kanaly.BezDia(s.Posk), q) {
			out = append(out, s)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { // přesná shoda na začátku názvu dřív
		a, b := strings.HasPrefix(kanaly.BezDia(out[i].Nazev), q), strings.HasPrefix(kanaly.BezDia(out[j].Nazev), q)
		return a && !b
	})
	if len(out) > 150 {
		out = out[:150]
	}
	return out
}

func cistyText(s string) string {
	s = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' || r == '\t' || unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
	return strings.TrimSpace(s)
}

func platnyRef(ref string) bool {
	return len(strings.Split(ref, ":")) >= 10 && !strings.ContainsAny(ref, "\n\r")
}

// edZaloha: před první změnou v připojení zabalí bouquets.* a userbouquet.* (jen poslední záloha)
func edZaloha() error {
	edMu.Lock()
	hotovo := edZalohovano
	edMu.Unlock()
	if hotovo {
		return nil
	}
	if o, err := box.Prikaz("cd " + box.Etc() + " && tar czf " + zalohaEditace + ".nova bouquets.* userbouquet.* 2>&1 && mv -f " + zalohaEditace + ".nova " + zalohaEditace); err != nil {
		return errors.New("zálohu přehledů se nepodařilo vytvořit: " + box.Zkrat(o))
	}
	edMu.Lock()
	edZalohovano = true
	edMu.Unlock()
	return nil
}

func edZapis(cesta, obsah string) error {
	s, err := box.Relace()
	if err != nil {
		return errors.New("spojení s přijímačem se přerušilo, připoj se znovu")
	}
	defer s.Close()
	s.Stdin = strings.NewReader(obsah)
	return s.Run("cat > " + cesta + ".nove && mv -f " + cesta + ".nove " + cesta)
}

func edObnovSeznam() string {
	if box.NactiSeznam("2") {
		return "Přijímač seznam načetl."
	}
	return "Přijímač změny načte po restartu GUI (webové rozhraní neodpovědělo)."
}

func edUloz(soubor, nazev string, pol []Polozka) (string, error) {
	c, err := cestaPrehledu(soubor)
	if err != nil {
		return "", err
	}
	nazev = cistyText(nazev)
	if nazev == "" {
		return "", errors.New("přehled musí mít název")
	}
	var b strings.Builder
	b.WriteString("#NAME " + nazev + "\n")
	for _, p := range pol {
		ref := strings.TrimSpace(p.Ref)
		if !platnyRef(ref) {
			return "", errors.New("neplatná položka: " + box.Zkrat(ref))
		}
		b.WriteString("#SERVICE " + ref + "\n")
		if d := cistyText(p.Popis); d != "" {
			b.WriteString("#DESCRIPTION " + d + "\n")
		}
	}
	if err := edZaloha(); err != nil {
		return "", err
	}
	if err := edZapis(c, b.String()); err != nil {
		return "", errors.New("přehled se nepodařilo zapsat")
	}
	return "Uloženo. " + edObnovSeznam(), nil
}

// edPoradi: přepíše bouquets.<druh> – přehledy v novém pořadí, ostatní řádky zůstanou
func edPoradi(druh string, soubory []string) (string, error) {
	if druh != "tv" && druh != "radio" {
		return "", errors.New("neznámý druh")
	}
	c := box.Etc() + "/bouquets." + druh
	o, err := box.Prikaz("cat " + c)
	if err != nil {
		return "", errors.New("přijímač nemá soubor bouquets." + druh)
	}
	radky := strings.Split(strings.TrimRight(strings.ReplaceAll(o, "\r", ""), "\n"), "\n")
	var hlava, ostatni, puvodni []string
	odkazy := map[string]string{}
	for _, r := range radky {
		if m := reOdkaz.FindStringSubmatch(r); m != nil {
			if _, je := odkazy[m[1]]; !je {
				puvodni = append(puvodni, m[1])
			}
			odkazy[m[1]] = r
		} else if len(odkazy) == 0 {
			hlava = append(hlava, r)
		} else {
			ostatni = append(ostatni, r)
		}
	}
	out := append([]string{}, hlava...)
	bylo := map[string]bool{}
	for _, s := range soubory {
		if r, ok := odkazy[s]; ok && !bylo[s] {
			out, bylo[s] = append(out, r), true
		}
	}
	for _, s := range puvodni { // co v novém pořadí nebylo, nezmizí a zůstane v původním pořadí
		if !bylo[s] {
			out, bylo[s] = append(out, odkazy[s]), true
		}
	}
	out = append(out, ostatni...)
	if err := edZaloha(); err != nil {
		return "", err
	}
	if err := edZapis(c, strings.Join(out, "\n")+"\n"); err != nil {
		return "", errors.New("pořadí se nepodařilo zapsat")
	}
	return "Pořadí přehledů uloženo. " + edObnovSeznam(), nil
}

// fsNahoru: FS_PORADI_V1 – přehledy zemí v daném pořadí na začátek bouquets.<druh>, ostatní beze změny
func Nahoru(druh string, soubory []string) error {
	o, err := box.Prikaz("cat " + box.Etc() + "/bouquets." + druh)
	if err != nil {
		return nil // přijímač tento druh nemá
	}
	var poradi []string
	je := map[string]bool{}
	for _, r := range strings.Split(o, "\n") {
		if m := reOdkaz.FindStringSubmatch(r); m != nil {
			je[m[1]] = true
		}
	}
	for _, s := range soubory {
		if je[s] {
			poradi = append(poradi, s)
		}
	}
	if len(poradi) == 0 {
		return nil
	}
	_, err = edPoradi(druh, poradi)
	return err
}

func edNovy(druh, nazev string) (string, error) {
	if druh != "tv" && druh != "radio" {
		return "", errors.New("neznámý druh")
	}
	nazev = cistyText(nazev)
	if nazev == "" {
		return "", errors.New("zadej název přehledu")
	}
	z := strings.Map(func(r rune) rune {
		if r < 128 && (unicode.IsLetter(r) || unicode.IsDigit(r)) {
			return r
		}
		return '_'
	}, kanaly.BezDia(nazev))
	z = strings.Trim(z, "_")
	if z == "" {
		z = "novy"
	}
	soubor := "userbouquet." + z + "." + druh
	for i := 2; ; i++ {
		if o, _ := box.Prikaz("[ -e " + box.Etc() + "/" + soubor + " ] && echo ANO"); !strings.Contains(o, "ANO") {
			break
		}
		soubor = fmt.Sprintf("userbouquet.%s_%d.%s", z, i, druh)
	}
	if err := edZaloha(); err != nil {
		return "", err
	}
	if err := edZapis(box.Etc()+"/"+soubor, "#NAME "+nazev+"\n"); err != nil {
		return "", errors.New("přehled se nepodařilo vytvořit")
	}
	if _, err := box.Prikaz(`printf '%s\n' '#SERVICE 1:7:1:0:0:0:0:0:0:0:FROM BOUQUET "` + soubor + `" ORDER BY bouquet' >> ` + box.Etc() + "/bouquets." + druh); err != nil {
		return "", errors.New("přehled se nepodařilo zařadit")
	}
	edObnovSeznam()
	return soubor, nil
}

func edSmaz(druh, soubor string) (string, error) {
	c, err := cestaPrehledu(soubor)
	if err != nil || (druh != "tv" && druh != "radio") {
		return "", errors.New("neplatný přehled")
	}
	if o, _ := box.Prikaz("grep -c 'FROM BOUQUET \"" + soubor + "\"' " + box.Etc() + "/bouquets." + druh); strings.TrimSpace(o) == "0" || strings.TrimSpace(o) == "" {
		return "", errors.New("takový přehled v seznamu není")
	}
	if err := edZaloha(); err != nil {
		return "", err
	}
	esc := strings.NewReplacer(".", `\.`, "+", `\+`).Replace(soubor)
	if o, err := box.Prikaz(`sed -i '/FROM BOUQUET "` + esc + `"/d' ` + box.Etc() + "/bouquets." + druh + " && rm -f " + c); err != nil {
		return "", errors.New("přehled se nepodařilo smazat: " + box.Zkrat(o))
	}
	return "Přehled smazán (je v záloze). " + edObnovSeznam(), nil
}

func edVrat() (string, error) {
	o, _ := box.Prikaz("[ -f " + box.Etc() + "/" + zalohaEditace + " ] && echo ANO")
	if !strings.Contains(o, "ANO") {
		return "", errors.New("záloha úprav kanálů tu není")
	}
	if o, err := box.Prikaz("cd " + box.Etc() + " && rm -f userbouquet.* && tar xzf " + zalohaEditace); err != nil {
		return "", errors.New("obnova se nepovedla: " + box.Zkrat(o))
	}
	edMu.Lock()
	edZalohovano = false
	edMu.Unlock()
	return "Přehledy vráceny do stavu před úpravami. " + edObnovSeznam(), nil
}

// Pridej zaregistruje obsluhu modulu v okně programu.
func Pridej(m *http.ServeMux, h web.H) {
	smi, jsn, cti := h.Smi, h.JSN, h.Cti
	vysl := func(w http.ResponseWriter, t string, err error) {
		if err != nil {
			jsn(w, map[string]any{"chyba": err.Error()})
			return
		}
		jsn(w, map[string]any{"zprava": t})
	}
	m.HandleFunc("/ed/prehledy", func(w http.ResponseWriter, r *http.Request) {
		if !smi(w, r) {
			return
		}
		p, err := edPrehledy(r.URL.Query().Get("druh"))
		if err != nil {
			jsn(w, map[string]any{"chyba": err.Error()})
			return
		}
		jsn(w, map[string]any{"prehledy": p})
	})
	m.HandleFunc("/ed/prehled", func(w http.ResponseWriter, r *http.Request) {
		if !smi(w, r) {
			return
		}
		d, err := edPrehled(r.URL.Query().Get("soubor"))
		if err != nil {
			jsn(w, map[string]any{"chyba": err.Error()})
			return
		}
		jsn(w, d)
	})
	m.HandleFunc("/ed/hledat", func(w http.ResponseWriter, r *http.Request) {
		if smi(w, r) {
			jsn(w, map[string]any{"sluzby": edHledej(r.URL.Query().Get("q"), r.URL.Query().Get("druh") == "radio")})
		}
	})
	m.HandleFunc("/ed/ulozit", func(w http.ResponseWriter, r *http.Request) {
		if !smi(w, r) || r.Method != "POST" {
			return
		}
		var q struct {
			Soubor, Nazev string
			Polozky       []Polozka
		}
		if json.NewDecoder(io.LimitReader(r.Body, 4<<20)).Decode(&q) != nil {
			w.WriteHeader(400)
			return
		}
		t, err := edUloz(q.Soubor, q.Nazev, q.Polozky)
		vysl(w, t, err)
	})
	m.HandleFunc("/ed/poradi", func(w http.ResponseWriter, r *http.Request) {
		if !smi(w, r) || r.Method != "POST" {
			return
		}
		var q struct {
			Druh    string
			Soubory []string
		}
		if json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&q) != nil {
			w.WriteHeader(400)
			return
		}
		t, err := edPoradi(q.Druh, q.Soubory)
		vysl(w, t, err)
	})
	m.HandleFunc("/ed/novy", func(w http.ResponseWriter, r *http.Request) {
		if !smi(w, r) || r.Method != "POST" {
			return
		}
		var q struct{ Druh, Nazev string }
		if cti(r, &q) != nil {
			w.WriteHeader(400)
			return
		}
		s, err := edNovy(q.Druh, q.Nazev)
		if err != nil {
			jsn(w, map[string]any{"chyba": err.Error()})
			return
		}
		jsn(w, map[string]any{"soubor": s})
	})
	m.HandleFunc("/ed/smazat", func(w http.ResponseWriter, r *http.Request) {
		if !smi(w, r) || r.Method != "POST" {
			return
		}
		var q struct{ Druh, Soubor string }
		if cti(r, &q) != nil {
			w.WriteHeader(400)
			return
		}
		t, err := edSmaz(q.Druh, q.Soubor)
		vysl(w, t, err)
	})
	m.HandleFunc("/ed/kontrola", func(w http.ResponseWriter, r *http.Request) {
		if !smi(w, r) {
			return
		}
		k, err := edKontrola(r.URL.Query().Get("druh"))
		if err != nil {
			jsn(w, map[string]any{"chyba": err.Error()})
			return
		}
		jsn(w, map[string]any{"prehledy": k})
	})
	m.HandleFunc("/ed/kopirovat", func(w http.ResponseWriter, r *http.Request) {
		if !smi(w, r) || r.Method != "POST" {
			return
		}
		var q struct {
			Cil     string
			Polozky []Polozka
		}
		if json.NewDecoder(io.LimitReader(r.Body, 4<<20)).Decode(&q) != nil {
			w.WriteHeader(400)
			return
		}
		t, err := edKopiruj(q.Cil, q.Polozky)
		vysl(w, t, err)
	})
	m.HandleFunc("/ed/picon", func(w http.ResponseWriter, r *http.Request) {
		if !smi(w, r) {
			return
		}
		if r.Method != "POST" {
			data, err := CtiPicon(r.URL.Query().Get("ref"))
			if err != nil {
				http.Error(w, err.Error(), 404)
				return
			}
			w.Header().Set("Content-Type", "image/png")
			w.Header().Set("Cache-Control", "no-store")
			w.Write(data)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 12<<20)
		if r.URL.Query().Get("smazat") == "1" {
			var q struct{ Ref string }
			if cti(r, &q) != nil {
				w.WriteHeader(400)
				return
			}
			t, err := SmazPicon(q.Ref)
			vysl(w, t, err)
			return
		}
		f, _, err := r.FormFile("soubor")
		if err != nil {
			jsn(w, map[string]any{"chyba": "Obrázek se nenahrál (max. 10 MB)."})
			return
		}
		defer f.Close()
		data, err := io.ReadAll(f)
		if err != nil {
			jsn(w, map[string]any{"chyba": "Obrázek se nenahrál."})
			return
		}
		t, err := UlozPicon(r.FormValue("ref"), data)
		vysl(w, t, err)
	})
	m.HandleFunc("/ed/zaloha", func(w http.ResponseWriter, r *http.Request) {
		if !smi(w, r) {
			return
		}
		data, jm, err := ZalohaKanalu()
		if err != nil {
			http.Error(w, err.Error(), 404)
			return
		}
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", `attachment; filename="`+jm+`"`)
		w.Header().Set("Content-Length", strconv.Itoa(len(data)))
		w.Write(data)
	})
	m.HandleFunc("/ed/obnovit", func(w http.ResponseWriter, r *http.Request) {
		if !smi(w, r) || r.Method != "POST" {
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 4*maxKanaly+(1<<20))
		f, _, err := r.FormFile("soubor")
		if err != nil {
			jsn(w, map[string]any{"chyba": "Soubor se nenahrál (max. 120 MB)."})
			return
		}
		defer f.Close()
		data, err := io.ReadAll(f)
		if err != nil {
			jsn(w, map[string]any{"chyba": "Soubor se nenahrál."})
			return
		}
		t, err := ObnovKanaly(data)
		vysl(w, t, err)
	})
	m.HandleFunc("/ed/vratitobnovu", func(w http.ResponseWriter, r *http.Request) {
		if !smi(w, r) || r.Method != "POST" {
			return
		}
		t, err := VratObnovu()
		vysl(w, t, err)
	})
	// POROVNANI_V1: druhý přijímač – připojit, porovnat přehledy, přenést přehled sem / tam
	m.HandleFunc("/ed/druhy/znami", func(w http.ResponseWriter, r *http.Request) {
		if smi(w, r) {
			d := druhyTed()
			s := map[string]any{"znami": ZnamePrijimace()}
			if d != nil {
				s["pripojeny"], s["adresa"] = d.nazev, d.adresa
			}
			if z := zalohaTed(); z != nil {
				s["pripojeny"], s["zaloha"] = z.jmeno, true
			}
			jsn(w, s)
		}
	})
	m.HandleFunc("/ed/druhy/pripojit", func(w http.ResponseWriter, r *http.Request) {
		if !smi(w, r) || r.Method != "POST" {
			return
		}
		var q struct{ Adresa, Heslo string }
		if cti(r, &q) != nil {
			w.WriteHeader(400)
			return
		}
		n, err := DruhyPripoj(q.Adresa, q.Heslo)
		if err != nil {
			jsn(w, map[string]any{"chyba": err.Error()})
			return
		}
		jsn(w, map[string]any{"nazev": n})
	})
	// POROVNANI_ZALOHA_V1: porovnat se zálohou z počítače (ZIP, záloha nastavení TAR.GZ…)
	m.HandleFunc("/ed/druhy/zaloha", func(w http.ResponseWriter, r *http.Request) {
		if !smi(w, r) || r.Method != "POST" {
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 300<<20)
		f, hl, err := r.FormFile("soubor")
		if err != nil {
			jsn(w, map[string]any{"chyba": "Soubor se nenahrál (max. 300 MB)."})
			return
		}
		defer f.Close()
		data, err := io.ReadAll(f)
		if err != nil {
			jsn(w, map[string]any{"chyba": "Soubor se nenahrál."})
			return
		}
		s, err := balicky.SouboryKanalu(data)
		if err != nil {
			jsn(w, map[string]any{"chyba": err.Error()})
			return
		}
		ZalohaNacti("záloha "+hl.Filename, s)
		jsn(w, map[string]any{"nazev": "záloha " + hl.Filename})
	})
	m.HandleFunc("/ed/druhy/odpojit", func(w http.ResponseWriter, r *http.Request) {
		if smi(w, r) && r.Method == "POST" {
			DruhyOdpoj()
			jsn(w, map[string]any{"zprava": "Odpojeno."})
		}
	})
	m.HandleFunc("/ed/druhy/porovnat", func(w http.ResponseWriter, r *http.Request) {
		if !smi(w, r) {
			return
		}
		d, err := Porovnej(r.URL.Query().Get("druh"))
		if err != nil {
			jsn(w, map[string]any{"chyba": err.Error()})
			return
		}
		jsn(w, d)
	})
	m.HandleFunc("/ed/druhy/prenest", func(w http.ResponseWriter, r *http.Request) {
		if !smi(w, r) || r.Method != "POST" {
			return
		}
		var q struct{ Smer, Druh, SouborA, SouborB string }
		if cti(r, &q) != nil {
			w.WriteHeader(400)
			return
		}
		t, err := Prenes(q.Smer, q.Druh, q.SouborA, q.SouborB)
		vysl(w, t, err)
	})
	m.HandleFunc("/ed/vratit", func(w http.ResponseWriter, r *http.Request) {
		if !smi(w, r) || r.Method != "POST" {
			return
		}
		t, err := edVrat()
		vysl(w, t, err)
	})
	// SLEDOVAT_V1: náhled kanálu (sledovat.go)
	m.HandleFunc("/ed/sledovat", func(w http.ResponseWriter, r *http.Request) {
		if smi(w, r) {
			slStream(w, r)
		}
	})
	m.HandleFunc("/ed/sledovat/info", func(w http.ResponseWriter, r *http.Request) {
		if smi(w, r) {
			jsn(w, map[string]any{"ffmpeg": slMaFfmpeg()})
		}
	})
	m.HandleFunc("/ed/sledovat/stav", func(w http.ResponseWriter, r *http.Request) {
		if smi(w, r) {
			jsn(w, map[string]any{"chyba": slStav()})
		}
	})
	m.HandleFunc("/ed/sledovat/zastavit", func(w http.ResponseWriter, r *http.Request) {
		if smi(w, r) && r.Method == "POST" {
			slZastav()
			jsn(w, map[string]any{"zprava": "ok"})
		}
	})
	m.HandleFunc("/ed/sledovat/prepnout", func(w http.ResponseWriter, r *http.Request) {
		if !smi(w, r) || r.Method != "POST" {
			return
		}
		var q struct{ Ref string }
		if cti(r, &q) != nil {
			w.WriteHeader(400)
			return
		}
		t, err := slPrepni(q.Ref)
		vysl(w, t, err)
	})
}
