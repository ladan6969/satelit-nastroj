package image

// Image z internetu (28. 11. 2026, uživatel: „po kliknutí na slot mít možnost nahrát img jako je to v přijímači pod
// software – online; pokud není místo, upozornit na vložení flashky“). Stejné zdroje jako Flash Manager v openATV:
// https://images.mynonpublic.com/openatv/json/<model> a seznam dalších distribucí z
// https://raw.githubusercontent.com/OpenATV/FlashImage/gh-pages/<model>.json ([[název, url json]…]).
// JSON: {"verze": {"soubor.zip": {"link", "name", "size", "date"}}}. Stahuje počítač, do přijímače jde jen kernel+rootfs.

import (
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
// slot: cílový slot multibootu – do neběžícího jde image i bez místa přímo z počítače (disk = "primo")
func Misto(vel int64, slot int) (potrebaMB int64, disk string, disky []Disk, ramMB int64, err error) {
	p, err := InfoPrijimace()
	if err != nil {
		return 0, "", nil, 0, err
	}
	potrebaMB = vel/1048576 + 150
	disk = p.KamRozbalit(potrebaMB, "")
	if (disk == "" || disk == Pamet || (p.Multi && slot > 0 && strings.HasPrefix(slotRoot(slot), "/dev/sd"))) && muzePrimo(nil, p, slot) {
		disk = "primo" // USB slot vždy přímo (USB_SLOT_V2)
	}
	return potrebaMB, disk, p.Disky, p.RamMB, nil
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
		potreba, disk, _, _, err := Misto(f.Vel, v.Slot)
		if (disk == Pamet || disk == "primo") && v.Obnovit {
			return errors.New("obnova nastavení po nahrání potřebuje disk nebo USB flashku se zálohou – vlož flashku, nebo nahraj image bez obnovy")
		}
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
		c.p.Krok(fmt.Sprintf("Stahuji image… %d / %d MB", c.n>>20, c.cel>>20), pct)
	}
	return n, err
}

// flashOnline (uživatel 28. 11.: „pokud dám jednou stáhnout online na flash, tak ji to nebude mazat – pokud se to stáhne
// do satelitu na interní, tak smazat“): s flashkou/diskem v přijímači se celý ZIP stáhne do /media/…/images a zůstane
// tam (příště se nestahuje, vidí ho i Flash Online přijímače); bez disku dočasně přes počítač a po nahrání pryč.
func flashOnline(f OnlineSoubor, v Volby, p *prubeh.Prubeh) error {
	jm := zipJmeno(f.Odkaz)
	ro, err := naDiskPrijimace(f, jm, p)
	if err != nil {
		return err
	}
	if ro == nil { // bez disku: dočasně do počítače, do přijímače jen kernel a rootfs, pak smazat
		defer Uklid()
		t, err := stahni(f, p, func() (io.WriteCloser, string, error) {
			t, err := os.CreateTemp("", "e2studio-image-*.zip")
			if err != nil {
				return nil, "", err
			}
			return t, t.Name(), nil
		})
		if err != nil {
			return err
		}
		mu.Lock()
		if pcZip != "" {
			os.Remove(pcZip)
		}
		pcZip = t
		mu.Unlock()
		if ro, err = rozeberPC(t, jm); err != nil {
			return err
		}
	}
	if !ro.ModelSedi {
		// seznam je pro model přijímače – název ZIPu a složka ale mohou mít jiné značení (např. factory image)
		p.Zapis("Upozornění: " + ro.ModelText + " Image je ze seznamu pro tento model, pokračuji.")
	}
	return flash(ro, v, p)
}

var reZipJmeno = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+-]{0,150}\.zip$`)

// zipJmeno: jméno ZIPu podle odkazu (poslední část cesty)
func zipJmeno(odkaz string) string {
	if u, err := url.Parse(odkaz); err == nil {
		if j := path.Base(u.Path); reZipJmeno.MatchString(j) {
			return j
		}
	}
	return "image-" + fmt.Sprint(time.Now().Unix()) + ".zip"
}

// stahni: image z internetu do zapisovače (soubor v počítači nebo rovnou do přijímače přes SFTP)
func stahni(f OnlineSoubor, p *prubeh.Prubeh, otevri func() (io.WriteCloser, string, error)) (string, error) {
	p.Krok("Stahuji "+f.Nazev+"…", 0)
	q, _ := http.NewRequest("GET", f.Odkaz, nil)
	q.Header.Set("User-Agent", box.UA)
	r, err := (&http.Client{Timeout: 60 * time.Minute}).Do(q)
	if err != nil {
		return "", errors.New("image nejde stáhnout, zkontroluj internet v počítači")
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return "", fmt.Errorf("stahování image skončilo chybou %d", r.StatusCode)
	}
	cel := r.ContentLength
	if cel <= 0 {
		cel = f.Vel
	}
	w, jm, err := otevri()
	if err != nil {
		return "", err
	}
	_, err = io.Copy(w, &citacStahovani{r: r.Body, cel: cel, p: p})
	if e := w.Close(); err == nil {
		err = e
	}
	if err != nil {
		return jm, errors.New("stahování image se přerušilo")
	}
	p.Zapis(fmt.Sprintf("Staženo %s (%d MB).", f.Nazev, cel>>20))
	return jm, nil
}

// naDiskPrijimace: s flashkou/diskem (místo na ZIP i rozbalení) stáhne ZIP rovnou do /media/…/images – nebo použije
// ten, který tam už je; nil = disk není
func naDiskPrijimace(f OnlineSoubor, jm string, p *prubeh.Prubeh) (*Rozbor, error) {
	pr, err := InfoPrijimace()
	if err != nil {
		return nil, err
	}
	for _, z := range pr.Zipy { // už stažený dřív (stejné jméno i velikost)
		if path.Base(z.Jmeno) == jm && (f.Vel == 0 || z.Vel == f.Vel) {
			p.Zapis("Image už je v přijímači: " + z.Jmeno + " – nestahuji ho znovu.")
			return RozeberBox(z.Jmeno)
		}
	}
	vel := f.Vel
	if vel <= 0 {
		vel = 1 << 30
	}
	potreba := 2*(vel>>20) + 150 // ZIP + rozbalený kernel a rootfs
	disk := ""
	for _, d := range pr.Disky {
		if d.VolnoMB >= potreba && (disk == "" || d.Cesta == "/media/hdd") {
			disk = d.Cesta
		}
	}
	if disk == "" {
		return nil, nil
	}
	cil := disk + "/images/" + jm
	if o, _ := box.Prikaz(`mkdir -p "` + disk + `/images" && echo OK`); !strings.Contains(o, "OK") {
		return nil, errors.New("na " + disk + " nejde vytvořit složka images")
	}
	c, err := box.SFTP()
	if err != nil {
		return nil, err
	}
	if _, err := stahni(f, p, func() (io.WriteCloser, string, error) {
		w, err := c.Create(cil + ".e2s-part")
		if err != nil {
			return nil, "", errors.New("ZIP nejde zapsat na " + disk + ": " + err.Error())
		}
		return w, cil, nil
	}); err != nil {
		box.Prikaz(`rm -f "` + cil + `.e2s-part"`)
		return nil, err
	}
	if o, _ := box.Prikaz(`mv -f "` + cil + `.e2s-part" "` + cil + `" && echo OK`); !strings.Contains(o, "OK") {
		return nil, errors.New("ZIP nejde uložit do přijímače")
	}
	p.Zapis("ZIP zůstává v přijímači: " + cil + " (příště se nestahuje, vidí ho i Flash Online přijímače).")
	return RozeberBox(cil)
}
