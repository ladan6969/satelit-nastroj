package editor

// POROVNANI_V1 (3. 12. 2026, uživatel: „chci se chvíli editovat v jednom, aby to bylo stejně i v tom druhém“ → „Porovnat
// dva přijímače“): v editoru kanálů se připojí druhý přijímač (vlastní SSH spojení vedle hlavního), přehledy obou se
// spárují (podle souboru, pak podle názvu) a u každého je vidět, co se liší. Přehled jde převzít z druhého přijímače sem,
// nebo poslat odsud tam. Před prvním zápisem se v cílovém přijímači zazálohují přehledy (jako u editoru, Vrátit úpravy).

import (
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"

	"golang.org/x/crypto/ssh"

	"satelit-nastroj/box"
	"satelit-nastroj/kanaly"
)

// prijimacK: odkud se čte a kam se píše – hlavní přijímač (box) nebo druhý (vlastní spojení)
type prijimacK interface {
	prikaz(c string) (string, error)
	zapis(cesta, obsah string) error
	etc() string
	zaloha() error
	obnovSeznam() string
}

type hlavni struct{}

func (hlavni) prikaz(c string) (string, error) { return box.Prikaz(c) }
func (hlavni) zapis(cesta, obsah string) error { return edZapis(cesta, obsah) }
func (hlavni) etc() string                     { return box.Etc() }
func (hlavni) zaloha() error                   { return edZaloha() }
func (hlavni) obnovSeznam() string             { return edObnovSeznam() }

type druhyP struct {
	mu         sync.Mutex // dropbear: jedna relace po druhé
	k          *ssh.Client
	adresa     string
	nazev      string
	zalohovano bool
}

var druhyMu sync.Mutex
var druhy *druhyP

func druhyTed() *druhyP { druhyMu.Lock(); defer druhyMu.Unlock(); return druhy }

func (d *druhyP) prikaz(c string) (string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	s, err := d.k.NewSession()
	if err != nil {
		return "", errors.New("spojení s druhým přijímačem se přerušilo, připoj ho znovu")
	}
	defer s.Close()
	o, err := s.CombinedOutput(c)
	return string(o), err
}

func (d *druhyP) zapis(cesta, obsah string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	s, err := d.k.NewSession()
	if err != nil {
		return errors.New("spojení s druhým přijímačem se přerušilo, připoj ho znovu")
	}
	defer s.Close()
	s.Stdin = strings.NewReader(obsah)
	return s.Run("cat > '" + cesta + ".nove' && mv -f '" + cesta + ".nove' '" + cesta + "'")
}

// etc: SAT_ETC2 jen pro zkoušky (oba „přijímače“ na jednom zkušebním boxu)
func (d *druhyP) etc() string {
	if e := os.Getenv("SAT_ETC2"); e != "" {
		return e
	}
	return "/etc/enigma2"
}

func (d *druhyP) zaloha() error {
	if d.zalohovano {
		return nil
	}
	if o, err := d.prikaz("cd " + d.etc() + " && tar czf " + zalohaEditace + ".nova bouquets.* userbouquet.* 2>&1 && mv -f " + zalohaEditace + ".nova " + zalohaEditace); err != nil {
		return errors.New("zálohu přehledů v druhém přijímači se nepodařilo vytvořit: " + box.Zkrat(o))
	}
	d.zalohovano = true
	return nil
}

func (d *druhyP) obnovSeznam() string {
	if o, _ := d.prikaz("wget -q -T 10 -O - 'http://127.0.0.1/web/servicelistreload?mode=2' 2>/dev/null"); strings.Contains(o, "True") {
		return "Druhý přijímač seznam načetl."
	}
	return "Druhý přijímač změny načte po restartu GUI (jeho webové rozhraní neodpovědělo)."
}

// DruhyPripoj: připojí druhý přijímač (staré spojení zavře)
func DruhyPripoj(adresa, heslo string) (string, error) {
	adresa = strings.TrimSpace(adresa)
	if adresa == "" {
		return "", errors.New("zadej IP adresu druhého přijímače")
	}
	if a, _, ok := box.Udaje(); ok && a == adresa && os.Getenv("SAT_ETC2") == "" {
		return "", errors.New("to je přijímač, ke kterému je program už připojený – zadej IP toho druhého")
	}
	k, err := box.Vytoc(adresa, heslo)
	if err != nil {
		return "", err
	}
	d := &druhyP{k: k, adresa: adresa}
	o, _ := d.prikaz(`grep -E "^(displaybrand|displaymodel|machinebrand|machinename)=" /usr/lib/enigma.info 2>/dev/null; echo "@@"; cat /etc/hostname 2>/dev/null`)
	info, sit, _ := strings.Cut(o, "@@")
	v := map[string]string{}
	for _, l := range strings.Split(info, "\n") {
		if a, b, ok := strings.Cut(strings.TrimSpace(l), "="); ok {
			v[a] = strings.Trim(strings.TrimSpace(b), `'"`)
		}
	}
	d.nazev = strings.TrimSpace(v["displaybrand"] + " " + v["displaymodel"])
	if d.nazev == "" {
		d.nazev = strings.TrimSpace(v["machinebrand"] + " " + v["machinename"])
	}
	if d.nazev == "" {
		d.nazev = strings.TrimSpace(sit)
	}
	if o, _ := d.prikaz("[ -f " + d.etc() + "/bouquets.tv ] && echo ANO"); !strings.Contains(o, "ANO") {
		k.Close()
		return "", errors.New("v druhém přijímači není seznam kanálů (bouquets.tv)")
	}
	druhyMu.Lock()
	if druhy != nil {
		druhy.k.Close()
	}
	druhy, zaloha = d, nil
	druhyMu.Unlock()
	return d.nazev, nil
}

func DruhyOdpoj() {
	druhyMu.Lock()
	if druhy != nil {
		druhy.k.Close()
		druhy = nil
	}
	zaloha = nil
	druhyMu.Unlock()
}

type prehledS struct {
	Soubor, Nazev, Text string
	Pol                 []Polozka
}

// snimek: přehledy (v pořadí bouquets.<druh>) a názvy kanálů z lamedb
func snimek(p prijimacK, druh string) ([]prehledS, map[string]string, error) {
	o, err := p.prikaz("cat " + p.etc() + "/bouquets." + druh)
	if err != nil {
		return nil, nil, errors.New("přijímač nemá soubor bouquets." + druh)
	}
	soubory := souboryPrehledu(o)
	var c strings.Builder
	c.WriteString("cd " + p.etc() + " && for f in")
	for _, s := range soubory {
		c.WriteString(" '" + s + "'") // ReSoubor: jen písmena, číslice, _ . + -
	}
	c.WriteString(`; do echo "@@E2S@@ $f"; cat "$f" 2>/dev/null; done; echo "@@E2S@@ lamedb"; cat lamedb 2>/dev/null`)
	if len(soubory) == 0 {
		c.Reset()
		c.WriteString(`cd ` + p.etc() + ` && echo "@@E2S@@ lamedb"; cat lamedb 2>/dev/null`)
	}
	o, err = p.prikaz(c.String())
	if err != nil && o == "" {
		return nil, nil, errors.New("přehledy se nepodařilo načíst")
	}
	casti := map[string]string{}
	for _, k := range strings.Split(o, "@@E2S@@ ")[1:] {
		jm, t, _ := strings.Cut(k, "\n")
		casti[strings.TrimSpace(jm)] = t
	}
	a, n := sestavSnimek(soubory, casti)
	return a, n, nil
}

func souboryPrehledu(bq string) []string {
	var soubory []string
	for _, r := range strings.Split(bq, "\n") {
		if m := reOdkaz.FindStringSubmatch(r); m != nil && kanaly.ReSoubor.MatchString(m[1]) && !obsahuje(soubory, m[1]) {
			soubory = append(soubory, m[1])
		}
	}
	return soubory
}

// sestavSnimek: casti = obsah souborů podle jména (a „lamedb“)
func sestavSnimek(soubory []string, casti map[string]string) ([]prehledS, map[string]string) {
	nazvy := kanaly.NazvyLamedb(casti["lamedb"])
	var out []prehledS
	for _, s := range soubory {
		t, ok := casti[s]
		if !ok {
			continue
		}
		n, pol := prehledPolozky(t, nazvy)
		if n == "" {
			n = s
		}
		out = append(out, prehledS{Soubor: s, Nazev: n, Text: t, Pol: pol})
	}
	return out, nazvy
}

// POROVNANI_ZALOHA_V1: místo druhého přijímače záloha z počítače (jen čtení – přehled z ní jde převzít sem)
type zalohaP struct {
	jmeno   string
	soubory map[string][]byte
}

var zaloha *zalohaP

func zalohaTed() *zalohaP { druhyMu.Lock(); defer druhyMu.Unlock(); return zaloha }

func snimekZalohy(z *zalohaP, druh string) []prehledS {
	casti := map[string]string{}
	for k, v := range z.soubory {
		casti[k] = string(v)
	}
	a, _ := sestavSnimek(souboryPrehledu(casti["bouquets."+druh]), casti)
	return a
}

// ZalohaNacti: záloha (soubory kanálů už vybrané z archivu) nahradí druhý přijímač
func ZalohaNacti(jmeno string, soubory map[string][]byte) {
	druhyMu.Lock()
	if druhy != nil {
		druhy.k.Close()
		druhy = nil
	}
	zaloha = &zalohaP{jmeno: jmeno, soubory: soubory}
	druhyMu.Unlock()
}

// klicPolozky: totožnost položky napříč přijímači (kanál podle odkazu, oddělovač podle textu)
func klicPolozky(p Polozka) string {
	switch p.Druh {
	case "znacka":
		return "znacka|" + strings.ToLower(strings.TrimSpace(p.Nazev))
	case "cislo":
		return ""
	}
	return klicRef(p.Ref)
}

func normText(t string) string {
	var r []string
	for _, l := range strings.Split(strings.ReplaceAll(t, "\r", ""), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			r = append(r, l)
		}
	}
	return strings.Join(r, "\n")
}

type Rozdil struct {
	Nazev   string   `json:"nazev"`
	NazevB  string   `json:"nazevB,omitempty"`
	SouborA string   `json:"souborA,omitempty"`
	SouborB string   `json:"souborB,omitempty"`
	Stav    string   `json:"stav"` // stejny | lisi | jenA | jenB
	PocetA  int      `json:"pocetA"`
	PocetB  int      `json:"pocetB"`
	NavicA  []string `json:"navicA,omitempty"` // jen tady
	NavicB  []string `json:"navicB,omitempty"` // jen v druhém
	Poradi  bool     `json:"poradi,omitempty"` // společné kanály v jiném pořadí
	Nazvy   int      `json:"nazvy,omitempty"`  // společné kanály s jiným názvem
	Nazev2  bool     `json:"nazev2,omitempty"` // přehled se jmenuje jinak
}

func pocetKanalu(pol []Polozka) int {
	n := 0
	for _, p := range pol {
		if p.Druh != "znacka" && p.Druh != "cislo" {
			n++
		}
	}
	return n
}

// porovnej: páry přehledů – nejdřív stejný soubor, pak stejný název (bez ohledu na velikost písmen)
func porovnej(a, b []prehledS) []Rozdil {
	parB := make([]int, len(a))
	pouzito := make([]bool, len(b))
	for i := range a {
		parB[i] = -1
		for j := range b {
			if !pouzito[j] && a[i].Soubor == b[j].Soubor {
				parB[i], pouzito[j] = j, true
				break
			}
		}
	}
	for i := range a {
		if parB[i] >= 0 {
			continue
		}
		for j := range b {
			if !pouzito[j] && strings.EqualFold(strings.TrimSpace(a[i].Nazev), strings.TrimSpace(b[j].Nazev)) {
				parB[i], pouzito[j] = j, true
				break
			}
		}
	}
	var out []Rozdil
	for i, x := range a {
		r := Rozdil{Nazev: x.Nazev, SouborA: x.Soubor, PocetA: pocetKanalu(x.Pol), Stav: "jenA"}
		if parB[i] < 0 {
			out = append(out, r)
			continue
		}
		y := b[parB[i]]
		r.SouborB, r.PocetB, r.Stav = y.Soubor, pocetKanalu(y.Pol), "stejny"
		if y.Nazev != x.Nazev {
			r.NazevB, r.Nazev2 = y.Nazev, true
		}
		if normText(x.Text) == normText(y.Text) {
			out = append(out, r)
			continue
		}
		r.Stav = "lisi"
		vA, vB := map[string]Polozka{}, map[string]Polozka{}
		for _, p := range x.Pol {
			if k := klicPolozky(p); k != "" {
				vA[k] = p
			}
		}
		for _, p := range y.Pol {
			if k := klicPolozky(p); k != "" {
				vB[k] = p
			}
		}
		var sA, sB []string // společné v pořadí
		for _, p := range x.Pol {
			k := klicPolozky(p)
			if k == "" {
				continue
			}
			if q, ok := vB[k]; ok {
				sA = append(sA, k)
				if p.Druh != "znacka" && p.Nazev != q.Nazev {
					r.Nazvy++
				}
			} else if p.Druh != "znacka" {
				r.NavicA = append(r.NavicA, p.Nazev)
			}
		}
		for _, p := range y.Pol {
			k := klicPolozky(p)
			if k == "" {
				continue
			}
			if _, ok := vA[k]; ok {
				sB = append(sB, k)
			} else if p.Druh != "znacka" {
				r.NavicB = append(r.NavicB, p.Nazev)
			}
		}
		r.Poradi = strings.Join(sA, "\n") != strings.Join(sB, "\n")
		out = append(out, r)
	}
	for j, y := range b {
		if !pouzito[j] {
			out = append(out, Rozdil{Nazev: y.Nazev, SouborB: y.Soubor, PocetB: pocetKanalu(y.Pol), Stav: "jenB"})
		}
	}
	return out
}

// Porovnej: přehledy tohoto a druhého přijímače
func Porovnej(druh string) (map[string]any, error) {
	if druh != "tv" && druh != "radio" {
		return nil, errors.New("neznámý druh")
	}
	d, z := druhyTed(), zalohaTed()
	if d == nil && z == nil {
		return nil, errors.New("druhý přijímač není připojený")
	}
	a, _, err := snimek(hlavni{}, druh)
	if err != nil {
		return nil, err
	}
	if z != nil {
		return map[string]any{"druhy": z.jmeno, "zaloha": true, "rozdily": porovnej(a, snimekZalohy(z, druh))}, nil
	}
	b, _, err := snimek(d, druh)
	if err != nil {
		return nil, errors.New("druhý přijímač: " + err.Error())
	}
	return map[string]any{"druhy": d.nazev, "adresa": d.adresa, "rozdily": porovnej(a, b)}, nil
}

// Prenes: smer „sem“ = přehled z druhého přijímače do tohoto, „tam“ = z tohoto do druhého. Přehled se v cíli přepíše
// celý (stejný soubor nebo spárovaný podle názvu); když tam není, založí se a zařadí na konec seznamu přehledů.
func Prenes(smer, druh, souborA, souborB string) (string, error) {
	if druh != "tv" && druh != "radio" {
		return "", errors.New("neznámý druh")
	}
	d, zal := druhyTed(), zalohaTed()
	if d == nil && zal == nil {
		return "", errors.New("druhý přijímač není připojený")
	}
	if zal != nil && smer != "sem" {
		return "", errors.New("do zálohy se nezapisuje – přehled z ní jde jen převzít sem")
	}
	var z, c prijimacK = d, hlavni{}
	if zal != nil {
		z = zal
	}
	zS, cS, kam := souborB, souborA, "sem"
	if zal != nil {
		kam = "ze zálohy sem"
	}
	if smer == "tam" {
		z, c, zS, cS, kam = hlavni{}, d, souborA, souborB, "do druhého přijímače"
	} else if smer != "sem" {
		return "", errors.New("neznámý směr")
	}
	if !kanaly.ReSoubor.MatchString(zS) || (cS != "" && !kanaly.ReSoubor.MatchString(cS)) {
		return "", errors.New("neplatný název přehledu")
	}
	if !strings.HasSuffix(zS, "."+druh) {
		return "", errors.New("přehled nepatří do tohoto druhu")
	}
	t, err := z.prikaz("cat " + z.etc() + "/'" + zS + "'")
	if err != nil || !strings.Contains(t, "#NAME") && !strings.Contains(t, "#SERVICE") {
		return "", errors.New("přehled " + zS + " se nepodařilo načíst")
	}
	nazev, pol := prehledPolozky(t, nil)
	if nazev == "" {
		nazev = zS
	}
	// kanály, které cíl nemá naladěné (jiný satelit/sken) – zobrazí se tam jako chybějící
	ld, _ := c.prikaz("cat " + c.etc() + "/lamedb 2>/dev/null")
	nazvyC := kanaly.NazvyLamedb(ld)
	chybi := 0
	if len(nazvyC) > 0 {
		for _, p := range pol {
			if p.Druh != "kanal" {
				continue
			}
			_, k, typ, _ := rozeberRef(p.Ref)
			if nazvyC[k+"|"+typ] == "" && nazvyC[k] == "" {
				chybi++
			}
		}
	}
	bq, err := c.prikaz("cat " + c.etc() + "/bouquets." + druh)
	if err != nil {
		return "", errors.New("cílový přijímač nemá soubor bouquets." + druh)
	}
	if cS != "" && !strings.Contains(bq, `FROM BOUQUET "`+cS+`"`) {
		cS = "" // mezitím ho někdo smazal – založit znovu
	}
	if err := c.zaloha(); err != nil {
		return "", err
	}
	novy := cS == ""
	if novy {
		cS = zS
		for i := 2; ; i++ {
			if o, _ := c.prikaz("[ -e " + c.etc() + "/'" + cS + "' ] && echo ANO"); !strings.Contains(o, "ANO") {
				break
			}
			cS = fmt.Sprintf("%s_%d.%s", strings.TrimSuffix(zS, "."+druh), i, druh)
		}
	}
	if err := c.zapis(c.etc()+"/"+cS, strings.ReplaceAll(t, "\r", "")); err != nil {
		return "", errors.New("přehled se nepodařilo zapsat")
	}
	if novy {
		if _, err := c.prikaz(`printf '%s\n' '#SERVICE 1:7:1:0:0:0:0:0:0:0:FROM BOUQUET "` + cS + `" ORDER BY bouquet' >> ` + c.etc() + "/bouquets." + druh); err != nil {
			return "", errors.New("přehled se nepodařilo zařadit do seznamu přehledů")
		}
	}
	if _, ok := c.(hlavni); ok {
		Reset() // editor: názvy a záloha platí dál, jen ať se přehledy načtou znovu
		edMu.Lock()
		edZalohovano = true
		edMu.Unlock()
	}
	m := fmt.Sprintf("Přehled „%s“ přenesen %s (položek: %d", nazev, kam, len(pol))
	if novy {
		m += ", nový přehled na konci seznamu"
	}
	m += "). "
	if chybi > 0 {
		m += fmt.Sprintf("Pozor: v cílovém přijímači nejsou naladěné kanály z tohoto přehledu (počet: %d) – zobrazí se jako chybějící. ", chybi)
	}
	return m + c.obnovSeznam(), nil
}

// ZnamePrijimace: dříve připojené přijímače (IP a název) pro výběr druhého
func ZnamePrijimace() []map[string]string {
	var out []map[string]string
	for ip, n := range box.Znami() {
		out = append(out, map[string]string{"ip": ip, "nazev": n})
	}
	sort.Slice(out, func(i, j int) bool { return out[i]["ip"] < out[j]["ip"] })
	return out
}

// zalohaP jako zdroj pro Prenes (jen čtení: „cat <etc>/'soubor'“)
func (z *zalohaP) prikaz(c string) (string, error) {
	if i := strings.Index(c, "/'"); strings.HasPrefix(c, "cat ") && i > 0 && strings.HasSuffix(c, "'") {
		if b, ok := z.soubory[c[i+2:len(c)-1]]; ok {
			return string(b), nil
		}
	}
	return "", errors.New("v záloze není")
}
func (z *zalohaP) zapis(string, string) error { return errors.New("do zálohy se nezapisuje") }
func (z *zalohaP) etc() string                { return "" }
func (z *zalohaP) zaloha() error              { return nil }
func (z *zalohaP) obnovSeznam() string        { return "" }
