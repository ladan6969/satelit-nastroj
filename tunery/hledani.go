package tunery

// HLEDANI_V1 (30. 11. 2026, uživatel: „možnosti proladění tuneru – všech – i dvbs – jako v přijímači“; „položku ladění
// … pod editor kanálů“): Automatické hledání z menu přijímače (Nastavení → Hledání kanálů → Automatické hledání) –
// tunery a sítě nabízí přijímač sám (družice z nastavení DVB-S, oblast DVB-T, poskytovatel DVB-C). Spouští pomocník
// E2 Studia (verze 7+), program jen ukazuje průběh.

import (
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"satelit-nastroj/box"
)

type HlPolozka struct {
	Slot int    `json:"slot"`
	Sit   string `json:"sit"`   // klíč sítě u pomocníka (u družic repr n-tice)
	Nazev string `json:"nazev"` // čitelný název (družice / oblast / poskytovatel)
	Typ   string `json:"typ"`
}

type HlInfo struct {
	Polozky []HlPolozka `json:"polozky"`
	Smazat  string      `json:"smazat"`
	Sitove  bool        `json:"sitove"`
}

type HlStav struct {
	Stav     string `json:"stav"` // "" | bezi | hotovo
	Nalezeno int    `json:"nalezeno"`
	Pct      int    `json:"pct"`
	Text     string `json:"text"`
	Chyba    string `json:"chyba"`
}

func pomocnik7() error {
	bezi, v := box.Pomocnik()
	if vn, _ := strconv.Atoi(v); !bezi || vn < 7 {
		return errors.New("hledání kanálů spouští v přijímači Pomocník E2 Studia – nainstaluj nebo aktualizuj ho v sekci Přijímač → Pomocník E2 Studia")
	}
	return nil
}

func odpovedJSON(prikaz string, cekej time.Duration, v any) error {
	odp, ok := box.PomocnikPrikaz(prikaz, cekej)
	if !ok {
		return errors.New("pomocník v přijímači neodpověděl")
	}
	if !strings.HasPrefix(odp, "ok") {
		return errors.New(strings.TrimSpace(strings.TrimPrefix(odp, "chyba")))
	}
	if v == nil {
		return nil
	}
	return json.Unmarshal([]byte(strings.TrimSpace(strings.TrimPrefix(odp, "ok"))), v)
}

// HledaniInfo: co přijímač nabízí k hledání (tunery a sítě) a výchozí volby
func HledaniInfo() (*HlInfo, error) {
	if err := pomocnik7(); err != nil {
		return nil, err
	}
	var i HlInfo
	if err := odpovedJSON("scaninfo", 8*time.Second, &i); err != nil {
		return nil, errors.New("nabídku hledání nejde zjistit: " + err.Error())
	}
	return &i, nil
}

// HledaniSpust spustí hledání (vrací hned; průběh HledaniStav)
func HledaniSpust(polozky []HlPolozka, smazat string, sitove bool) error {
	if err := pomocnik7(); err != nil {
		return err
	}
	if smazat != "no" && smazat != "yes" && smazat != "yes_hold_feeds" {
		return errors.New("neplatná volba mazání")
	}
	if len(polozky) == 0 {
		return errors.New("vyber, co hledat")
	}
	if box.Nahrava() {
		return errors.New("přijímač právě nahrává – hledej až po skončení nahrávání")
	}
	box.Prikaz(`D=/etc/enigma2; Z=$D/.zaloha-pred-hledanim.tar.gz; cd $D && tar czf $Z.novy lamedb lamedb5 bouquets.* userbouquet.* 2>/dev/null; mv -f $Z.novy $Z`)
	p := [][2]any{}
	for _, x := range polozky {
		p = append(p, [2]any{x.Slot, x.Sit})
	}
	b, _ := json.Marshal(map[string]any{"polozky": p, "smazat": smazat, "sitove": sitove})
	if err := odpovedJSON("scan "+string(b), 8*time.Second, nil); err != nil {
		return errors.New("hledání nejde spustit: " + err.Error())
	}
	return nil
}

func HledaniStav() (*HlStav, error) {
	var s HlStav
	if err := odpovedJSON("scanstav", 5*time.Second, &s); err != nil {
		return nil, err
	}
	return &s, nil
}
