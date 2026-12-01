package box

// Pomocník E2 Studia v přijímači (28. 11. 2026, uživatel: „ten nástroj by mohl urychlit vše z přijímače – vše by jelo
// přes něj“): malý plugin Enigmy (box/pomocnik/plugin.py) vyzvedává pokyny z /tmp/e2studio.cmd a odpovídá do
// /tmp/e2studio.out. Fast Scan rovnou (bez uspání, ~30 s), načtení přehledů, kontrola nahrávání, uspání/probuzení –
// bez OpenWebif. Když pomocník není, program jede jako dřív přes OpenWebif.

import (
	"embed"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
)

//go:embed pomocnik/plugin.py pomocnik/__init__.py
var pomocnikSoubory embed.FS

const PomocnikSlozka = "/usr/lib/enigma2/python/Plugins/Extensions/E2StudioPomocnik"
const PomocnikVerze = "7" // 5: příkaz ci (CI_V1); 6: autodiseqc (AUTODISEQC_V1); 7: scan (HLEDANI_V1)

var (
	pomMu    sync.Mutex
	pomStav  int // 0 nezjištěno, 1 běží, -1 není
	pomVerze string
	pomN     int
)

func pomReset() { pomMu.Lock(); pomStav, pomVerze = 0, ""; pomMu.Unlock() }

// PomocnikZnovu: zapomenout zjištěný stav pomocníka (po restartu GUI se zjistí znovu)
func PomocnikZnovu() { pomReset() }

// PomocnikPrikaz pošle pokyn pomocníkovi a počká na odpověď (max. čekání); ok=false = pomocník neodpověděl
func PomocnikPrikaz(prikaz string, cekej time.Duration) (string, bool) {
	pomMu.Lock()
	pomN++
	id := fmt.Sprintf("e2s%d%d", time.Now().Unix()%100000, pomN)
	pomMu.Unlock()
	kol := int(cekej / (200 * time.Millisecond))
	// prikaz v uvozovkách – víc slov (autodiseqc 1 2) by printf rozdělil na víc řádků
	o, _ := Prikaz(`printf '%s %s\n' ` + id + ` '` + strings.ReplaceAll(strings.ReplaceAll(prikaz, "\n", " "), "'", `'\''`) + `' > /tmp/e2studio.cmd.tmp && mv -f /tmp/e2studio.cmd.tmp /tmp/e2studio.cmd
i=0; while [ $i -lt ` + fmt.Sprint(kol) + ` ]; do
 if [ -f /tmp/e2studio.out ]; then read -r a b < /tmp/e2studio.out; [ "$a" = "` + id + `" ] && { rm -f /tmp/e2studio.out; echo "E2S_ODP $b"; exit 0; }; fi
 usleep 200000 2>/dev/null || sleep 1; i=$((i+1)); done
rm -f /tmp/e2studio.cmd; echo E2S_NIC`)
	if i := strings.Index(o, "E2S_ODP "); i >= 0 {
		return strings.TrimSpace(o[i+8:]), true
	}
	return "", false
}

// Pomocnik: běží pomocník v přijímači? (zjistí se jednou za připojení; verze pro případnou aktualizaci)
func Pomocnik() (bool, string) {
	pomMu.Lock()
	s, v := pomStav, pomVerze
	pomMu.Unlock()
	if s != 0 {
		return s == 1, v
	}
	stav := -1
	if o, _ := Prikaz(`[ -f ` + PomocnikSlozka + `/plugin.py ] && echo ANO`); strings.Contains(o, "ANO") {
		if odp, ok := PomocnikPrikaz("ping", 3*time.Second); ok && strings.HasPrefix(odp, "ok") {
			stav, v = 1, strings.TrimSpace(strings.TrimPrefix(odp, "ok"))
		}
	}
	pomMu.Lock()
	pomStav, pomVerze = stav, v
	pomMu.Unlock()
	return stav == 1, v
}

// PomocnikNainstalovany: soubory jsou v přijímači (i když ještě neběží – před restartem GUI)
func PomocnikNainstalovany() bool {
	o, _ := Prikaz(`[ -f ` + PomocnikSlozka + `/plugin.py ] && echo ANO`)
	return strings.Contains(o, "ANO")
}

// InstalujPomocnika nahraje plugin a restartuje GUI (Enigma pluginy načítá jen při startu).
func InstalujPomocnika() error {
	if err := NahrajPomocnika(); err != nil {
		return err
	}
	return RestartGUIaCekej()
}

// NahrajPomocnika: jen soubory pluginu (načte se při příštím startu GUI – např. spolu s instalací Fast Scanu)
func NahrajPomocnika() error {
	c, err := SFTP()
	if err != nil {
		return err
	}
	Prikaz("mkdir -p " + PomocnikSlozka)
	for _, jm := range []string{"plugin.py", "__init__.py"} {
		data, _ := pomocnikSoubory.ReadFile("pomocnik/" + jm)
		f, err := c.Create(PomocnikSlozka + "/" + jm)
		if err != nil {
			return errors.New("pomocníka nejde nahrát: " + err.Error())
		}
		f.Write(data)
		f.Close()
	}
	Prikaz("rm -f " + PomocnikSlozka + "/*.pyc " + PomocnikSlozka + "/__pycache__/* 2>/dev/null")
	return nil
}

// OdinstalujPomocnika smaže plugin (projeví se po restartu GUI; do té doby běží dál, ale program ho už nepoužije)
func OdinstalujPomocnika() error {
	if o, _ := Prikaz("rm -rf " + PomocnikSlozka + " && echo OK"); !strings.Contains(o, "OK") {
		return errors.New("pomocníka nejde odstranit")
	}
	pomMu.Lock()
	pomStav = -1
	pomMu.Unlock()
	return nil
}

// RestartGUIaCekej: restart Enigmy (s počkáním na uložení nastavení) a čekání, až zase běží
func RestartGUIaCekej() error {
	o, _ := Prikaz(ZastavGUI + `
init 3; echo E2S_OK`)
	if strings.Contains(o, "E2S_GUI_BEZI") {
		return errors.New("GUI přijímače se nezastavilo – restartuj ho ručně")
	}
	pomReset()
	for t := 0; t < 180; t += 3 {
		time.Sleep(3 * time.Second)
		if t < 9 {
			continue
		}
		if ok, _ := Pomocnik(); ok {
			return nil
		}
		pomReset()
		if MaWebif() {
			return nil
		}
	}
	return errors.New("GUI se do 3 minut nespustilo – zkontroluj přijímač")
}

// CekejNaOpkg: část skriptu – počkat, až doběhne jiný opkg v přijímači (max. 5 min). Archiv CZSK po instalaci sám na
// pozadí doinstalovává závislosti a drží zámek (uživatel 28. 11.: „opkg_lock: Could not lock /run/opkg.lock“).
const CekejNaOpkg = `i=0; while pidof opkg >/dev/null 2>&1 && [ $i -lt 300 ]; do sleep 2; i=$((i+2)); done; `

// Nahrava: přijímač právě nahrává? (pomocník, jinak OpenWebif)
func Nahrava() bool {
	if ok, _ := Pomocnik(); ok {
		if o, ok := PomocnikPrikaz("nahrava", 3*time.Second); ok {
			return strings.HasPrefix(o, "ok 1")
		}
	}
	return strings.Contains(API("/web/timerlist"), "<e2state>2")
}

// NactiSeznam: přijímač znovu načte lamedb a přehledy (pomocník, jinak OpenWebif servicelistreload)
func NactiSeznam(mode string) bool {
	if ok, _ := Pomocnik(); ok {
		if o, ok := PomocnikPrikaz("reload", 10*time.Second); ok && strings.HasPrefix(o, "ok") {
			return true
		}
	}
	return strings.Contains(API("/web/servicelistreload?mode="+mode), "True")
}
