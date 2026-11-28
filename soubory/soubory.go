// Package soubory: dvoupanelový správce souborů jako v DCC (28. 11. 2026, uživatel: „chybí ftp“) – vlevo počítač,
// vpravo přijímač přes SFTP na stávajícím SSH spojení. Kopírování oběma směry včetně složek (s průběhem a zrušením),
// mazání, přejmenování, nová složka a úprava textových souborů přímo na přijímači.
package soubory

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"satelit-nastroj/box"

	"github.com/pkg/sftp"
)

// ── strany: počítač a přijímač ───────────────────────────────────────────

type strana interface {
	ReadDir(p string) ([]os.FileInfo, error)
	Stat(p string) (os.FileInfo, error)
	Lstat(p string) (os.FileInfo, error)
	Open(p string) (io.ReadCloser, error)
	Create(p string, mode os.FileMode) (io.WriteCloser, error)
	MkdirAll(p string) error
	RemoveAll(p string) error
	Rename(z, na string) error
	Join(a ...string) string
	Dir(p string) string
	Base(p string) string
	Koren() string
}

type pc struct{}

func (pc) ReadDir(p string) ([]os.FileInfo, error) {
	e, err := os.ReadDir(p)
	var out []os.FileInfo
	for _, x := range e {
		if i, err := x.Info(); err == nil {
			out = append(out, i)
		}
	}
	return out, err
}
func (pc) Stat(p string) (os.FileInfo, error)  { return os.Stat(p) }
func (pc) Lstat(p string) (os.FileInfo, error) { return os.Lstat(p) }
func (pc) Open(p string) (io.ReadCloser, error) {
	return os.Open(p)
}
func (pc) Create(p string, mode os.FileMode) (io.WriteCloser, error) {
	return os.OpenFile(p, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
}
func (pc) MkdirAll(p string) error   { return os.MkdirAll(p, 0o755) }
func (pc) RemoveAll(p string) error  { return os.RemoveAll(p) }
func (pc) Rename(z, na string) error { return os.Rename(z, na) }
func (pc) Join(a ...string) string   { return filepath.Join(a...) }
func (pc) Dir(p string) string       { return filepath.Dir(p) }
func (pc) Base(p string) string      { return filepath.Base(p) }
func (pc) Koren() string {
	if d, err := os.UserHomeDir(); err == nil {
		return d
	}
	return string(filepath.Separator)
}

type prijimac struct{}

func (prijimac) ReadDir(p string) ([]os.FileInfo, error) {
	c, err := box.SFTP()
	if err != nil {
		return nil, err
	}
	return c.ReadDir(p)
}
func (prijimac) Stat(p string) (os.FileInfo, error) {
	c, err := box.SFTP()
	if err != nil {
		return nil, err
	}
	return c.Stat(p)
}
func (prijimac) Lstat(p string) (os.FileInfo, error) {
	c, err := box.SFTP()
	if err != nil {
		return nil, err
	}
	return c.Lstat(p)
}
func (prijimac) Open(p string) (io.ReadCloser, error) {
	c, err := box.SFTP()
	if err != nil {
		return nil, err
	}
	return c.Open(p)
}
func (prijimac) Create(p string, mode os.FileMode) (io.WriteCloser, error) {
	c, err := box.SFTP()
	if err != nil {
		return nil, err
	}
	f, err := c.Create(p)
	if err != nil {
		return nil, err
	}
	c.Chmod(p, mode)
	return f, nil
}
func (prijimac) MkdirAll(p string) error {
	c, err := box.SFTP()
	if err != nil {
		return err
	}
	return c.MkdirAll(p)
}
func (prijimac) RemoveAll(p string) error {
	c, err := box.SFTP()
	if err != nil {
		return err
	}
	return c.RemoveAll(p)
}
func (prijimac) Rename(z, na string) error {
	c, err := box.SFTP()
	if err != nil {
		return err
	}
	if err := c.PosixRename(z, na); err != nil {
		return c.Rename(z, na)
	}
	return nil
}
func (prijimac) Join(a ...string) string { return path.Join(a...) }
func (prijimac) Dir(p string) string     { return path.Dir(p) }
func (prijimac) Base(p string) string    { return path.Base(p) }
func (prijimac) Koren() string           { return "/" }

// Stranu vybere podle názvu z okna programu.
func vyber(s string) (strana, error) {
	switch s {
	case "pc":
		return pc{}, nil
	case "box":
		return prijimac{}, nil
	}
	return nil, errors.New("neznámá strana")
}

// ── výpis složky ─────────────────────────────────────────────────────────

type Polozka struct {
	Jmeno  string `json:"jm"`
	Slozka bool   `json:"dir"`
	Vel    int64  `json:"vel"`
	Cas    int64  `json:"cas"`
	Odkaz  bool   `json:"odkaz,omitempty"`
	Prava  string `json:"prava,omitempty"`
}

type Vypis struct {
	Cesta     string    `json:"cesta"`
	Nadrazena string    `json:"nadrazena"` // "" = nejvýš
	Polozky   []Polozka `json:"polozky"`
}

// disky: písmena disků ve Windows
func disky() []Polozka {
	var out []Polozka
	for c := 'A'; c <= 'Z'; c++ {
		d := string(c) + `:\`
		if _, err := os.Stat(d); err == nil {
			out = append(out, Polozka{Jmeno: d, Slozka: true})
		}
	}
	return out
}

const maxOdkazu = 300 // u tisíců odkazů (picony) se cíl nezjišťuje – SFTP by trvalo minuty

func Seznam(s, cesta string) (*Vypis, error) {
	st, err := vyber(s)
	if err != nil {
		return nil, err
	}
	if cesta == "" {
		cesta = st.Koren()
	}
	if s == "pc" && runtime.GOOS == "windows" && cesta == "\\" {
		return &Vypis{Cesta: "", Polozky: disky()}, nil
	}
	info, err := st.ReadDir(cesta)
	if err != nil {
		return nil, fmt.Errorf("složku %s nejde otevřít: %v", cesta, chybaCesty(err))
	}
	v := &Vypis{Cesta: cesta, Polozky: []Polozka{}}
	if d := st.Dir(cesta); d != cesta {
		v.Nadrazena = d
	} else if s == "pc" && runtime.GOOS == "windows" {
		v.Nadrazena = "\\" // z kořene disku na seznam disků
	}
	odkazu := 0
	for _, i := range info {
		if i.Mode()&fs.ModeSymlink != 0 {
			odkazu++
		}
	}
	for _, i := range info {
		p := Polozka{Jmeno: i.Name(), Slozka: i.IsDir(), Vel: i.Size(), Cas: i.ModTime().Unix()}
		if s == "box" {
			p.Prava = i.Mode().Perm().String()
		}
		if i.Mode()&fs.ModeSymlink != 0 {
			p.Odkaz = true
			if odkazu <= maxOdkazu {
				if c, err := st.Stat(st.Join(cesta, i.Name())); err == nil {
					p.Slozka, p.Vel = c.IsDir(), c.Size()
				}
			}
		}
		v.Polozky = append(v.Polozky, p)
	}
	sort.Slice(v.Polozky, func(a, b int) bool {
		x, y := v.Polozky[a], v.Polozky[b]
		if x.Slozka != y.Slozka {
			return x.Slozka
		}
		return strings.ToLower(x.Jmeno) < strings.ToLower(y.Jmeno)
	})
	return v, nil
}

func chybaCesty(err error) string {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return "neexistuje"
	case errors.Is(err, fs.ErrPermission):
		return "nemáš oprávnění"
	}
	return err.Error()
}

// ── kopírování s průběhem ────────────────────────────────────────────────

type Uloha struct {
	mu      sync.Mutex
	bezi    bool
	zrusit  bool
	soubor  string
	hotovo  int64
	celkem  int64
	pocet   int
	pocetC  int
	chyba   string
	zprava  string
	zacatek time.Time
}

var uloha = &Uloha{}

func (u *Uloha) Stav() map[string]any {
	u.mu.Lock()
	defer u.mu.Unlock()
	rych := int64(0)
	if s := time.Since(u.zacatek).Seconds(); u.bezi && s > 1 {
		rych = int64(float64(u.hotovo) / s)
	}
	return map[string]any{"bezi": u.bezi, "soubor": u.soubor, "hotovo": u.hotovo, "celkem": u.celkem, "pocet": u.pocet,
		"pocetCelkem": u.pocetC, "chyba": u.chyba, "zprava": u.zprava, "rychlost": rych}
}

type polozkaKopie struct {
	z, na  string
	slozka bool
	vel    int64
	mode   os.FileMode
}

var errZruseno = errors.New("kopírování zrušeno")

// seznamKopie projde zdroje (i složky do hloubky) a připraví cesty v cíli.
func seznamKopie(zs, cs strana, zdroje []string, cil string) ([]polozkaKopie, int64, error) {
	var out []polozkaKopie
	var celkem int64
	var projdi func(z, na string) error
	projdi = func(z, na string) error {
		i, err := zs.Stat(z)
		if err != nil {
			return fmt.Errorf("%s: %s", z, chybaCesty(err))
		}
		if !i.IsDir() {
			out = append(out, polozkaKopie{z: z, na: na, vel: i.Size(), mode: i.Mode().Perm()})
			celkem += i.Size()
			return nil
		}
		out = append(out, polozkaKopie{z: z, na: na, slozka: true})
		obsah, err := zs.ReadDir(z)
		if err != nil {
			return fmt.Errorf("%s: %s", z, chybaCesty(err))
		}
		for _, x := range obsah {
			if x.Mode()&fs.ModeSymlink != 0 && !x.IsDir() { // odkaz: zkopíruje se, kam vede (soubor); odkazy na složky se přeskočí kvůli smyčkám
				if c, err := zs.Stat(zs.Join(z, x.Name())); err != nil || c.IsDir() {
					continue
				}
			}
			if err := projdi(zs.Join(z, x.Name()), cs.Join(na, x.Name())); err != nil {
				return err
			}
		}
		return nil
	}
	for _, z := range zdroje {
		if err := projdi(z, cs.Join(cil, zs.Base(z))); err != nil {
			return nil, 0, err
		}
	}
	return out, celkem, nil
}

type pocitadlo struct {
	w io.Writer
	u *Uloha
}

func (p pocitadlo) Write(b []byte) (int, error) {
	p.u.mu.Lock()
	z := p.u.zrusit
	p.u.hotovo += int64(len(b))
	p.u.mu.Unlock()
	if z {
		return 0, errZruseno
	}
	return p.w.Write(b)
}

// citac počítá přenesené bajty na straně čtení (aby zápis do SFTP mohl jet souběžně)
type citac struct {
	r io.Reader
	u *Uloha
}

func (c citac) Read(b []byte) (int, error) {
	c.u.mu.Lock()
	z := c.u.zrusit
	c.u.mu.Unlock()
	if z {
		return 0, errZruseno
	}
	n, err := c.r.Read(b)
	c.u.mu.Lock()
	c.u.hotovo += int64(n)
	c.u.mu.Unlock()
	return n, err
}

// prenes: stahování z přijímače přes souběžné čtení SFTP (WriteTo), nahrávání přes souběžný zápis (ReadFromWithConcurrency)
func prenes(w io.Writer, r io.Reader, u *Uloha) error {
	if f, ok := r.(*sftp.File); ok {
		_, err := f.WriteTo(pocitadlo{w, u})
		return err
	}
	if f, ok := w.(*sftp.File); ok {
		_, err := f.ReadFromWithConcurrency(citac{r, u}, 64)
		return err
	}
	_, err := io.CopyBuffer(pocitadlo{w, u}, r, make([]byte, 256<<10))
	return err
}

const castecny = ".e2s-part"

// kopirujSoubor: menší soubory přes dočasné jméno a přejmenování (konfigurace se nikdy nezapíše napůl),
// velké (nahrávky) rovnou – na přijímači by jinak byly dočasně dvakrát.
func kopirujSoubor(zs, cs strana, k polozkaKopie, u *Uloha) error {
	r, err := zs.Open(k.z)
	if err != nil {
		return fmt.Errorf("%s nejde otevřít: %s", k.z, chybaCesty(err))
	}
	defer r.Close()
	mode := k.mode
	if c, err := cs.Stat(k.na); err == nil && !c.IsDir() {
		mode = c.Mode().Perm() // přepis: práva zůstanou jako u původního souboru v cíli
	} else if mode == 0 || runtime.GOOS == "windows" && strings.HasSuffix(k.z, ".sh") {
		mode = 0o644
		if strings.HasSuffix(k.na, ".sh") {
			mode = 0o755
		}
	}
	cil := k.na
	pres := k.vel < 50<<20
	if pres {
		cil = k.na + castecny
	}
	w, err := cs.Create(cil, mode)
	if err != nil {
		return fmt.Errorf("%s nejde zapsat: %s", k.na, chybaCesty(err))
	}
	err = prenes(w, r, u)
	if e := w.Close(); err == nil {
		err = e
	}
	if err != nil {
		cs.RemoveAll(cil)
		if errors.Is(err, errZruseno) {
			return err
		}
		return fmt.Errorf("%s: přenos se přerušil (%v)", k.na, err)
	}
	if pres {
		if err := cs.Rename(cil, k.na); err != nil {
			cs.RemoveAll(cil)
			return fmt.Errorf("%s nejde uložit: %s", k.na, chybaCesty(err))
		}
	}
	return nil
}

// Kopiruj spustí kopírování na pozadí. z = strana zdrojů ("pc" nebo "box"), na = strana cíle.
func Kopiruj(z, na string, zdroje []string, cil string, prepsat bool) error {
	zs, err := vyber(z)
	if err != nil {
		return err
	}
	cs, err := vyber(na)
	if err != nil {
		return err
	}
	if len(zdroje) == 0 || cil == "" {
		return errors.New("vyber soubory a otevři cílovou složku")
	}
	uloha.mu.Lock()
	if uloha.bezi {
		uloha.mu.Unlock()
		return errors.New("kopírování už běží")
	}
	uloha.mu.Unlock()
	sez, celkem, err := seznamKopie(zs, cs, zdroje, cil)
	if err != nil {
		return err
	}
	n := 0
	var existuji []string
	for _, k := range sez {
		if k.slozka {
			continue
		}
		n++
		if k.z == k.na && z == na {
			return errors.New("zdroj a cíl jsou stejná složka")
		}
		if i, err := cs.Lstat(k.na); err == nil && !i.IsDir() && !prepsat {
			existuji = append(existuji, cs.Base(k.na))
		}
	}
	if len(existuji) > 0 {
		if len(existuji) > 5 {
			existuji = append(existuji[:5], fmt.Sprintf("a dalších %d", len(existuji)-5))
		}
		return &ErrExistuje{Soubory: existuji}
	}
	uloha.mu.Lock()
	if uloha.bezi {
		uloha.mu.Unlock()
		return errors.New("kopírování už běží")
	}
	uloha.bezi, uloha.zrusit, uloha.soubor, uloha.hotovo, uloha.celkem, uloha.pocet, uloha.pocetC = true, false, "", 0, celkem, 0, n
	uloha.chyba, uloha.zprava, uloha.zacatek = "", "", time.Now()
	uloha.mu.Unlock()
	go func() {
		err := kopiruj(zs, cs, sez)
		uloha.mu.Lock()
		uloha.bezi = false
		if err != nil {
			uloha.chyba = err.Error()
		} else {
			uloha.zprava = fmt.Sprintf("Zkopírováno %d souborů (%s).", uloha.pocet, Velikost(uloha.hotovo))
		}
		uloha.mu.Unlock()
	}()
	return nil
}

func kopiruj(zs, cs strana, sez []polozkaKopie) error {
	for _, k := range sez {
		if k.slozka {
			if err := cs.MkdirAll(k.na); err != nil {
				return fmt.Errorf("složku %s nejde vytvořit: %s", k.na, chybaCesty(err))
			}
			continue
		}
		uloha.mu.Lock()
		uloha.soubor = k.na
		uloha.mu.Unlock()
		if err := kopirujSoubor(zs, cs, k, uloha); err != nil {
			return err
		}
		uloha.mu.Lock()
		uloha.pocet++
		uloha.mu.Unlock()
	}
	return nil
}

// ErrExistuje: v cíli už soubory se stejným jménem jsou – okno se zeptá, jestli přepsat.
type ErrExistuje struct{ Soubory []string }

func (e *ErrExistuje) Error() string {
	return "V cíli už jsou: " + strings.Join(e.Soubory, ", ") + ". Přepsat?"
}

func Zrus() {
	uloha.mu.Lock()
	uloha.zrusit = true
	uloha.mu.Unlock()
}

func Velikost(b int64) string {
	switch {
	case b >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(b)/(1<<30))
	case b >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(b)/(1<<20))
	case b >= 1<<10:
		return fmt.Sprintf("%.0f kB", float64(b)/(1<<10))
	}
	return fmt.Sprintf("%d B", b)
}

// ── mazání, přejmenování, nová složka ────────────────────────────────────

// chraneno: tyto složky nejde smazat celé (ani omylem)
func chraneno(s string, p string) bool {
	if s == "box" {
		switch strings.TrimRight(p, "/") {
		case "", "/bin", "/boot", "/dev", "/etc", "/etc/enigma2", "/lib", "/proc", "/sbin", "/sys", "/usr", "/var", "/media", "/media/hdd", "/home", "/home/root":
			return true
		}
		return false
	}
	c := filepath.Clean(p)
	if c == filepath.Dir(c) { // kořen disku
		return true
	}
	if d, err := os.UserHomeDir(); err == nil && c == filepath.Clean(d) {
		return true
	}
	return false
}

func Smaz(s string, cesty []string) error {
	st, err := vyber(s)
	if err != nil {
		return err
	}
	for _, p := range cesty {
		if chraneno(s, p) {
			return errors.New(p + " je systémová složka, tu program smazat nedovolí")
		}
		if err := st.RemoveAll(p); err != nil {
			return fmt.Errorf("%s nejde smazat: %s", p, chybaCesty(err))
		}
	}
	return nil
}

func platneJmeno(j string) bool {
	return j != "" && j != "." && j != ".." && !strings.ContainsAny(j, `/\`+"\x00")
}

func Prejmenuj(s, z, jmeno string) error {
	st, err := vyber(s)
	if err != nil {
		return err
	}
	if !platneJmeno(jmeno) {
		return errors.New("neplatné jméno")
	}
	na := st.Join(st.Dir(z), jmeno)
	if _, err := st.Lstat(na); err == nil {
		return errors.New(jmeno + " už ve složce je")
	}
	if err := st.Rename(z, na); err != nil {
		return fmt.Errorf("přejmenování se nepovedlo: %s", chybaCesty(err))
	}
	return nil
}

func NovaSlozka(s, kde, jmeno string) error {
	st, err := vyber(s)
	if err != nil {
		return err
	}
	if !platneJmeno(jmeno) {
		return errors.New("neplatné jméno")
	}
	if err := st.MkdirAll(st.Join(kde, jmeno)); err != nil {
		return fmt.Errorf("složku nejde vytvořit: %s", chybaCesty(err))
	}
	return nil
}

// ── úprava textového souboru ─────────────────────────────────────────────

const maxText = 2 << 20

func CtiText(s, p string) (string, error) {
	st, err := vyber(s)
	if err != nil {
		return "", err
	}
	i, err := st.Stat(p)
	if err != nil {
		return "", fmt.Errorf("%s: %s", p, chybaCesty(err))
	}
	if i.IsDir() || i.Size() > maxText {
		return "", errors.New("upravit jde jen textový soubor do 2 MB")
	}
	r, err := st.Open(p)
	if err != nil {
		return "", fmt.Errorf("%s: %s", p, chybaCesty(err))
	}
	defer r.Close()
	b, err := io.ReadAll(io.LimitReader(r, maxText+1))
	if err != nil {
		return "", err
	}
	if bytes.IndexByte(b, 0) >= 0 {
		return "", errors.New("soubor není textový (je binární)")
	}
	return string(b), nil
}

// UlozText zapíše přes dočasné jméno a přejmenování; práva zůstanou.
func UlozText(s, p, obsah string) error {
	st, err := vyber(s)
	if err != nil {
		return err
	}
	if len(obsah) > maxText {
		return errors.New("text je moc dlouhý")
	}
	mode := os.FileMode(0o644)
	if i, err := st.Stat(p); err == nil {
		mode = i.Mode().Perm()
	}
	w, err := st.Create(p+castecny, mode)
	if err != nil {
		return fmt.Errorf("%s nejde zapsat: %s", p, chybaCesty(err))
	}
	_, err = io.WriteString(w, obsah)
	if e := w.Close(); err == nil {
		err = e
	}
	if err == nil {
		err = st.Rename(p+castecny, p)
	}
	if err != nil {
		st.RemoveAll(p + castecny)
		return fmt.Errorf("%s nejde uložit: %s", p, chybaCesty(err))
	}
	return nil
}
