package box

// PIN_V1 (29. 11. 2026, uživatel: „heslo do rodičovského zámku nebo zaheslovaný přístup do nastavení – resetovat“).
// openATV, OpenPLi i OpenViX mají stejné klíče v /etc/enigma2/settings (Components/ParentalControl.py):
//   config.ParentalControl.configured=True      zámek kanálů zapnutý (servicepinactive)
//   config.ParentalControl.setuppinactive=True  PIN při vstupu do nastavení / menu
//   config.ParentalControl.servicepin.0=1234    jediný PIN pro obojí (setuppin = servicepin[0]); uložený jako číslo
//   config.ParentalControl.retries.servicepin.* počet pokusů a čas zablokování po špatných pokusech
// Výchozí hodnoty Enigma do settings nepíše – smazaný řádek = výchozí (vypnuto, PIN 0). PIN 0 OpenPLi bere jako „žádný“.
// PIN_SEKCE_V1 (2. 12. 2026, uživatel: „kde rozdělím pro co je PIN, co když chci jen zamezit vstup do nastavení“):
//   setuppinactive zamyká jen části menu vybrané v config.ParentalControl.config_sections.<část> (výchozí všechny False –
//   samotné setuppinactive=True tedy nezamkne nic); configured = zámek kanálů (servicepinactive je jen jiné jméno).
//   openATV 7.5 ukládá i config.ParentalControl.setuppin=<PIN> (jiné jméno servicepin[0]) – při změně PINu ho mazat,
//   jinak by při startu Enigmy přepsal nový PIN starým.

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

type PinStav struct {
	Kanaly    bool            `json:"kanaly"`    // zámek kanálů zapnutý
	Nastaveni bool            `json:"nastaveni"` // PIN do nastavení zapnutý
	Pin       string          `json:"pin"`       // současný PIN (4 číslice), "" = nenastavený
	Pokusy    string          `json:"pokusy"`    // zbývající pokusy, když je Enigma po špatných pokusech uložila
	Sekce     map[string]bool `json:"sekce"`     // části menu, které image umí zamknout → zamčená?
}

// části menu, které Enigma umí zamknout (různé image mají různou podmnožinu – zjišťuje se z Components/ParentalControl)
var PinSekce = []string{"main_menu", "configuration", "timer_menu", "plugin_browser", "standby_menu", "software_update", "manufacturer_reset", "movie_list", "context_menus", "quickmenu", "infopanel", "vixmenu", "menu_sort", "multiboot", "flash_restore", "storage", "packages", "scripts", "extensions_menu"}

// PIN_VYCHOZI_V1 (2. 12. 2026, uživatel: „a stejný pin je i pli a vix nebo je to tam jinak“): OpenPLi i OpenViX mají
// config_sections.manufacturer_reset s výchozím True (Tovární nastavení je zamčené, i když v settings nic není),
// openATV False. Výchozí hodnota se do settings nepíše → bez ní by okno ukázalo „odemčeno“ a uložení by zámek zrušilo.
// Ze zdrojáku (.py) se výchozí čte přímo (komentáře se nepočítají – openATV má zakomentované infopanel), z .pyc podle image.

// PinZjisti: stav rodičovského zámku a PINu nastavení z /etc/enigma2/settings
func PinZjisti() (PinStav, error) {
	o, err := Prikaz(`grep '^config\.ParentalControl\.' ` + Etc() + `/settings 2>/dev/null; echo E2S_OK; grep -qi openatv /etc/issue 2>/dev/null && echo E2S_ATV; d=/usr/lib/enigma2/python/Components/ParentalControl; ` +
		`if [ -f $d.py ]; then sed -n 's/^[[:space:]]*config\.ParentalControl\.config_sections\.\([a-z_]*\)[[:space:]]*=.*default[[:space:]]*=[[:space:]]*\(True\|False\).*/SEKCE \1 \2/p' $d.py; ` +
		`else for f in $d.pyc $d.pyo; do [ -f $f ] && { grep -aoE '` + strings.Join(PinSekce, "|") + `' $f | sort -u | sed 's/^/SEKCE /'; break; }; done; fi`)
	if !strings.Contains(o, "E2S_OK") {
		if err == nil {
			err = errors.New(Zkrat(o))
		}
		return PinStav{}, err
	}
	p := PinStav{Sekce: map[string]bool{}}
	ulozene := map[string]bool{} // části uložené v settings (řádky settings jdou ve výpisu před SEKCE)
	for _, r := range strings.Split(o, "\n") {
		if x, ok := strings.CutPrefix(strings.TrimSpace(r), "SEKCE "); ok {
			jm, vych, ze := strings.Cut(x, " ")
			if !ze { // z .pyc: výchozí podle image (Tovární nastavení zamčené všude kromě openATV)
				vych = pyBool(jm == "manufacturer_reset" && !strings.Contains(o, "E2S_ATV"))
			}
			if _, je := ulozene[jm]; !je {
				p.Sekce[jm] = vych == "True"
			}
			continue
		}
		k, v, ok := strings.Cut(strings.TrimSpace(r), "=")
		if !ok {
			continue
		}
		switch k {
		case "config.ParentalControl.configured":
			p.Kanaly = v == "True"
		case "config.ParentalControl.setuppinactive":
			p.Nastaveni = v == "True"
		case "config.ParentalControl.servicepin.0":
			if n, err := strconv.Atoi(v); err == nil && n > 0 {
				p.Pin = fmt.Sprintf("%04d", n)
			}
		case "config.ParentalControl.retries.servicepin.tries":
			p.Pokusy = v
		default:
			if x, ok := strings.CutPrefix(k, "config.ParentalControl.config_sections."); ok {
				p.Sekce[x] = v == "True"
				ulozene[x] = true
			}
		}
	}
	return p, nil
}

var reSekce = regexp.MustCompile(`^[a-z_]{1,30}$`)

// PinNastav: zámek kanálů a zámek vybraných částí menu zvlášť; pin = nový PIN ("" = ponechat současný)
func PinNastav(kanaly, nastaveni bool, sekce map[string]bool, pin string) error {
	if pin != "" && (!rePin.MatchString(pin) || pin == "0000") {
		return errors.New("PIN musí mít 4 číslice a nesmí být 0000")
	}
	nic := true
	for x, z := range sekce {
		if !reSekce.MatchString(x) {
			return errors.New("neznámá část menu")
		}
		if z {
			nic = false
		}
	}
	if nastaveni && nic && len(sekce) > 0 { // image bez výběru částí (starší) zamyká celé menu
		return errors.New("vyber, které části menu se mají zamknout (bez toho zámek menu nic nezamkne)")
	}
	if (kanaly || nastaveni) && pin == "" {
		if p, err := PinZjisti(); err != nil || p.Pin == "" {
			return errors.New("zadej PIN – zatím žádný není nastavený")
		}
	}
	radky := fmt.Sprintf("config.ParentalControl.configured=%s\nconfig.ParentalControl.setuppinactive=%s\n", pyBool(kanaly), pyBool(nastaveni))
	vzor := `^config\.ParentalControl\.(configured=|setuppinactive=|servicepinactive=|config_sections\.`
	jm := make([]string, 0, len(sekce))
	for x := range sekce {
		jm = append(jm, x)
	}
	sort.Strings(jm)
	for _, x := range jm {
		radky += "config.ParentalControl.config_sections." + x + "=" + pyBool(sekce[x]) + "\n"
	}
	if pin != "" {
		n, _ := strconv.Atoi(pin)
		vzor += `|retries\.|servicepin\.0=|setuppin=`
		radky += "config.ParentalControl.servicepin.0=" + strconv.Itoa(n) + "\n"
	}
	return zapisPin(vzor+`)`, radky)
}

func pyBool(b bool) string {
	if b {
		return "True"
	}
	return "False"
}

// pinPrikaz: proměnná kvůli testu (skript se v něm pouští místním sh)
var pinPrikaz = func(c, vstup string) string { o, _ := PrikazVstup(c, strings.NewReader(vstup)); return o }

var rePin = regexp.MustCompile(`^[0-9]{4}$`)

// PinZmen: co = "vypnout" (zámek kanálů i PIN nastavení vypnout, PIN smazat) nebo "novy" (nový PIN, zapnuté zámky
// zůstanou). Obojí zruší zablokování po špatných pokusech. Zapisuje se při zastaveném GUI (jinak by ho Enigma při
// vypnutí přepsala), GUI se pak znovu spustí.
func PinZmen(co, pin string) error {
	vzor := `^config\.ParentalControl\.(retries\.|servicepin\.0=|setuppin=`
	pridat := ""
	switch co {
	case "vypnout":
		vzor += `|configured=|setuppinactive=|servicepinactive=)`
	case "novy":
		if !rePin.MatchString(pin) || pin == "0000" {
			return errors.New("PIN musí mít 4 číslice a nesmí být 0000")
		}
		n, _ := strconv.Atoi(pin)
		vzor += `)`
		pridat = "config.ParentalControl.servicepin.0=" + strconv.Itoa(n) + "\n"
	default:
		return errors.New("neznámá akce")
	}
	return zapisPin(vzor, pridat)
}

// zapisPin: řádky settings odpovídající vzoru pryč, nové přidat – při zastaveném GUI (jinak by ho Enigma při vypnutí přepsala)
func zapisPin(vzor, pridat string) error {
	S := Etc() + "/settings"
	o := pinPrikaz(`S=`+S+`; cat > /tmp/e2s-pin-radky
[ -f $S ] || { echo E2S_BEZ; exit 0; }
`+ZastavGUI+`
grep -vE '`+vzor+`' $S > $S.e2s; cat /tmp/e2s-pin-radky >> $S.e2s && mv -f $S.e2s $S && sync && echo E2S_OK; rm -f /tmp/e2s-pin-radky
init 3`, pridat)
	switch {
	case strings.Contains(o, "E2S_BEZ"):
		return errors.New("přijímač nemá soubor nastavení " + S)
	case strings.Contains(o, "E2S_GUI_BEZI"):
		return errors.New("GUI přijímače se nezastavilo, nastavení jsem neměnil – zkus to znovu")
	case !strings.Contains(o, "E2S_OK"):
		Prikaz("init 3")
		return errors.New("nastavení se nepodařilo zapsat: " + Zkrat(o))
	}
	return nil
}
