package picony

// Upozornění na nové picony (28. 11. 2026, uživatel: „jak máme zajištěné … pozdější nahrazení až vyjdou“ → „upozornit“).
// Po nahrání se do složky piconů zapíše, z jakého balíku a s jakými volbami program picony nahrál (.e2studio-picony).
// Po připojení program porovná balík s aktuální nabídkou: vyšel-li novější, ukáže upozornění s počtem kanálů, které mají
// zatím jen picon s názvem, a nabídne aktualizaci se stejnými volbami (balík pak picony s názvem přepíše skutečnými logy).

import (
	"encoding/json"
	"regexp"
	"strings"
	"time"

	"satelit-nastroj/box"
)

const stavPiconu = ".e2studio-picony"

type ulozeno struct {
	Balik     string `json:"balik"`
	Rozliseni string `json:"rozliseni"`
	Styl      string `json:"styl"`
	Rozsah    string `json:"rozsah"`
	Dir       string `json:"dir"`
	Kdy       int64  `json:"kdy"`
}

var reDatumBaliku = regexp.MustCompile(`_([0-9]{4}-[0-9]{2}-[0-9]{2})--`)

func datumBaliku(jm string) string {
	if m := reDatumBaliku.FindStringSubmatch(jm); m != nil {
		return m[1]
	}
	return ""
}

func zapisStav(v Volby, balik string) {
	b, _ := json.Marshal(ulozeno{Balik: balik, Rozliseni: v.Rozliseni, Styl: v.Styl, Rozsah: v.Rozsah, Dir: v.Dir, Kdy: time.Now().Unix()})
	box.ZapisSoubor(v.Dir+"/"+stavPiconu, string(b)+"\n")
}

// Stav: picony nahrané programem v přijímači a jestli mezitím vyšly novější
type Stav struct {
	Dir       string `json:"dir"`
	Rozliseni string `json:"rozliseni"`
	Styl      string `json:"styl"`
	Rozsah    string `json:"rozsah"`
	Puvodni   string `json:"puvodni"` // datum vydání v přijímači
	Nove      string `json:"nove"`    // datum novějšího vydání, "" = v přijímači je nejnovější
	Nazvy     int    `json:"nazvy"`   // kanály jen s piconem s názvem
}

const hledejStav = `for f in /usr/share/enigma2/picon /picon /data/picon /media/*/picon /media/*/enigma2/picon /media/*/*/picon; do
 [ -f "$f/` + stavPiconu + `" ] || continue; echo "@@ $f"; dd bs=2000 count=1 2>/dev/null < "$f/` + stavPiconu + `"; echo
 echo "N $(grep -c . "$f/` + seznamNazvu + `" 2>/dev/null)"
done; true`

// Kontrola projde složky piconů, které nahrál program, a porovná je s aktuálním vydáním.
func Kontrola() ([]Stav, error) {
	o, err := box.Prikaz(hledejStav)
	if err != nil && o == "" {
		return nil, err
	}
	out := []Stav{}
	if !strings.Contains(o, "@@ ") {
		return out, nil
	}
	_, as, err := vydani()
	if err != nil {
		return nil, err
	}
	for _, blok := range strings.Split(o, "@@ ")[1:] {
		r := strings.Split(blok, "\n")
		var u ulozeno
		if len(r) < 2 || json.Unmarshal([]byte(r[1]), &u) != nil || u.Dir != strings.TrimSpace(r[0]) || !box.PlatnaSlozka(u.Dir) {
			continue
		}
		s := Stav{Dir: u.Dir, Rozliseni: u.Rozliseni, Styl: u.Styl, Rozsah: u.Rozsah, Puvodni: datumBaliku(u.Balik)}
		for _, x := range r[2:] {
			if strings.HasPrefix(x, "N ") {
				s.Nazvy = atoi(strings.TrimSpace(x[2:]))
			}
		}
		for _, a := range as {
			if m := reAsset.FindStringSubmatch(a.Name); m != nil && m[1] == u.Rozliseni && m[2] == zdrojStylu(u.Styl) && a.Name != u.Balik {
				if d := datumBaliku(a.Name); d > s.Puvodni {
					s.Nove = d
				}
			}
		}
		out = append(out, s)
	}
	return out, nil
}

func atoi(s string) int {
	n := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			break
		}
		n = n*10 + int(c-'0')
	}
	return n
}
