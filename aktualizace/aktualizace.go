// Package aktualizace: program se sám aktualizuje podle version.json z GitHub Releases, záložně z ladan.cz (jako MojeTV plugin).
// Nová verze se stáhne vedle programu, ověří se SHA256, běžící .exe se přejmenuje na .stara (Windows to u běžícího
// programu dovolí), nová verze se dá na jeho místo a spustí; stará se smaže při dalším startu.
package aktualizace

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// AKT_GITHUB_V1 (2. 12. 2026, uživatel: „aktualizace z githubu“): nabídka i program z GitHub Releases
// (releases/latest/download – bez limitu GitHub API), ladan.cz jako záloha, když GitHub nejde. Verze do 0.15.25 znají
// jen ladan.cz, proto se vydává na obě místa (nahrat_e2studio.sh).

// URL nabídky nové verze; prázdná = aktualizace vypnutá.
var URL = "https://github.com/ladan6969/satelit-nastroj/releases/latest/download/version.json"

// Zaloha: nabídka na ladan.cz, když GitHub nejde (prázdná = bez zálohy)
var Zaloha = "https://ladan.cz/e2studio/version.json"

type Info struct {
	Verze    string `json:"verze"`
	URL      string `json:"url"`
	SHA256   string `json:"sha256"`
	Velikost int64  `json:"velikost,omitempty"`
	Poznamka string `json:"poznamka,omitempty"`
}

var (
	mu       sync.Mutex
	nalezeno *Info
)

var reSha = regexp.MustCompile(`^[0-9a-f]{64}$`)

// Novejsi: je verze a novější než b (čísla oddělená tečkou)?
func Novejsi(a, b string) bool {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(pa) || i < len(pb); i++ {
		x, y := 0, 0
		if i < len(pa) {
			x, _ = strconv.Atoi(pa[i])
		}
		if i < len(pb) {
			y, _ = strconv.Atoi(pb[i])
		}
		if x != y {
			return x > y
		}
	}
	return false
}

// Zjisti stáhne version.json z GitHubu i z ladan.cz a nabídne novější z nich (jen když je novější než verze programu).
// AKT_OBE_V1 (2. 12. 2026, uživatel: „píše že 0.15.28 je aktuální“ – hned po vydání 0.15.29 GitHub ještě chvíli dával
// starý version.json z mezipaměti a program se na ladan.cz neptal, protože GitHub odpověděl): ptát se obou, vzít novější.
func Zjisti(verze, ua string) (*Info, error) {
	mu.Lock()
	mojeVerze = verze
	mu.Unlock()
	if URL == "" {
		return nil, nil
	}
	zdroje := []string{URL}
	if Zaloha != "" {
		zdroje = append(zdroje, Zaloha)
	}
	type odp struct {
		i   *Info
		err error
	}
	vys := make([]odp, len(zdroje))
	var wg sync.WaitGroup
	for k, u := range zdroje {
		wg.Add(1)
		go func(k int, u string) {
			defer wg.Done()
			i, err := nactiNabidku(u, ua)
			vys[k] = odp{i, err}
		}(k, u)
	}
	wg.Wait()
	var nej *Info
	var chyba error
	for _, x := range vys { // při stejné verzi vyhrává GitHub (je první)
		if x.err != nil {
			if chyba == nil {
				chyba = x.err
			}
			continue
		}
		if x.i != nil && (nej == nil || Novejsi(x.i.Verze, nej.Verze)) {
			nej = x.i
		}
	}
	if nej == nil {
		return nil, chyba // obě selhaly → chyba; jinak nil = nic nového
	}
	if !Novejsi(nej.Verze, verze) {
		return nil, nil
	}
	mu.Lock()
	nalezeno = nej
	mu.Unlock()
	return nej, nil
}

// zjistiZ: nabídka z jednoho zdroje (jen novější než verze programu)
func zjistiZ(u, verze, ua string) (*Info, error) {
	i, err := nactiNabidku(u, ua)
	if err != nil || i == nil || !Novejsi(i.Verze, verze) {
		return nil, err
	}
	return i, nil
}

// nactiNabidku: version.json z jedné adresy (bez mezipaměti – parametr t a Cache-Control); nil = neplatná nabídka
func nactiNabidku(u, ua string) (*Info, error) {
	sep := "?"
	if strings.Contains(u, "?") {
		sep = "&"
	}
	q, _ := http.NewRequest("GET", u+sep+"t="+strconv.FormatInt(time.Now().Unix(), 10), nil)
	q.Header.Set("User-Agent", ua)
	q.Header.Set("Cache-Control", "no-cache")
	r, err := (&http.Client{Timeout: 15 * time.Second}).Do(q)
	if err != nil {
		return nil, err
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return nil, fmt.Errorf("nabídka aktualizace: chyba %d", r.StatusCode)
	}
	var i Info
	if err := json.NewDecoder(io.LimitReader(r.Body, 65536)).Decode(&i); err != nil {
		return nil, err
	}
	i.SHA256 = strings.ToLower(i.SHA256)
	if i.Verze == "" || !strings.HasPrefix(i.URL, "https://") || !reSha.MatchString(i.SHA256) {
		return nil, nil
	}
	return &i, nil
}

var mojeVerze string // verze běžícího programu (pro nové načtení nabídky před stažením)

// Nalezena: poslední nalezená novější verze (nebo nil).
func Nalezena() *Info {
	mu.Lock()
	defer mu.Unlock()
	return nalezeno
}

// Uklid smaže starou verzi po předchozí aktualizaci.
func Uklid() {
	if exe, err := os.Executable(); err == nil {
		os.Remove(exe + ".stara")
	}
}

// Stahni stáhne nabídnutou verzi do cil a ověří SHA256.
func Stahni(i *Info, cil, ua string) error {
	q, _ := http.NewRequest("GET", i.URL, nil)
	q.Header.Set("User-Agent", ua)
	r, err := (&http.Client{Timeout: 10 * time.Minute}).Do(q)
	if err != nil {
		return errors.New("novou verzi se nepodařilo stáhnout, zkontroluj internet")
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return fmt.Errorf("novou verzi se nepodařilo stáhnout (chyba %d)", r.StatusCode)
	}
	f, err := os.OpenFile(cil, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return errors.New("novou verzi nejde uložit vedle programu: " + err.Error())
	}
	h := sha256.New()
	_, err = io.Copy(io.MultiWriter(f, h), io.LimitReader(r.Body, 200<<20))
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		os.Remove(cil)
		return errors.New("stahování nové verze se přerušilo")
	}
	if hex.EncodeToString(h.Sum(nil)) != i.SHA256 {
		os.Remove(cil)
		return errors.New("stažená verze nesouhlasí s kontrolním součtem, program jsem nezměnil")
	}
	return nil
}

// stahniAktualni: nabídku načte znovu těsně před stažením – mezi spuštěním programu a kliknutím mohla vyjít další verze
// a stažený soubor by nesouhlasil se starým kontrolním součtem (28. 11. 2026, W7: 0.10.1 v paměti, na webu už 0.10.2);
// při nesouhlasu (nahrávání právě probíhá) to po chvíli zkusí ještě jednou
func stahniAktualni(i *Info, cil, ua string) error {
	mu.Lock()
	v := mojeVerze
	mu.Unlock()
	for pokus := 0; ; pokus++ {
		if c, err := Zjisti(v, ua); err == nil && c != nil {
			i = c
		}
		err := Stahni(i, cil, ua)
		if err == nil {
			return nil
		}
		// GitHub nejde stáhnout → stejná verze z ladan.cz (AKT_GITHUB_V1)
		if Zaloha != "" && !strings.Contains(err.Error(), "kontrolním součtem") {
			if c, e := zjistiZ(Zaloha, v, ua); e == nil && c != nil && c.URL != i.URL {
				if Stahni(c, cil, ua) == nil {
					return nil
				}
			}
		}
		if pokus >= 1 || !strings.Contains(err.Error(), "kontrolním součtem") {
			return err
		}
		time.Sleep(3 * time.Second)
	}
}

// Proved stáhne novou verzi, vymění ji za běžící program a spustí ji. Po úspěchu má volající program ukončit.
func Proved(ua string) error {
	i := Nalezena()
	if i == nil {
		return errors.New("novější verze není")
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if exe, err = filepath.EvalSymlinks(exe); err != nil {
		return err
	}
	nova := exe + ".nova"
	if err := stahniAktualni(i, nova, ua); err != nil {
		return err
	}
	stara := exe + ".stara"
	os.Remove(stara)
	if err := os.Rename(exe, stara); err != nil {
		os.Remove(nova)
		return errors.New("program nejde vyměnit (složka jen pro čtení?): " + err.Error())
	}
	if err := os.Rename(nova, exe); err != nil {
		os.Rename(stara, exe)
		return errors.New("program nejde vyměnit: " + err.Error())
	}
	c := exec.Command(exe, os.Args[1:]...)
	c.Stdout, c.Stderr = os.Stdout, os.Stderr
	if err := c.Start(); err != nil {
		os.Rename(exe, nova)
		os.Rename(stara, exe)
		return errors.New("novou verzi nejde spustit: " + err.Error())
	}
	return nil
}
