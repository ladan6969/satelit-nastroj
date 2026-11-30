package box

// PIN_V1 (29. 11. 2026, uživatel: „heslo do rodičovského zámku nebo zaheslovaný přístup do nastavení – resetovat“).
// openATV, OpenPLi i OpenViX mají stejné klíče v /etc/enigma2/settings (Components/ParentalControl.py):
//   config.ParentalControl.configured=True      zámek kanálů zapnutý (servicepinactive)
//   config.ParentalControl.setuppinactive=True  PIN při vstupu do nastavení / menu
//   config.ParentalControl.servicepin.0=1234    jediný PIN pro obojí (setuppin = servicepin[0]); uložený jako číslo
//   config.ParentalControl.retries.servicepin.* počet pokusů a čas zablokování po špatných pokusech
// Výchozí hodnoty Enigma do settings nepíše – smazaný řádek = výchozí (vypnuto, PIN 0). PIN 0 OpenPLi bere jako „žádný“.

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

type PinStav struct {
	Kanaly    bool   `json:"kanaly"`    // zámek kanálů zapnutý
	Nastaveni bool   `json:"nastaveni"` // PIN do nastavení zapnutý
	Pin       string `json:"pin"`       // současný PIN (4 číslice), "" = nenastavený
	Pokusy    string `json:"pokusy"`    // zbývající pokusy, když je Enigma po špatných pokusech uložila
}

// PinZjisti: stav rodičovského zámku a PINu nastavení z /etc/enigma2/settings
func PinZjisti() (PinStav, error) {
	o, err := Prikaz(`grep '^config\.ParentalControl\.' ` + Etc() + `/settings 2>/dev/null; echo E2S_OK`)
	if !strings.Contains(o, "E2S_OK") {
		if err == nil {
			err = errors.New(Zkrat(o))
		}
		return PinStav{}, err
	}
	var p PinStav
	for _, r := range strings.Split(o, "\n") {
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
		}
	}
	return p, nil
}

// pinPrikaz: proměnná kvůli testu (skript se v něm pouští místním sh)
var pinPrikaz = func(c, vstup string) string { o, _ := PrikazVstup(c, strings.NewReader(vstup)); return o }

var rePin = regexp.MustCompile(`^[0-9]{4}$`)

// PinZmen: co = "vypnout" (zámek kanálů i PIN nastavení vypnout, PIN smazat) nebo "novy" (nový PIN, zapnuté zámky
// zůstanou). Obojí zruší zablokování po špatných pokusech. Zapisuje se při zastaveném GUI (jinak by ho Enigma při
// vypnutí přepsala), GUI se pak znovu spustí.
func PinZmen(co, pin string) error {
	vzor := `^config\.ParentalControl\.(retries\.|servicepin\.0=`
	pridat := ""
	switch co {
	case "vypnout":
		vzor += `|configured=|setuppinactive=)`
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
