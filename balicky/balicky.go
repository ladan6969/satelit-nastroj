// Package balicky: pluginy a softcamy v přijímači (28. 11. 2026, uživatel: „instalovat softcam feed, nahrát emulátory,
// pracovat s pluginy – vyhledat a instalovat, editovat emulátory“). Hledání ve feedu (opkg list), instalace
// a odinstalace, softcam feed, přepnutí aktivního softcamu, nahrání emulátoru nebo .ipk z počítače (a jeho smazání),
// úprava konfigurace OSCamu/NCamu a jeho log.
package balicky

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"satelit-nastroj/box"
	"satelit-nastroj/kanaly"
	"satelit-nastroj/prubeh"
)

// FeedURL: instalátor softcam feedu (oe-alliance / openATV; dřív updates.mynonpublic.com/oea/feed, ten sem přesměrovává).
var FeedURL = "https://raw.githubusercontent.com/SusanOV/softcamfeed/main/oea/feed"

var reBalik = regexp.MustCompile(`^[a-z0-9][a-z0-9+._-]{1,120}$`)

// Uloha: běžící akce (instalace, feed, restart GUI) s logem – okno se ptá na /bal/stav.
var Uloha = &prubeh.Prubeh{}

// ── seznam balíků ────────────────────────────────────────────────────────

type Balik struct {
	Nazev        string `json:"nazev"`
	Verze        string `json:"verze"`
	Popis        string `json:"popis,omitempty"`
	Nainstalovan string `json:"nainstalovan,omitempty"` // nainstalovaná verze
	Kat          string `json:"kat,omitempty"`          // KATEGORIE_V1: kategorie pluginu (extensions, systemplugins…)
}

// KATEGORIE_V1 (1. 12. 2026, uživatel: „pluginy jsou dělené do kategorií“): kategorie = slovo za enigma2-plugin-
// (enigma2-plugin-extensions-epgsearch → extensions), ostatní balíky „ostatni“
func Kategorie(n string) string {
	if !strings.HasPrefix(n, "enigma2-plugin-") {
		if druh(n) == "softcamy" {
			return "softcams"
		}
		return "ostatni"
	}
	k := strings.TrimPrefix(n, "enigma2-plugin-")
	if i := strings.Index(k, "-"); i > 0 {
		k = k[:i]
	}
	return k
}

// NazevKat: česky pro okno (neznámé zůstanou tak, jak jsou v názvu)
var NazevKat = map[string]string{
	"extensions": "Rozšíření", "systemplugins": "Systémové", "skins": "Skiny", "skincomponents": "Součásti skinů",
	"drivers": "Ovladače", "softcams": "Softcamy", "picons": "Picony", "settings": "Seznamy kanálů",
	"font": "Písma", "fonts": "Písma", "languages": "Jazyky", "locale": "Jazyky", "po": "Jazyky", "display": "Displej",
	"weblinks": "Webové odkazy", "skinpacks": "Balíčky skinů", "lcdpicons": "Picony na displej", "subscription": "Předplatné", "security": "Zabezpečení", "potrzebne": "Potřebné", "ostatni": "Ostatní balíky",
}

type KatPocet struct {
	Kat    string `json:"kat"`
	Nazev  string `json:"nazev"`
	Pocet  int    `json:"pocet"`
	Instal int    `json:"instal"`
}

var (
	mu      sync.Mutex
	feed    []Balik // opkg list (načte se jednou za připojení)
	instal  map[string]string
	nacteno bool
)

// Reset: nové připojení – seznamy znovu.
func Reset() {
	mu.Lock()
	feed, instal, nacteno = nil, nil, false
	curlZkouseno = false // nový přijímač – curl zkusit doinstalovat znovu
	mu.Unlock()
}

// rozeber řádky „název - verze - popis“
func rozeber(o string) []Balik {
	var out []Balik
	for _, r := range strings.Split(o, "\n") {
		if r == "" || r[0] == ' ' || r[0] == '\t' {
			continue // pokračování víceřádkového popisu
		}
		p := strings.SplitN(r, " - ", 3)
		if len(p) < 2 || !reBalik.MatchString(strings.TrimSpace(p[0])) {
			continue
		}
		b := Balik{Nazev: strings.TrimSpace(p[0]), Verze: strings.TrimSpace(p[1])}
		if len(p) == 3 {
			b.Popis = strings.TrimSpace(p[2])
		}
		out = append(out, b)
	}
	return out
}

func nacti(znovu bool) error {
	mu.Lock()
	hotovo := nacteno && !znovu
	mu.Unlock()
	if hotovo {
		return nil
	}
	o, err := box.Prikaz("opkg list 2>/dev/null")
	if err != nil && o == "" {
		return errors.New("seznam balíků nejde načíst (opkg)")
	}
	i, _ := box.Prikaz("for f in /var/lib/opkg/status /usr/lib/opkg/status /var/lib/dpkg/status; do [ -f $f ] && cat $f && break; done; true")
	n := rozeberStatus(i) // bez zámku opkg (souběh s jinou akcí)
	f := rozeber(o)
	mu.Lock()
	feed, instal, nacteno = f, n, true
	mu.Unlock()
	return nil
}

// Druh balíku podle názvu (pro filtr v okně)
func druh(n string) string {
	switch {
	case strings.Contains(n, "softcams-") || strings.HasPrefix(n, "softcam-") || strings.Contains(n, "-softcam"):
		return "softcamy"
	case strings.HasPrefix(n, "enigma2-plugin-"):
		return "pluginy"
	}
	return "ostatni"
}

// Hledej ve feedu i v nainstalovaných. druh: pluginy | softcamy | vse | nainstalovane
func Hledej(q, d string) ([]Balik, int, error) {
	b, n, _, err := HledejKat(q, d, "")
	return b, n, err
}

// HledejKat: jako Hledej, navíc jen kategorie kat ("" = všechny) a počty po kategoriích (bez ohledu na kat)
func HledejKat(q, d, kat string) ([]Balik, int, []KatPocet, error) {
	if err := nacti(false); err != nil {
		return nil, 0, nil, err
	}
	pocty := map[string]*KatPocet{}
	q = kanaly.BezDia(strings.TrimSpace(q))
	mu.Lock()
	defer mu.Unlock()
	videno := map[string]bool{}
	var out []Balik
	pridej := func(b Balik) {
		if videno[b.Nazev] {
			return
		}
		if d == "nainstalovane" && instal[b.Nazev] == "" {
			return
		}
		if d != "vse" && d != "nainstalovane" && druh(b.Nazev) != d {
			return
		}
		if q != "" && !strings.Contains(kanaly.BezDia(b.Nazev), q) && !strings.Contains(kanaly.BezDia(b.Popis), q) {
			return
		}
		videno[b.Nazev] = true
		b.Nainstalovan = instal[b.Nazev]
		b.Kat = Kategorie(b.Nazev)
		kp := pocty[b.Kat]
		if kp == nil {
			kp = &KatPocet{Kat: b.Kat, Nazev: NazevKat[b.Kat]}
			if kp.Nazev == "" {
				kp.Nazev = b.Kat
			}
			pocty[b.Kat] = kp
		}
		kp.Pocet++
		if b.Nainstalovan != "" {
			kp.Instal++
		}
		if kat != "" && b.Kat != kat {
			return
		}
		out = append(out, b)
	}
	for _, b := range feed {
		pridej(b)
	}
	for n, v := range instal { // nainstalované, které ve feedu nejsou (ručně nahrané .ipk)
		pridej(Balik{Nazev: n, Verze: v})
	}
	sort.Slice(out, func(i, j int) bool {
		if (out[i].Nainstalovan != "") != (out[j].Nainstalovan != "") {
			return out[i].Nainstalovan != ""
		}
		if (out[i].Kat == "ostatni") != (out[j].Kat == "ostatni") { // KATEGORIE_V1: pluginy před knihovnami
			return out[j].Kat == "ostatni"
		}
		return out[i].Nazev < out[j].Nazev
	})
	celkem := len(out)
	if len(out) > 400 {
		out = out[:400]
	}
	kats := make([]KatPocet, 0, len(pocty))
	for _, k := range pocty {
		kats = append(kats, *k)
	}
	sort.Slice(kats, func(i, j int) bool { // nejvíc balíků nahoře, „ostatní“ na konec
		if (kats[i].Kat == "ostatni") != (kats[j].Kat == "ostatni") {
			return kats[j].Kat == "ostatni"
		}
		if kats[i].Pocet != kats[j].Pocet {
			return kats[i].Pocet > kats[j].Pocet
		}
		return kats[i].Nazev < kats[j].Nazev
	})
	return out, celkem, kats, nil
}

// StariFeedu: kolik sekund je seznam balíků (opkg update) starý; -1 = žádný seznam
func StariFeedu() int64 {
	o, _ := box.Prikaz(`d=/var/lib/opkg/lists; [ -d /usr/lib/opkg/lists ] && [ ! -d $d ] && d=/usr/lib/opkg/lists
f=$(ls -t $d 2>/dev/null | head -n 1); if [ -n "$f" ]; then echo $(( $(date +%s) - $(stat -c %Y "$d/$f") )); else echo -1; fi`)
	n, err := strconv.ParseInt(strings.TrimSpace(o), 10, 64)
	if err != nil {
		return -1
	}
	return n
}

// ── akce na pozadí ───────────────────────────────────────────────────────

func nahrava() bool { return box.Nahrava() }

// Spust spustí akci na pozadí; false = jiná ještě běží.
func spust(f func(p *prubeh.Prubeh) error) error {
	if !Uloha.Zacni() {
		return errors.New("jiná akce ještě běží")
	}
	go func() {
		err := f(Uloha)
		Reset()
		Uloha.Konec(err)
	}()
	return nil
}

const cekejNaOpkg = box.CekejNaOpkg

func opkg(p *prubeh.Prubeh, prikaz string) error {
	o, err := box.Prikaz(cekejNaOpkg + prikaz + " 2>&1")
	for pokus := 0; pokus < 3 && strings.Contains(o, "Could not lock"); pokus++ { // zámek drží proces, který pidof nevidí
		p.Zapis("Jiná instalace v přijímači ještě běží, čekám a zkouším znovu…")
		time.Sleep(15 * time.Second)
		o, err = box.Prikaz(cekejNaOpkg + prikaz + " 2>&1")
	}
	for _, r := range strings.Split(strings.TrimSpace(o), "\n") {
		if r = strings.TrimSpace(r); r != "" && !strings.HasPrefix(r, "Downloading") && !strings.HasPrefix(r, "Updated source") {
			p.Zapis(r)
		}
	}
	if err == nil && reNevybrano.MatchString(o) { // BLOKUJE_V1: opkg odmítl novou verzi, ale skončil kódem 0 („… is up to date“)
		err = errors.New("nevybráno")
	}
	if err != nil {
		if cb := rozborBlokovani(o); cb != nil { // BLOKUJE_V1: napsat, který nainstalovaný balík instalaci brání
			p.Zapis("Blokující balík pro " + cb.Cil + ": " + popisBlokujicich(cb.Bl) + " – nejspíš z cizího zdroje. " +
				"Odeber ho: Archiv CZSK → zaškrtni „Odebrat balíky, které instalaci brání“, nebo Terminál přijímače → opkg remove --force-depends " +
				strings.Join(jmenaBlokujicich(cb.Bl), " "))
			return cb
		}
		return errors.New("opkg skončil chybou – podrobnosti jsou v logu výše")
	}
	return nil
}

// opkgUpdate: opkg update, který při výpadku jednoho feedu nekončí (uživatel 28. 11.: „opkg skončil chybou – proč to
// nepřeskočí“). Chyba jen tehdy, když se nenačetl žádný seznam.
func opkgUpdate(p *prubeh.Prubeh) error {
	o, err := box.Prikaz(cekejNaOpkg + "opkg update 2>&1")
	if err == nil {
		return nil
	}
	nacteno, vadne := 0, []string{}
	for _, r := range strings.Split(o, "\n") {
		r = strings.TrimSpace(r)
		switch {
		case strings.HasPrefix(r, "Updated source") || strings.HasPrefix(r, "Downloading") && !strings.Contains(r, "rror"):
			nacteno++
		case strings.Contains(r, "rror") || strings.Contains(r, "ailed"):
			vadne = append(vadne, r)
		}
	}
	for _, r := range vadne {
		p.Zapis("Přeskočeno: " + r)
	}
	if nacteno == 0 {
		return errors.New("žádný seznam balíků nejde načíst – zkontroluj internet v přijímači")
	}
	p.Zapis(fmt.Sprintf("Upozornění: %d zdrojů balíků nejde načíst (výpadek nebo zrušený feed), ostatní jsou načtené – pokračuji.", len(vadne)))
	return nil
}

// instalujPoJednom: každý balík zvlášť; chybějící nebo chybný se přeskočí, chyba jen když nejde žádný
func instalujPoJednom(p *prubeh.Prubeh, prikaz string, baliky []string, od, do int) ([]string, error) {
	return instalujPoJednomO(p, prikaz, baliky, od, do, false)
}

// instalujPoJednomO: odblokovat = BLOKUJE_V1, balík bránící instalaci odebrat a zkusit znovu
func instalujPoJednomO(p *prubeh.Prubeh, prikaz string, baliky []string, od, do int, odblokovat bool) ([]string, error) {
	var nejde []string
	for i, b := range baliky {
		p.Krok(fmt.Sprintf("Instaluji %s (%d/%d)…", b, i+1, len(baliky)), od+(do-od)*i/len(baliky))
		if err := opkgOdblokuj(p, prikaz+" "+b, odblokovat && !strings.HasPrefix(prikaz, "apt")); err != nil {
			nejde = append(nejde, b)
			p.Zapis("Přeskočeno: " + b + " se nepodařilo nainstalovat (v tomto image ve feedu není, nebo má chybu) – pokračuji dalším.")
		}
	}
	if len(nejde) == len(baliky) {
		return nejde, errors.New("nic z vybraného se nepodařilo nainstalovat – podrobnosti v logu")
	}
	return nejde, nil
}

func AktualizujFeed() error {
	return spust(func(p *prubeh.Prubeh) error {
		p.Krok("Načítám seznamy balíků (opkg update)…", 20)
		return opkgUpdate(p)
	})
}

func Instaluj(baliky []string) error {
	for _, b := range baliky {
		if !reBalik.MatchString(b) {
			return errors.New("neplatný název balíku: " + b)
		}
	}
	return spust(func(p *prubeh.Prubeh) error {
		if st := StariFeedu(); st < 0 || st > 3600 { // starý seznam → opkg by chtěl verze, které už na serveru nejsou (404)
			p.Krok("Načítám aktuální seznam balíků (opkg update)…", 15)
			opkgUpdate(p)
		}
		nejde, err := instalujPoJednom(p, "opkg install", baliky, 30, 95)
		if err != nil {
			return err
		}
		if len(nejde) > 0 {
			p.Zapis("Nenainstalováno: " + strings.Join(nejde, ", ") + ".")
		}
		p.Zapis("Hotovo. Nové pluginy se ukážou po restartu GUI.")
		return nil
	})
}

func Odinstaluj(baliky []string) error {
	for _, b := range baliky {
		if !reBalik.MatchString(b) {
			return errors.New("neplatný název balíku: " + b)
		}
	}
	return spust(func(p *prubeh.Prubeh) error {
		p.Krok("Odinstalovávám "+strings.Join(baliky, ", ")+"…", 30)
		if err := opkg(p, "opkg remove --autoremove "+strings.Join(baliky, " ")); err != nil {
			return err
		}
		p.Zapis("Odinstalováno. Změna se v menu projeví po restartu GUI.")
		return nil
	})
}

// RestartGUI: restart Enigmy (nové pluginy); ne při nahrávání.
func RestartGUI() error {
	if nahrava() {
		return errors.New("přijímač právě nahrává, GUI restartuj až po skončení nahrávání")
	}
	return spust(func(p *prubeh.Prubeh) error {
		p.Krok("Restartuji GUI přijímače…", 30)
		// zastavit, počkat na uložení nastavení Enigmou, spustit a čekat (i bez OpenWebif – přes pomocníka)
		if err := box.RestartGUIaCekej(); err != nil {
			return err
		}
		p.Zapis("GUI znovu běží.")
		return nil
	})
}

// SoftcamFeed nainstaluje softcam feed: skript stáhne program (přijímač nemusí umět https) a pustí ho v bash.
func SoftcamFeed() error {
	// OBRAZY_V1: secret feed oe-alliance patří jen k imagům oe-alliance (openATV, OpenViX, OpenBH…); OpenPLi má
	// softcamy (OSCam, CCcam…) přímo ve svém feedu a cizí zdroj balíků by mu rozbil aktualizace
	if o := box.ZjistiObraz(); !o.SoftcamFeed {
		n := o.Nazev
		if n == "" {
			n = "Tento image"
		}
		return errors.New(n + " nepatří k oe-alliance – softcam feed se do něj neinstaluje (OpenPLi má softcamy přímo ve svém feedu, vyhledej je níže)")
	}
	return spust(func(p *prubeh.Prubeh) error {
		p.Krok("Stahuji instalátor softcam feedu…", 10)
		q, _ := http.NewRequest("GET", FeedURL, nil)
		q.Header.Set("User-Agent", box.UA)
		r, err := (&http.Client{Timeout: 30 * time.Second}).Do(q)
		if err != nil {
			return errors.New("instalátor feedu nejde stáhnout, zkontroluj internet v počítači")
		}
		defer r.Body.Close()
		skript, err := io.ReadAll(io.LimitReader(r.Body, 256<<10))
		if err != nil || r.StatusCode != 200 || !bytes.HasPrefix(skript, []byte("#!/bin/bash")) || !bytes.Contains(skript, []byte("secret-feed")) {
			return errors.New("stažený instalátor feedu nevypadá správně, přijímač jsem nezměnil")
		}
		if o, _ := box.Prikaz("command -v bash"); strings.TrimSpace(o) == "" {
			return errors.New("přijímač nemá bash, který instalátor feedu potřebuje")
		}
		p.Krok("Instaluji softcam feed (opkg update a softcam-feed-universal, chvíli to trvá)…", 30)
		o, err := box.PrikazVstup("bash -s 2>&1", bytes.NewReader(skript))
		for _, x := range strings.Split(strings.TrimSpace(o), "\n") {
			if x = strings.TrimSpace(x); x != "" {
				p.Zapis(x)
			}
		}
		if err != nil || !strings.Contains(o, "succesfully installed") {
			return errors.New("instalace softcam feedu se nepovedla")
		}
		// skript dělá opkg update jen potichu (>/dev/null) – načíst seznam znovu viditelně, ať jsou softcamy z feedu hned k dispozici
		p.Krok("Načítám seznam balíků i ze softcam feedu (opkg update)…", 80)
		if err := opkgUpdate(p); err != nil {
			return errors.New("feed je přidaný, ale seznamy balíků nejdou načíst – zkus „Načíst feed znovu“")
		}
		p.Zapis("Softcam feed je nainstalovaný a seznam balíků načtený. Softcamy najdeš v seznamu pod volbou Softcamy.")
		return nil
	})
}

// ── stav softcamů ────────────────────────────────────────────────────────

func Stav() (map[string]any, error) {
	o, err := box.Prikaz(box.IVInfo + `I=$(ivinfo '' | cut -d'|' -f1)
echo "distro=${I%% *}"
echo "verze=$(echo "$I" | cut -s -d' ' -f2-)"
echo "arch=$(uname -m)"
ls /etc/opkg/*secret-feed*.conf >/dev/null 2>&1 && echo feed=1
echo "aktivni=$(readlink /etc/init.d/softcam 2>/dev/null)"
for f in /etc/init.d/softcam.*; do [ -e "$f" ] && echo "cam=${f#/etc/init.d/softcam.}"; done
command -v bash >/dev/null && echo bash=1
true`)
	if err != nil && o == "" {
		return nil, errors.New("přijímač neodpovídá")
	}
	m := map[string]any{"feed": false, "bash": false}
	cams := []string{}
	for _, r := range strings.Split(o, "\n") {
		k, v, ok := strings.Cut(strings.TrimSpace(r), "=")
		if !ok {
			continue
		}
		switch k {
		case "cam":
			cams = append(cams, v)
		case "feed", "bash":
			m[k] = true
		case "aktivni":
			m[k] = strings.TrimPrefix(v, "softcam.")
		default:
			m[k] = v
		}
	}
	m["softcamy"] = cams
	m["nahrane"] = nahrane()
	m["stariFeedu"] = StariFeedu()
	return m, nil
}

var reCam = regexp.MustCompile(`^[A-Za-z0-9._+-]{1,60}$`)

// AktivujSoftcam přepne /etc/init.d/softcam na zvolený (jako menu Softcam v openATV) a spustí ho.
func AktivujSoftcam(cam string) error {
	if !reCam.MatchString(cam) {
		return errors.New("neplatný softcam")
	}
	return spust(func(p *prubeh.Prubeh) error {
		p.Krok("Přepínám softcam na "+cam+"…", 30)
		o, _ := box.Prikaz(`[ -x /etc/init.d/softcam.` + cam + ` ] || { echo CHYBI; exit 0; }
[ -e /etc/init.d/softcam ] && /etc/init.d/softcam stop >/dev/null 2>&1
ln -sf softcam.` + cam + ` /etc/init.d/softcam && /etc/init.d/softcam start >/dev/null 2>&1; sleep 2; echo HOTOVO`)
		if strings.Contains(o, "CHYBI") {
			return errors.New("softcam " + cam + " v přijímači není")
		}
		if !strings.Contains(o, "HOTOVO") {
			return errors.New("přepnutí se nepovedlo: " + box.Zkrat(o))
		}
		p.Zapis("Aktivní softcam: " + cam + ".")
		return nil
	})
}

// RestartSoftcam restartuje aktivní softcam.
func RestartSoftcam() error {
	return spust(func(p *prubeh.Prubeh) error {
		p.Krok("Restartuji softcam…", 30)
		return restartujSoftcam(p)
	})
}

// restartujSoftcam: restart přes /etc/init.d/softcam a ověření, že běží nový proces. Když se stop nepovede, start jen
// ohlásí „already started“ a starý proces běží dál se starým nastavením (uživatel 28. 11.: „restartovat softcam
// nenačte změny“) – pak se starý proces ukončí a softcam se spustí znovu.
func restartujSoftcam(p *prubeh.Prubeh) error {
	o, _ := box.Prikaz(`[ -x /etc/init.d/softcam ] || { echo NIC; exit 0; }
C=$(basename "$(readlink -f /etc/init.d/softcam)" | sed 's/^softcam\.//')
[ "$C" = None ] && { echo NONE; exit 0; }
pidy() { for q in /proc/[0-9]*; do [ "$(readlink -f $q/exe 2>/dev/null)" = "/usr/bin/$C" ] && echo ${q#/proc/}; done | sort | tr '\n' ' '; }
A=$(pidy); /etc/init.d/softcam stop >/dev/null 2>&1; sleep 2
Z=$(pidy); if [ -n "$Z" ]; then kill $Z 2>/dev/null; sleep 2; Z=$(pidy); [ -n "$Z" ] && kill -9 $Z 2>/dev/null; sleep 1; rm -f /var/tmp/$C.pid; echo VYNUCENO; fi
/etc/init.d/softcam start >/dev/null 2>&1; sleep 3; B=$(pidy)
echo "C=$C"; echo "A=$A"; echo "B=$B"`)
	switch {
	case strings.Contains(o, "NIC"):
		return errors.New("přijímač nemá nastavený softcam (/etc/init.d/softcam)")
	case strings.Contains(o, "NONE"):
		return errors.New("v přijímači není zvolený žádný softcam (None) – vyber ho v sekci Pluginy a softcamy")
	}
	var c, a, b string
	for _, r := range strings.Split(o, "\n") {
		k, v, _ := strings.Cut(strings.TrimSpace(r), "=")
		switch k {
		case "C":
			c = v
		case "A":
			a = strings.TrimSpace(v)
		case "B":
			b = strings.TrimSpace(v)
		}
	}
	if strings.Contains(o, "VYNUCENO") {
		p.Zapis("Softcam se běžně nezastavil – ukončil jsem ho a spustil znovu.")
	}
	if b == "" {
		return errors.New(c + " se po restartu nespustil – zkontroluj nastavení (log v sekci Emulátory)")
	}
	if a != "" && a == b {
		return errors.New(c + " se nerestartoval (běží pořád stejný proces)")
	}
	p.Zapis(c + " je restartovaný a běží s novým nastavením.")
	return nil
}

// ── nahrání emulátoru nebo .ipk z počítače ───────────────────────────────

const seznamNahranych = "/etc/e2studio/emulatory"

var reJmeno = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+-]{0,60}$`)

// elfStroj: architektura z hlavičky ELF (e_machine) a sedí-li na přijímač (uname -m)
func elfStroj(h []byte, uname string) (string, bool, error) {
	if len(h) < 20 || !bytes.Equal(h[:4], []byte("\x7fELF")) {
		return "", false, errors.New("soubor není program pro Linux (ELF) ani balík .ipk")
	}
	var bo binary.ByteOrder = binary.LittleEndian
	if h[5] == 2 {
		bo = binary.BigEndian
	}
	stroj := map[uint16]string{40: "ARM", 183: "AArch64 (ARM 64 bit)", 8: "MIPS", 42: "SH4", 62: "x86-64", 3: "x86"}
	n := bo.Uint16(h[18:20])
	jm := stroj[n]
	if jm == "" {
		jm = fmt.Sprintf("neznámá (%d)", n)
	}
	sedi := map[string][]uint16{"armv7l": {40}, "armv7": {40}, "armv6l": {40}, "aarch64": {183, 40}, "mips": {8}, "mipsel": {8}, "sh4": {42}, "x86_64": {62, 3}, "i686": {3}}
	u := strings.TrimSpace(uname)
	for _, x := range sedi[u] {
		if x == n {
			return jm, true, nil
		}
	}
	if strings.HasPrefix(u, "mips") && n == 8 {
		return jm, true, nil
	}
	return jm, false, nil
}

func nahrane() []map[string]any {
	o, _ := box.Prikaz("cat " + seznamNahranych + " 2>/dev/null")
	out := []map[string]any{}
	for _, j := range strings.Fields(o) {
		if !reJmeno.MatchString(j) {
			continue
		}
		z, _ := box.Prikaz(`[ -f /usr/bin/` + j + `.pred-e2studio ] && echo Z; [ -f /usr/bin/` + j + ` ] && echo J`)
		if !strings.Contains(z, "J") {
			continue
		}
		out = append(out, map[string]any{"jmeno": j, "zaloha": strings.Contains(z, "Z")})
	}
	return out
}

// Nahraj: .ipk se nainstaluje přes opkg, program (OSCam, NCam…) se uloží do /usr/bin (starý se zazálohuje jen poprvé).
func Nahraj(jmeno string, data []byte) (string, error) {
	jmeno = path.Base(strings.ReplaceAll(jmeno, `\`, "/"))
	if !reJmeno.MatchString(jmeno) {
		return "", errors.New("název souboru může mít jen písmena bez háčků, číslice a . _ + -")
	}
	c, err := box.SFTP()
	if err != nil {
		return "", err
	}
	zapis := func(cil string) error {
		f, err := c.Create(cil)
		if err != nil {
			return err
		}
		if _, err := f.Write(data); err != nil {
			f.Close()
			return err
		}
		return f.Close()
	}
	if strings.HasSuffix(jmeno, ".ipk") {
		t := "/tmp/e2studio-" + jmeno
		if err := zapis(t); err != nil {
			return "", errors.New("balík nejde nahrát do /tmp: " + err.Error())
		}
		pred, _ := box.Prikaz("ls /etc/opkg 2>/dev/null; md5sum /etc/opkg/*.conf 2>/dev/null")
		o, err := box.Prikaz(cekejNaOpkg + "opkg install --force-reinstall " + t + " 2>&1; e=$?; rm -f " + t + "; exit $e")
		Reset()
		if err != nil {
			return "", errors.New("instalace balíku selhala: " + chybaZavislosti(o) + box.Zkrat(o))
		}
		zprava := "Balík je nainstalovaný. " + box.Zkrat(o)
		// balík přidal nebo změnil feed (např. softcam-feed-universal) → bez opkg update by jeho balíky nebyly vidět
		if po, _ := box.Prikaz("ls /etc/opkg 2>/dev/null; md5sum /etc/opkg/*.conf 2>/dev/null"); po != pred {
			if u, err := box.Prikaz(cekejNaOpkg + "opkg update 2>&1"); err != nil {
				zprava += " Balík změnil zdroje balíků, ale opkg update skončil chybou: " + box.Zkrat(u)
			} else {
				zprava += " Balík přidal zdroj balíků – seznam je načtený znovu (opkg update)."
			}
		}
		return zprava, nil
	}
	u, _ := box.Prikaz("uname -m")
	arch, sedi, err := elfStroj(data, u)
	if err != nil {
		return "", err
	}
	if !sedi {
		return "", fmt.Errorf("program je pro procesor %s, přijímač má %s – takový by nešel spustit. Stáhni verzi pro %s", arch, strings.TrimSpace(u), strings.TrimSpace(u))
	}
	cil := "/usr/bin/" + jmeno
	box.Prikaz(`[ -f ` + cil + ` ] && [ ! -f ` + cil + `.pred-e2studio ] && cp -p ` + cil + ` ` + cil + `.pred-e2studio`)
	if err := zapis(cil + ".e2s-part"); err != nil {
		return "", errors.New("program nejde nahrát: " + err.Error())
	}
	o, err := box.Prikaz(`chmod 755 ` + cil + `.e2s-part && mv -f ` + cil + `.e2s-part ` + cil + ` && mkdir -p /etc/e2studio && { grep -vx '` + jmeno + `' ` + seznamNahranych + ` 2>/dev/null; echo '` + jmeno + `'; } > ` + seznamNahranych + `.n && mv -f ` + seznamNahranych + `.n ` + seznamNahranych + ` && echo OK`)
	if err != nil || !strings.Contains(o, "OK") {
		return "", errors.New("program nejde uložit: " + box.Zkrat(o))
	}
	v, _ := box.Prikaz(`timeout 5 ` + cil + ` -V 2>&1 | head -n 4`)
	zprava := "Nahráno do " + cil + " (" + arch + ")."
	if v = strings.TrimSpace(v); v != "" {
		zprava += " Program hlásí: " + strings.ReplaceAll(v, "\n", " · ")
	}
	return zprava + " Pokud ho používá aktivní softcam, restartuj softcam.", nil
}

// SmazNahrany smaže nahraný program; měl-li zálohu původního, vrátí ji.
func SmazNahrany(jmeno string) (string, error) {
	if !reJmeno.MatchString(jmeno) || strings.HasSuffix(jmeno, ".ipk") {
		return "", errors.New("neplatný název")
	}
	o, _ := box.Prikaz("grep -qx '" + jmeno + "' " + seznamNahranych + " 2>/dev/null && echo ANO")
	if !strings.Contains(o, "ANO") {
		return "", errors.New(jmeno + " nenahrál tento program, smaž ho přes odinstalaci balíku")
	}
	c := "/usr/bin/" + jmeno
	o, _ = box.Prikaz(`if [ -f ` + c + `.pred-e2studio ]; then mv -f ` + c + `.pred-e2studio ` + c + ` && echo VRACENO; else rm -f ` + c + ` && echo SMAZANO; fi
grep -vx '` + jmeno + `' ` + seznamNahranych + ` > ` + seznamNahranych + `.n; mv -f ` + seznamNahranych + `.n ` + seznamNahranych)
	switch {
	case strings.Contains(o, "VRACENO"):
		return "Nahraný " + jmeno + " je smazaný a původní verze vrácená. Restartuj softcam.", nil
	case strings.Contains(o, "SMAZANO"):
		return jmeno + " je smazaný.", nil
	}
	return "", errors.New("smazání se nepovedlo: " + box.Zkrat(o))
}

// ZAVISLOSTI_V1 (2. 12. 2026, zkouška obnovy ze zálohy openATV 7.5 v OpenViX 6.9: „nothing provides libcrypto3 >= 3.3.1“):
// balík z jiného image / starší verze chce knihovny, které tento image nemá → srozumitelná rada před výpisem opkg
var reNicNeposkytuje = regexp.MustCompile(`nothing provides (\S+(?: [<>=]+ \S+)?)|satisfy_dependencies_for: Cannot satisfy the following dependencies for \S+:\s*\*?\s*(\S+)`)

func chybaZavislosti(o string) string {
	m := reNicNeposkytuje.FindStringSubmatch(o)
	if m == nil {
		return ""
	}
	k := m[1]
	if k == "" {
		k = m[2]
	}
	return "balík je sestavený pro jiný image nebo jinou verzi (přijímač nemá knihovnu " + k + ", kterou balík potřebuje). Nainstaluj emulátor pro tento image (Emulátory → Softcamy) a ze zálohy obnov jen nastavení. Výpis opkg: "
}
