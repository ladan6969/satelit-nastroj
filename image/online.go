package image

// Image z internetu (28. 11. 2026, uživatel: „po kliknutí na slot mít možnost nahrát img jako je to v přijímači pod
// software – online; pokud není místo, upozornit na vložení flashky“). Stejné zdroje jako Flash Manager v openATV:
// https://images.mynonpublic.com/openatv/json/<model> a seznam dalších distribucí z
// https://raw.githubusercontent.com/OpenATV/FlashImage/gh-pages/<model>.json ([[název, url json]…]).
// JSON: {"verze": {"soubor.zip": {"link", "name", "size", "date"}}}. Stahuje počítač, do přijímače jde jen kernel+rootfs.

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"satelit-nastroj/box"
	"satelit-nastroj/prubeh"
)

var (
	OpenATVJSON   = "https://images.mynonpublic.com/openatv/json/"
	FlashImageURL = "https://raw.githubusercontent.com/OpenATV/FlashImage/gh-pages/"
)

var reModel = regexp.MustCompile(`^[a-z0-9_+-]{2,40}$`)

type Distribuce struct {
	Nazev string `json:"nazev"`
	URL   string `json:"-"`
}

type OnlineSoubor struct {
	Nazev string `json:"nazev"`
	Odkaz string `json:"odkaz"`
	Vel   int64  `json:"vel"`
	Datum int64  `json:"datum"`
}

type OnlineVerze struct {
	Verze   string         `json:"verze"`
	Soubory []OnlineSoubor `json:"soubory"`
}

var (
	onMu       sync.Mutex
	distribuce = map[string]string{}       // název → URL json (pro aktuální model)
	povolene   = map[string]OnlineSoubor{} // odkazy, které okno smí poslat ke stažení
)

func stahniJSON(u string, v any) error {
	q, _ := http.NewRequest("GET", u, nil)
	q.Header.Set("User-Agent", box.UA)
	r, err := (&http.Client{Timeout: 25 * time.Second}).Do(q)
	if err != nil {
		return errors.New("seznam image nejde stáhnout, zkontroluj internet v počítači")
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return fmt.Errorf("server se seznamem image odpověděl chybou %d", r.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(r.Body, 8<<20)).Decode(v)
}

// SeznamDistribuci: openATV + distribuce z FlashImage pro model přijímače
func SeznamDistribuci(model string) ([]string, error) {
	if !reModel.MatchString(model) {
		return nil, errors.New("model přijímače se nepodařilo zjistit")
	}
	d := map[string]string{"openATV": OpenATVJSON + model}
	jmena := []string{"openATV"}
	var dalsi [][]string
	if stahniJSON(FlashImageURL+model+".json", &dalsi) == nil {
		for _, x := range dalsi {
			if len(x) == 2 && x[0] != "" && strings.HasPrefix(x[1], "http") && d[x[0]] == "" {
				d[x[0]] = x[1]
				jmena = append(jmena, x[0])
			}
		}
	}
	onMu.Lock()
	distribuce = d
	onMu.Unlock()
	return jmena, nil
}

// cislo: velikost/datum bývá číslo i řetězec
func cislo(v any) int64 {
	switch x := v.(type) {
	case float64:
		return int64(x)
	case string:
		n, _ := strconv.ParseInt(strings.TrimSpace(x), 10, 64)
		return n
	}
	return 0
}

// SeznamImage: verze a soubory jedné distribuce, nejnovější nahoře
func SeznamImage(dist string) ([]OnlineVerze, error) {
	onMu.Lock()
	u := distribuce[dist]
	onMu.Unlock()
	if u == "" {
		return nil, errors.New("neznámá distribuce")
	}
	var d map[string]map[string]map[string]any
	if err := stahniJSON(u, &d); err != nil {
		return nil, err
	}
	out := []OnlineVerze{}
	onMu.Lock()
	defer onMu.Unlock()
	for verze, soubory := range d {
		ov := OnlineVerze{Verze: verze}
		for klic, s := range soubory {
			odkaz, _ := s["link"].(string)
			nazev, _ := s["name"].(string)
			if nazev == "" {
				nazev = klic
			}
			if lu, err := url.Parse(odkaz); err != nil || (lu.Scheme != "https" && lu.Scheme != "http") || !strings.HasSuffix(strings.ToLower(lu.Path), ".zip") {
				continue
			}
			f := OnlineSoubor{Nazev: nazev, Odkaz: odkaz, Vel: cislo(s["size"]), Datum: cislo(s["date"])}
			povolene[odkaz] = f
			ov.Soubory = append(ov.Soubory, f)
		}
		if len(ov.Soubory) == 0 {
			continue
		}
		sort.Slice(ov.Soubory, func(i, j int) bool {
			if ov.Soubory[i].Datum != ov.Soubory[j].Datum {
				return ov.Soubory[i].Datum > ov.Soubory[j].Datum
			}
			return ov.Soubory[i].Nazev > ov.Soubory[j].Nazev
		})
		out = append(out, ov)
	}
	// řazení verzí: nejdřív bez EOL/BETA, pak podle nejnovějšího souboru
	sort.SliceStable(out, func(i, j int) bool {
		si, sj := stariVerze(out[i].Verze), stariVerze(out[j].Verze)
		if si != sj {
			return si < sj
		}
		return out[i].Soubory[0].Datum > out[j].Soubory[0].Datum
	})
	return out, nil
}

func stariVerze(v string) int {
	l := strings.ToLower(v)
	switch {
	case strings.Contains(l, "eol"):
		return 2
	case strings.Contains(l, "beta"), strings.Contains(l, "factory"), strings.Contains(l, "develop"):
		return 1
	}
	return 0
}

// Misto: odhad místa pro image (zip ≈ kernel + rootfs) a disk, kam se vejde; "" = nikam → vložit flashku
func Misto(vel int64) (potrebaMB int64, disk string, disky []Disk, err error) {
	p, err := InfoPrijimace()
	if err != nil {
		return 0, "", nil, err
	}
	potrebaMB = vel/1048576 + 150
	for _, d := range p.Disky {
		if d.VolnoMB >= potrebaMB && disk == "" {
			disk = d.Cesta
		}
	}
	return potrebaMB, disk, p.Disky, nil
}

// FlashOnline stáhne image do počítače a nahraje ho jako ZIP z počítače (kontrola modelu, místa, slot, ofgwrite).
func FlashOnline(odkaz string, v Volby) error {
	onMu.Lock()
	f, ok := povolene[odkaz]
	onMu.Unlock()
	if !ok {
		return errors.New("vyber image ze seznamu")
	}
	if f.Vel > 0 {
		potreba, disk, _, err := Misto(f.Vel)
		if err != nil {
			return err
		}
		if disk == "" {
			return fmt.Errorf("V přijímači není kam image rozbalit (potřeba asi %d MB). Vlož do přijímače USB flashku s aspoň %d MB volného místa a zkus to znovu.", potreba, potreba)
		}
	}
	if !Uloha.Zacni() {
		return errors.New("nahrávání image už běží")
	}
	go func() { Uloha.Konec(flashOnline(f, v, Uloha)) }()
	return nil
}

type citacStahovani struct {
	r      io.Reader
	n, cel int64
	p      *prubeh.Prubeh
	posl   time.Time
}

func (c *citacStahovani) Read(b []byte) (int, error) {
	n, err := c.r.Read(b)
	c.n += int64(n)
	if time.Since(c.posl) > 400*time.Millisecond {
		c.posl = time.Now()
		pct := 0
		if c.cel > 0 {
			pct = int(30 * c.n / c.cel)
		}
		c.p.Krok(fmt.Sprintf("Stahuji image do počítače… %d / %d MB", c.n>>20, c.cel>>20), pct)
	}
	return n, err
}

func flashOnline(f OnlineSoubor, v Volby, p *prubeh.Prubeh) error {
	defer Uklid() // stažený ZIP v počítači po dokončení smazat (zabírá stovky MB)
	p.Krok("Stahuji "+f.Nazev+"…", 0)
	q, _ := http.NewRequest("GET", f.Odkaz, nil)
	q.Header.Set("User-Agent", box.UA)
	r, err := (&http.Client{Timeout: 60 * time.Minute}).Do(q)
	if err != nil {
		return errors.New("image nejde stáhnout, zkontroluj internet v počítači")
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return fmt.Errorf("stahování image skončilo chybou %d", r.StatusCode)
	}
	cel := r.ContentLength
	if cel <= 0 {
		cel = f.Vel
	}
	t, err := os.CreateTemp("", "e2studio-image-*.zip")
	if err != nil {
		return err
	}
	_, err = io.Copy(t, &citacStahovani{r: r.Body, cel: cel, p: p})
	t.Close()
	if err != nil {
		os.Remove(t.Name())
		return errors.New("stahování image se přerušilo")
	}
	mu.Lock()
	if pcZip != "" {
		os.Remove(pcZip)
	}
	pcZip = t.Name()
	mu.Unlock()
	p.Zapis(fmt.Sprintf("Staženo %s (%d MB).", f.Nazev, cel>>20))
	z, err := zip.OpenReader(t.Name())
	if err != nil {
		return errors.New("stažený soubor není platný ZIP")
	}
	var pol []Soubor
	for _, x := range z.File {
		pol = append(pol, Soubor{Jmeno: x.Name, Vel: int64(x.UncompressedSize64)})
	}
	z.Close()
	ro, err := rozeber(pol)
	if err != nil {
		return err
	}
	ro.Zdroj, ro.Zip, ro.Nazev = "pc", t.Name(), path.Base(f.Nazev)
	if _, err := dokonci(ro); err != nil {
		return err
	}
	if !ro.ModelSedi {
		// seznam je pro model přijímače – název ZIPu a složka ale mohou mít jiné značení (např. factory image)
		p.Zapis("Upozornění: " + ro.ModelText + " Image je ze seznamu pro tento model, pokračuji.")
	}
	return flash(ro, v, p)
}
