// Package fastscan: Fast Scan v přijímači – volby jako v menu přijímače, instalace pluginu, spuštění skenu přes pohotovost
// a oprava názvů přehledů Skylink → CANAL+ (Skript + cron).
package fastscan

import (
	"errors"
	"fmt"
	"regexp"
	"satelit-nastroj/box"
	"satelit-nastroj/kanaly"
	"satelit-nastroj/prubeh"
	"strconv"
	"strings"
	"time"
)

// Skript: oprava názvů po každém Fast Scanu (spouští cron každých 5 minut)
const Skript = "/usr/script/canalplus-nazvy.sh"

// ── přejmenování ─────────────────────────────────────────────────────────
var reNazev = regexp.MustCompile(`^[\p{L}\p{N} +._-]{1,40}$`)

func skriptNazvy(cz, sk string) string {
	return `#!/bin/sh
# Po každém Fast Scanu vrátí přehledům názvy CANAL+ (spouští cron). Odebrání: program Canal+ a picony, Vrátit zpět.
E=` + box.Etc() + `
Z=0
n() {
  f="$E/$1"; [ -f "$f" ] || return 0
  case "$1" in *.radio) B="$E/bouquets.radio" ;; *) B="$E/bouquets.tv" ;; esac
  if ! head -n1 "$f" | grep -q "^#NAME $2\$"; then sed -i "1s|^#NAME .*|#NAME $2|" "$f"; Z=1; fi
  if [ -f "$B" ] && grep -q "$1" "$B" && ! grep "$1" "$B" | grep -q "ORDER BY bouquet:$2\$"; then
    sed -i "/$1/s|ORDER BY bouquet.*|ORDER BY bouquet:$2|" "$B"; Z=1
  fi
}
# RADIO_NAZVY_V1 (4. 12. 2026, uživatel: „ano rozšířit“): i rádiové přehledy Fast Scanu
for x in tv radio; do
n userbouquet.SkylinkCzechRepublic.$x "` + cz + `"
n userbouquet.SkylinkSlovakRepublic.$x "` + sk + `"
n userbouquet.SkylinkCZ.$x "` + cz + `"
n userbouquet.SkylinkSK.$x "` + sk + `"
done
` + UklidDuplicit + `
[ $Z = 1 ] && wget -q -O /dev/null "http://127.0.0.1/web/servicelistreload?mode=2"
exit 0
`
}

// UklidDuplicit: DUPLICITY_PREHLEDU_V1 (30. 11. 2026, vzdálený viper4k s image z 2019): starý plugin Fast Scan hledá svůj
// přehled v bouquets.tv podle přesného řádku „… ORDER BY bouquet“ – po přejmenování (… ORDER BY bouquet:CANAL+ Česko) ho
// nenašel a přidal DRUHÝ odkaz na stejný soubor → v seznamu dva stejné přehledy. Druhý a další odkaz na stejný soubor
// (i s jeho #DESCRIPTION) se odstraní; nastavuje Z=1 (obnovit seznam), když se něco změnilo.
const UklidDuplicit = `for B in "$E/bouquets.tv" "$E/bouquets.radio"; do [ -f "$B" ] || continue
  awk '{ if (index($0, "FROM BOUQUET \"")) { k = $0; sub(/.*FROM BOUQUET "/, "", k); sub(/".*/, "", k); if (vid[k]++) { pryc = 1; next } pryc = 0 }
    else if ($0 ~ /^#DESCRIPTION/ && pryc) { pryc = 0; next } else pryc = 0; print }' "$B" > "$B.e2s" &&
  if cmp -s "$B" "$B.e2s"; then rm -f "$B.e2s"; else mv -f "$B.e2s" "$B"; Z=1; fi
done`

const cronHledej = `C=; for d in /etc/cron/crontabs /var/spool/cron/crontabs; do [ -d "$d" ] && C="$d/root" && break; done`

func Prejmenuj(cz, sk string, p *prubeh.Prubeh) error {
	p.Krok("Přejmenovávám přehledy…", 5)
	if !reNazev.MatchString(cz) || !reNazev.MatchString(sk) {
		return errors.New("název přehledu může obsahovat jen písmena, číslice, mezery a znaky + . _ -")
	}
	if err := box.ZapisSoubor(Skript, skriptNazvy(cz, sk)); err != nil {
		return fmt.Errorf("Skript se nepodařilo nahrát: %v", err)
	}
	if o, err := box.Prikaz(Skript); err != nil {
		return fmt.Errorf("přejmenování selhalo: %s", strings.TrimSpace(o))
	}
	p.Zapis("Přehledy jsou přejmenované na " + cz + " a " + sk + ".")
	if box.Zkouska() {
		return nil
	}
	o, _ := box.Prikaz(cronHledej + `
[ -n "$C" ] && pidof crond >/dev/null || { echo BEZCRON; exit 0; }
touch "$C"; grep -v canalplus-nazvy "$C" > "$C.new"; echo '*/5 * * * * /bin/sh ` + Skript + `' >> "$C.new"; chmod 600 "$C.new"; mv "$C.new" "$C"; echo OK`)
	if strings.Contains(o, "BEZCRON") {
		p.Zapis("Pozor: přijímač nemá spuštěný cron, po příštím Fast Scanu se názvy vrátí na Skylink. Program pak spusť znovu.")
	} else {
		p.Zapis("Po každém Fast Scanu přijímač názvy do 5 minut opraví sám.")
	}
	return nil
}

func VratNazvy() (string, error) {
	e := box.Etc()
	vrat := func(soubor, nazev string) string {
		v := ""
		for _, x := range []string{"tv", "radio"} { // RADIO_NAZVY_V1
			v += `f="` + e + `/` + soubor + `.` + x + `"; if [ -f "$f" ]; then sed -i "1s|^#NAME .*|#NAME ` + nazev + `|" "$f"; sed -i "/` + soubor + `\\.` + x + `/s|ORDER BY bouquet.*|ORDER BY bouquet:` + nazev + `|" "` + e + `/bouquets.` + x + `"; fi
`
		}
		return v
	}
	o, err := box.Prikaz(cronHledej + `
if [ -n "$C" ] && [ -f "$C" ]; then grep -v canalplus-nazvy "$C" > "$C.new"; chmod 600 "$C.new"; mv "$C.new" "$C"; fi
rm -f ` + Skript + "\n" + vrat("userbouquet.SkylinkCzechRepublic", "Skylink Czech Republic") + vrat("userbouquet.SkylinkSlovakRepublic", "Skylink Slovak Republic") +
		vrat("userbouquet.SkylinkCZ", "Skylink CZ") + vrat("userbouquet.SkylinkSK", "Skylink SK") + `wget -q -O /dev/null "http://127.0.0.1/web/servicelistreload?mode=2"; echo HOTOVO`)
	if err != nil || !strings.Contains(o, "HOTOVO") {
		return "", errors.New("vrácení se nepovedlo: " + strings.TrimSpace(o))
	}
	return "Názvy jsou zpět na Skylink a automatická oprava je vypnutá.", nil
}

// ── Fast Scan ────────────────────────────────────────────────────────────
var Spani = time.Sleep

// OBRAZY_V1: openATV userbouquet.SkylinkCzechRepublic.tv, OpenPLi userbouquet.SkylinkCZ.tv
const fsCas = `stat -c %Y /etc/enigma2/userbouquet.SkylinkCzechRepublic.tv /etc/enigma2/userbouquet.SkylinkSlovakRepublic.tv /etc/enigma2/userbouquet.SkylinkCZ.tv /etc/enigma2/userbouquet.SkylinkSK.tv 2>/dev/null; true`

func casPrehledu() int64 {
	c := fsCas
	if fsSoubor != "" && kanaly.ReSoubor.MatchString(fsSoubor) {
		c = "stat -c %Y '/etc/enigma2/" + fsSoubor + "' 2>/dev/null; true"
	}
	o, _ := box.Prikaz(c)
	var m int64
	for _, x := range strings.Fields(o) {
		if n, e := strconv.ParseInt(x, 10, 64); e == nil && n > m {
			m = n
		}
	}
	return m
}

// Spust: openATV spouští Fast Scan sám 90 s po přechodu do pohotovosti. Přijímač se uspí, počká se na nový přehled a probudí se, pokud byl zapnutý.
func Spust(p *prubeh.Prubeh) {
	if box.Nahrava() {
		p.Zapis("Přijímač právě nahrává, Fast Scan jsem přeskočil.")
		return
	}
	// s pomocníkem E2 Studia: sken rovnou v Enigmě, bez uspání (jako z dálkového ovladače, ~30 s)
	if ok, _ := box.Pomocnik(); ok {
		pred := casPrehledu()
		p.Krok("Spouštím Fast Scan přes pomocníka E2 Studia…", 2)
		if o, ok := box.PomocnikPrikaz("fastscan", 5*time.Second); ok && strings.HasPrefix(o, "ok") {
			for t := 0; t < 300; t += 5 {
				Spani(5 * time.Second)
				p.Krok(fmt.Sprintf("Probíhá Fast Scan… %d s", t+5), 2+t/10)
				if casPrehledu() > pred {
					Spani(5 * time.Second) // dopsání seznamu kanálů
					p.Zapis(fmt.Sprintf("Fast Scan proběhl (přes pomocníka, %d s), seznam kanálů je čerstvý.", t+10))
					return
				}
			}
			p.Zapis("Pozor: Fast Scan přes pomocníka do 5 minut nezměnil seznam kanálů – zkus ho spustit v přijímači.")
			return
		} else if ok {
			p.Zapis("Pomocník E2 Studia Fast Scan nespustil (" + o + "), zkouším to přes uspání přijímače.")
		}
	}
	p.Krok("Spouštím Fast Scan, přijímač se na pár minut uspí…", 2)
	if !box.MaWebif() { // uspání a sledování skenu jde jen přes OpenWebif
		p.Zapis("Fast Scan jsem nespustil: webové rozhraní OpenWebif neodpovídá (chybí, nebo je vypnuté). Nainstaluj ho v sekci Pluginy (enigma2-plugin-extensions-openwebif), nebo spusť Fast Scan v přijímači – volby jsou nastavené.")
		return
	}
	zapnuty := !regexp.MustCompile(`"instandby":\s*true`).MatchString(box.API("/api/powerstate"))
	pred := casPrehledu()
	if !zapnuty {
		box.API("/api/powerstate?newstate=4")
		Spani(15 * time.Second)
	}
	box.API("/api/powerstate?newstate=5")
	hotovo, probuzen := false, false
	reSpi := regexp.MustCompile(`"instandby":\s*true`)
	for t := 0; t < 600; t += 15 {
		Spani(15 * time.Second)
		// FS_PROBUZENI_V1: plugin sken spouští 90 s po usnutí a probuzením ho zruší – pak nemá smysl čekat
		if casPrehledu() <= pred && !reSpi.MatchString(box.API("/api/powerstate")) {
			probuzen = true
			break
		}
		p.Krok(fmt.Sprintf("Probíhá Fast Scan… %d s (obvykle 2 až 4 minuty)", t+15), 2+t/100)
		if casPrehledu() > pred {
			hotovo = true
			break
		}
	}
	if hotovo {
		Spani(20 * time.Second) // dopsání seznamu kanálů
		p.Zapis("Fast Scan proběhl, seznam kanálů je čerstvý.")
	} else if probuzen {
		p.Zapis("Pozor: přijímač se během čekání na Fast Scan probudil (dálkový ovladač nebo časovač), sken se nespustil. Pokračuji se současným seznamem kanálů.")
		return
	} else {
		p.Zapis("Pozor: Fast Scan do 10 minut neproběhl, pokračuji se současným seznamem kanálů.")
	}
	if zapnuty {
		box.API("/api/powerstate?newstate=4")
	}
}

// Instaluj doinstaluje plugin a nastaví poskytovatele a tuner s 23,5°E. Nastavení se zapisuje při zastaveném GUI, jinak by ho Enigma2 při ukončení přepsala.
// Starší openATV čte last_configuration, novější config.plugins.FastScan.*; zapisuje se obojí.
// RADIO_ZVLAST_V1 (4. 12. 2026, uživatel: „proč mám v tv kanálech přehled radia“): rádia do vlastního přehledu .radio –
// s False je plugin přidá na konec TV přehledu (GigaBlue: 83 rádií v CANAL+ Česko).
func Instaluj(provider string, p *prubeh.Prubeh) error {
	cislo, jmeno := "30", "Skylink Czech Republic"
	if provider == "sk" {
		cislo, jmeno = "31", "Skylink Slovak Republic"
	}
	if box.Nahrava() {
		return errors.New("přijímač právě nahrává, Fast Scan doinstaluj až po skončení nahrávání")
	}
	o, _ := box.Prikaz(`grep -E '^config\.Nims\.[0-9]+\..*(=235$|\.235\.)' /etc/enigma2/settings | head -n 1 | cut -d. -f3`)
	tuner := strings.TrimSpace(o)
	if !regexp.MustCompile(`^[0-9]+$`).MatchString(tuner) {
		return errors.New("v přijímači není nastavená družice 23,5°E, Fast Scan pro CANAL+ by nefungoval")
	}
	p.Krok("Instaluji Fast Scan…", 1)
	o, _ = box.Prikaz(box.CekejNaOpkg + "opkg update >/dev/null 2>&1; opkg install enigma2-plugin-systemplugins-fastscan 2>&1; opkg list-installed | grep -ci fastscan")
	if !strings.HasSuffix(strings.TrimSpace(o), "1") {
		return errors.New("Fast Scan se nepodařilo nainstalovat: " + box.Zkrat(o))
	}
	p.Zapis("Fast Scan je nainstalovaný.")
	// OBRAZY_V1: OpenPLi zná poskytovatele pod krátkými jmény
	o, _ = box.Prikaz(`f=$(ls /usr/lib/enigma2/python/Plugins/SystemPlugins/FastScan/plugin.py* 2>/dev/null | head -n 1); [ -n "$f" ] && ! grep -aq "Skylink Czech Republic" "$f" && grep -aq "Skylink CZ" "$f" && echo kratke; true`)
	fsKratke = strings.Contains(o, "kratke")
	jmeno = JmenoProPlugin(jmeno)
	// stejným restartem GUI se načte i pomocník E2 Studia (Fast Scan pak běží ~30 s bez uspání)
	if err := box.NahrajPomocnika(); err == nil {
		p.Zapis("Spolu s ním se nahrál pomocník E2 Studia (rychlý Fast Scan bez uspání).")
	}
	p.Krok("Restartuji GUI přijímače…", 2)
	box.Prikaz(box.ZastavGUI + `
S=/etc/enigma2/settings
sed -i '/^config.misc.fastscan.last_configuration=/d;/^config.plugins.FastScan.createRadioBouquet=/d;/^config.plugins.FastScan.provider=/d;/^config.plugins.FastScan.tuner=/d' $S
echo "config.misc.fastscan.last_configuration=('` + tuner + `', '` + jmeno + `', True, True, False, True)" >> $S
echo "config.plugins.FastScan.createRadioBouquet=True" >> $S
echo "config.plugins.FastScan.provider=` + cislo + `" >> $S
echo "config.plugins.FastScan.tuner=` + tuner + `" >> $S
init 3`)
	for t := 0; t < 240; t += 10 {
		Spani(10 * time.Second)
		if strings.Contains(box.API("/web/about"), "e2about") {
			Spani(15 * time.Second)
			box.PomocnikZnovu() // po restartu GUI už může běžet nově nahraný pomocník
			p.Zapis(fmt.Sprintf("Fast Scan je nastavený na %s, tuner %s.", jmeno, tuner))
			return nil
		}
	}
	return errors.New("GUI přijímače po restartu nenaběhlo do 4 minut, zkontroluj přijímač")
}

var reNazvySkriptu = regexp.MustCompile(`(?m)^n userbouquet\.Skylink(CzechRepublic|SlovakRepublic)\.(?:tv|\$x) "([^"]*)"`)

// UklidPoSkenu: po Fast Scanu z E2 Studia hned odstranit zdvojené odkazy na přehledy (DUPLICITY_PREHLEDU_V1); starší
// skript přejmenování v přijímači (bez úklidu) přepsat novým se stejnými názvy, ať úklid dělá i cron
func UklidPoSkenu(p *prubeh.Prubeh) {
	if o, _ := box.Prikaz("cat " + Skript + " 2>/dev/null"); strings.Contains(o, "n userbouquet.SkylinkCzechRepublic.tv") && (!strings.Contains(o, "FROM BOUQUET") || !strings.Contains(o, "RADIO_NAZVY_V1")) {
		cz, sk := "", ""
		for _, m := range reNazvySkriptu.FindAllStringSubmatch(o, -1) {
			if m[1] == "CzechRepublic" {
				cz = m[2]
			} else {
				sk = m[2]
			}
		}
		if reNazev.MatchString(cz) && reNazev.MatchString(sk) {
			box.ZapisSoubor(Skript, skriptNazvy(cz, sk))
		}
	}
	o, _ := box.Prikaz("E=" + box.Etc() + "; Z=0\n" + UklidDuplicit + "\n[ $Z = 1 ] && { wget -q -O /dev/null 'http://127.0.0.1/web/servicelistreload?mode=2'; echo E2S_UKLIZENO; }; true")
	if strings.Contains(o, "E2S_UKLIZENO") {
		p.Zapis("Fast Scan přidal do seznamu přehledů druhý odkaz na stejný přehled – zdvojený odkaz jsem odstranil.")
	}
}
