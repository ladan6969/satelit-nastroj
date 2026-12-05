// Package picony: aktuální picony z projektu github.com/picons/picons (GPL-3.0) a z ladan.cz do přijímače, vestavěná loga
// chybějících kanálů, picony s názvem, bílé pozadí, záloha a úklid zastíněných piconů.
package picony

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"regexp"
	"satelit-nastroj/box"
	"satelit-nastroj/kanaly"
	"satelit-nastroj/prubeh"
	"sort"
	"strconv"
	"strings"
	"time"
)

//go:embed loga
var loga embed.FS

// Volby nahrání piconů
type Volby struct {
	Rozliseni string
	Styl      string
	Rozsah    string // vse | moje
	Dir       string
	Zaloha    bool
}

// ── nabídka piconů z GitHubu ─────────────────────────────────────────────
type asset struct {
	Name      string `json:"name"`
	URL       string `json:"browser_download_url"`
	Size      int64  `json:"size"`
	hostovany bool   // z ladan.cz – stahuje se podepsaným odkazem
}

var reAsset = regexp.MustCompile(`^enigma2-plugin-picons-srp-full\.([0-9]+x[0-9]+-[0-9]+x[0-9]+)\.(.+?)_(.+)_all\.ipk$`)

// Velikosti, které picons/picons nevydává. Jsou sestavené ze stejných zdrojů, seznam je na ladan.cz.
var hostovaneURL = "https://ladan.cz/picony/index.json"

func hostovane() (string, []asset) {
	if klicPodpisu() == nil { // sestavení bez klíče: velikosti z ladan.cz by nešly stáhnout
		return "", nil
	}
	q, _ := http.NewRequest("GET", hostovaneURL, nil)
	q.Header.Set("User-Agent", box.UA)
	r, err := (&http.Client{Timeout: 15 * time.Second}).Do(q)
	if err != nil {
		return "", nil
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return "", nil
	}
	var d struct {
		Vydani string  `json:"vydani"`
		Assets []asset `json:"assets"`
	}
	if json.NewDecoder(r.Body).Decode(&d) != nil {
		return "", nil
	}
	for i := range d.Assets {
		d.Assets[i].hostovany = true
	}
	return d.Vydani, d.Assets
}

// vydani vrátí nabídku z GitHubu i z ladan.cz. Výpadek jednoho zdroje nevadí, pokud funguje druhý.
func vydani() (string, []asset, error) {
	tag, as, err := vydaniGitHub()
	t, h := hostovane()
	if err != nil && len(h) == 0 {
		return "", nil, err
	}
	if err != nil {
		tag = t
	}
	return tag, append(as, h...), nil
}

func vydaniGitHub() (string, []asset, error) {
	// SRP_FULL_V1 (4. 12. 2026): od 1. 12. vydává picons/picons i „channellists-…“ (jen picony jedné sítě/družic) a ty
	// bývají „latest“ → prázdná nabídka. Bere se nejnovější vydání, které má balíky srp-full.
	q, _ := http.NewRequest("GET", "https://api.github.com/repos/picons/picons/releases?per_page=20", nil)
	q.Header.Set("User-Agent", box.UA)
	r, err := (&http.Client{Timeout: 30 * time.Second}).Do(q)
	if err != nil {
		return "", nil, errors.New("nepodařilo se spojit s GitHubem, zkontroluj internet v počítači")
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return "", nil, fmt.Errorf("GitHub odpověděl chybou %d, zkus to za chvíli", r.StatusCode)
	}
	var l []struct {
		Tag    string  `json:"tag_name"`
		Draft  bool    `json:"draft"`
		Pre    bool    `json:"prerelease"`
		Assets []asset `json:"assets"`
	}
	if err := json.NewDecoder(r.Body).Decode(&l); err != nil {
		return "", nil, err
	}
	for _, d := range l {
		if d.Draft || d.Pre {
			continue
		}
		for _, a := range d.Assets {
			if strings.Contains(a.Name, "-srp-full.") {
				return d.Tag, d.Assets, nil
			}
		}
	}
	return "", nil, errors.New("na GitHubu není žádné vydání piconů srp-full")
}

// ── picony ───────────────────────────────────────────────────────────────
var reKlic = regexp.MustCompile(`^1_0_[0-9A-F]+_([0-9A-F]+_[0-9A-F]+_[0-9A-F]+_[0-9A-F]+)_0_0_0\.png$`)

func stahni(a asset, p *prubeh.Prubeh) (string, error) {
	f, err := os.CreateTemp("", "picony-*.ipk")
	if err != nil {
		return "", err
	}
	defer f.Close()
	u := a.URL
	if a.hostovany {
		if u = podepsany(a.Name, time.Now()); u == "" {
			os.Remove(f.Name())
			return "", errors.New("tato velikost piconů jde stáhnout jen oficiální verzí programu z ladan.cz")
		}
	}
	q, _ := http.NewRequest("GET", u, nil)
	q.Header.Set("User-Agent", box.UA)
	r, err := (&http.Client{Timeout: 15 * time.Minute}).Do(q)
	if err != nil {
		os.Remove(f.Name())
		return "", errors.New("stahování piconů selhalo, zkontroluj internet")
	}
	defer r.Body.Close()
	if r.StatusCode == 403 && a.hostovany {
		os.Remove(f.Name())
		return "", errors.New("ladan.cz stažení odmítl – zkontroluj, že máš v počítači správný čas, a aktualizuj program (Program → Zkontrolovat aktualizace)")
	}
	if r.StatusCode == 429 {
		os.Remove(f.Name())
		return "", errors.New("z této adresy se dnes stahovalo moc piconů, zkus to zítra")
	}
	if r.StatusCode != 200 {
		os.Remove(f.Name())
		return "", fmt.Errorf("stahování piconů selhalo (chyba %d)", r.StatusCode)
	}
	b := make([]byte, 256*1024)
	var n int64
	for {
		c, e := r.Body.Read(b)
		if c > 0 {
			if _, w := f.Write(b[:c]); w != nil {
				os.Remove(f.Name())
				return "", w
			}
			n += int64(c)
			if a.Size > 0 {
				p.Krok(fmt.Sprintf("Stahuji picony… %d MB", n/1048576), 10+int(30*n/a.Size))
			}
		}
		if e == io.EOF {
			break
		}
		if e != nil {
			os.Remove(f.Name())
			return "", errors.New("stahování piconů se přerušilo")
		}
	}
	return f.Name(), nil
}

// dataIpk najde v balíku .ipk (formát ar) soubor data.tar.gz a otevře z něj tar.
func dataIpk(soubor string) (*tar.Reader, func(), error) {
	f, err := os.Open(soubor)
	if err != nil {
		return nil, nil, err
	}
	hl := make([]byte, 8)
	if _, err := io.ReadFull(f, hl); err != nil || string(hl) != "!<arch>\n" {
		f.Close()
		return nil, nil, errors.New("stažený balík piconů je poškozený")
	}
	for {
		h := make([]byte, 60)
		if _, err := io.ReadFull(f, h); err != nil {
			f.Close()
			return nil, nil, errors.New("v balíku piconů chybí data")
		}
		jm := strings.TrimRight(strings.TrimSpace(string(h[:16])), "/")
		vel, _ := strconv.ParseInt(strings.TrimSpace(string(h[48:58])), 10, 64)
		if jm == "data.tar.gz" {
			z, err := gzip.NewReader(io.LimitReader(f, vel))
			if err != nil {
				f.Close()
				return nil, nil, err
			}
			return tar.NewReader(z), func() { z.Close(); f.Close() }, nil
		}
		if _, err := f.Seek(vel+vel%2, io.SeekCurrent); err != nil {
			f.Close()
			return nil, nil, err
		}
	}
}

// potrebaKB spočítá, kolik místa balík na přijímači zabere.
func potrebaKB(ipk string, rozbalit bool) (int64, error) {
	t, zav, err := dataIpk(ipk)
	if err != nil {
		return 0, err
	}
	defer zav()
	vel, odkazy, c := map[string]int64{}, []string{}, int64(0)
	for {
		h, e := t.Next()
		if e == io.EOF {
			break
		}
		if e != nil {
			return 0, e
		}
		jm := strings.TrimPrefix(h.Name, "./picon/")
		switch h.Typeflag {
		case tar.TypeReg:
			vel[jm] = h.Size
			c += h.Size
		case tar.TypeSymlink:
			odkazy = append(odkazy, path.Join(path.Dir(jm), h.Linkname))
		}
	}
	if rozbalit {
		for _, o := range odkazy {
			c += vel[o]
		}
	}
	return c / 1024, nil
}

var reTyp = regexp.MustCompile(`^1_0_([0-9A-F]+)_([0-9A-F]+_[0-9A-F]+_[0-9A-F]+_[0-9A-F]+)_0_0_0\.png$`)

// zastinene vybere staré picony jiného typu služby, než má balík. Enigma2 hledá nejdřív přesný typ (HD 19, 16, rádio 2…)
// a až potom typ 1, který má balík – starý soubor by tak nový picon zakryl (hlášení 10. 11. 2026: půl světlých, půl černých).
func zastinene(seznam string, klice map[string]bool) []string {
	var out []string
	for _, jm := range strings.Split(seznam, "\n") {
		jm = strings.TrimSpace(jm)
		if m := reTyp.FindStringSubmatch(jm); m != nil && m[1] != "1" && klice[m[2]] {
			out = append(out, jm)
		}
	}
	return out
}

// odklidZastinene přesune zakrývající picony do složky <picon>.zastinene (Vrátit je vrátí). Drží se jen poslední odklizení.
func odklidZastinene(dir string, klice map[string]bool) (int, error) {
	o, err := box.Prikaz("ls -1 " + dir)
	if err != nil {
		return 0, errors.New("složku piconů nejde přečíst")
	}
	pryc := zastinene(o, klice)
	if len(pryc) == 0 {
		return 0, nil
	}
	s, err := box.Relace()
	if err != nil {
		return 0, errors.New("spojení s přijímačem se přerušilo")
	}
	defer s.Close()
	s.Stdin = strings.NewReader(strings.Join(pryc, "\n") + "\n")
	z := dir + ".zastinene"
	out, err := s.CombinedOutput(`cd ` + dir + ` && rm -rf ` + z + ` && mkdir -p ` + z + ` && xargs sh -c 'mv -f "$@" ` + z + `/' _ && echo HOTOVO`)
	if err != nil || !strings.Contains(string(out), "HOTOVO") {
		return 0, errors.New("staré picony nejde odklidit: " + strings.TrimSpace(string(out)))
	}
	return len(pryc), nil
}

// Vrací počet zapsaných, klíče zapsaných piconů typu 1 a pro ně soubor loga v balíku (kam vede odkaz).
func nahrajPicony(ipk, dir, styl string, moje map[string]bool, rozbalit bool, p *prubeh.Prubeh) (int, map[string]bool, map[string]string, error) {
	klice, logoBaliku := map[string]bool{}, map[string]string{}
	// první průchod: skutečné soubory loga (na ně ukazují odkazy) a počet položek
	loga := map[string][]byte{}
	if rozbalit {
		t, zav, err := dataIpk(ipk)
		if err != nil {
			return 0, nil, nil, err
		}
		for {
			h, e := t.Next()
			if e == io.EOF {
				break
			}
			if e != nil {
				zav()
				return 0, nil, nil, e
			}
			if h.Typeflag == tar.TypeReg {
				b, _ := io.ReadAll(t)
				jm := strings.TrimPrefix(h.Name, "./picon/")
				if b, e = podloz(styl, jm, b); e != nil {
					zav()
					return 0, nil, nil, e
				}
				loga[jm] = b
			}
		}
		zav()
	}
	s, err := box.Relace()
	if err != nil {
		return 0, nil, nil, errors.New("spojení s přijímačem se přerušilo")
	}
	defer s.Close()
	vstup, err := s.StdinPipe()
	if err != nil {
		return 0, nil, nil, err
	}
	var vystup bytes.Buffer
	s.Stderr, s.Stdout = &vystup, &vystup
	if err := s.Start("mkdir -p " + dir + " && tar xf - -C " + dir); err != nil {
		return 0, nil, nil, err
	}
	w := tar.NewWriter(vstup)
	t, zav, err := dataIpk(ipk)
	if err != nil {
		vstup.Close()
		return 0, nil, nil, err
	}
	defer zav()
	n, zapsano := 0, 0
	for {
		h, e := t.Next()
		if e == io.EOF {
			break
		}
		if e != nil {
			vstup.Close()
			return 0, nil, nil, errors.New("balík piconů nejde přečíst")
		}
		jm := strings.TrimPrefix(h.Name, "./picon/")
		if jm == h.Name || jm == "" { // ./ a ./picon/
			continue
		}
		n++
		if n%500 == 0 {
			p.Krok(fmt.Sprintf("Nahrávám picony do přijímače… %d", n), 45+int(50*minInt(n, 30000)/30000))
		}
		chci := true
		if m := reKlic.FindStringSubmatch(jm); moje != nil {
			chci = m != nil && moje[m[1]]
		}
		var data []byte
		nove := &tar.Header{Name: jm, Mode: 0o644, Uid: 0, Gid: 0, ModTime: h.ModTime}
		switch h.Typeflag {
		case tar.TypeDir:
			if rozbalit {
				continue
			}
			nove.Typeflag, nove.Mode = tar.TypeDir, 0o755
		case tar.TypeSymlink:
			if rozbalit {
				cil := path.Join(path.Dir(jm), h.Linkname)
				var ok bool
				if data, ok = loga[cil]; !ok {
					continue
				}
				nove.Typeflag, nove.Size = tar.TypeReg, int64(len(data))
			} else {
				nove.Typeflag, nove.Linkname = tar.TypeSymlink, h.Linkname
			}
		case tar.TypeReg:
			if rozbalit && strings.HasPrefix(jm, "logos/") {
				continue
			}
			if data, err = io.ReadAll(t); err != nil {
				vstup.Close()
				return 0, nil, nil, err
			}
			if data, err = podloz(styl, jm, data); err != nil {
				vstup.Close()
				return 0, nil, nil, err
			}
			nove.Typeflag, nove.Size = tar.TypeReg, int64(len(data))
		default:
			continue
		}
		if !chci {
			continue
		}
		if e := w.WriteHeader(nove); e != nil {
			vstup.Close()
			return 0, nil, nil, errors.New("přenos do přijímače se přerušil: " + strings.TrimSpace(vystup.String()))
		}
		if len(data) > 0 {
			if _, e := w.Write(data); e != nil {
				vstup.Close()
				return 0, nil, nil, errors.New("přenos do přijímače se přerušil: " + strings.TrimSpace(vystup.String()))
			}
		}
		if strings.HasSuffix(jm, ".png") && !strings.HasPrefix(jm, "logos/") {
			zapsano++
			if m := reTyp.FindStringSubmatch(jm); m != nil && m[1] == "1" {
				klice[m[2]] = true
				if h.Typeflag == tar.TypeSymlink {
					logoBaliku[m[2]] = h.Linkname
				} else {
					logoBaliku[m[2]] = jm
				}
			}
		}
	}
	w.Close()
	vstup.Close()
	if err := s.Wait(); err != nil {
		return 0, nil, nil, errors.New("přijímač soubory neuložil: " + strings.TrimSpace(vystup.String()))
	}
	return zapsano, klice, logoBaliku, nil
}

// Spustit stáhne a nahraje picony podle voleb.
func Spustit(v Volby, p *prubeh.Prubeh) error {
	if !box.PlatnaSlozka(v.Dir) {
		return errors.New("neplatná složka piconů")
	}
	p.Krok("Zjišťuji nejnovější picony…", 8)
	tag, as, err := vydani()
	if err != nil {
		return err
	}
	var a *asset
	for i := range as {
		if m := reAsset.FindStringSubmatch(as[i].Name); m != nil && m[1] == v.Rozliseni && m[2] == zdrojStylu(v.Styl) {
			a = &as[i]
		}
	}
	if a == nil {
		return errors.New("vybraný styl v aktuálním vydání není, vyber jiný")
	}
	ipk, err := stahni(*a, p)
	if err != nil {
		return err
	}
	defer os.Remove(ipk)
	if v.Zaloha {
		p.Krok("Zálohuji současné picony… (může to trvat několik minut)", 42)
		o, _ := box.Prikaz(`d=` + v.Dir + `; [ -d "$d" ] || { echo ZADNA; exit 0; }
ls -1 "$d".zaloha-*.tar.gz >/dev/null 2>&1 && { echo UZ; exit 0; }
par=$(dirname "$d"); u=$(du -sk "$d" | cut -f1); f=$(df -k "$par" | tail -1 | awk '{print $(NF-2)}')
[ "$f" -gt $((u + u / 5 + 51200)) ] || { echo MALOMISTA; exit 0; }
tar czf "$d.zaloha-$(date +%Y%m%d-%H%M).tar.gz" -C "$par" "$(basename "$d")" && echo OK`)
		switch {
		case strings.Contains(o, "MALOMISTA"):
			return errors.New("na přijímači není dost místa na zálohu. Odškrtni zálohu, nebo uvolni místo")
		case strings.Contains(o, "UZ"):
			p.Zapis("Záloha původních piconů už existuje, nová se nedělá.")
		case strings.Contains(o, "ZADNA"):
		case strings.Contains(o, "OK"):
			p.Zapis("Původní picony jsou zazálohované.")
		default:
			return fmt.Errorf("záloha se nepovedla: %s", strings.TrimSpace(o))
		}
	}
	var moje map[string]bool
	rozbalit := false
	if v.Rozsah == "moje" {
		// NALADENE_V1 (17. 11. 2026, uživatel: „programy se dají řadit podle satelitu“): všechny naladěné kanály (lamedb/lamedb5)
		// + kanály z přehledů – ne jen přehledy, jinak by kanály procházené podle satelitu nebo poskytovatele picony neměly
		o, err := box.Prikaz("cat " + box.Etc() + "/*.tv " + box.Etc() + "/*.radio 2>/dev/null")
		if err != nil && o == "" {
			return errors.New("seznam kanálů nejde načíst")
		}
		moje = map[string]bool{}
		klic := func(a, b, c, d string) string {
			return kanaly.HexKlic(a) + "_" + kanaly.HexKlic(b) + "_" + kanaly.HexKlic(c) + "_" + kanaly.HexKlic(d)
		}
		for _, m := range kanaly.ReSluzba.FindAllStringSubmatch(o, -1) {
			if m[1] != "0" {
				moje[klic(m[1], m[2], m[3], m[4])] = true
			}
		}
		vPrehledech := len(moje)
		ld, _ := box.Prikaz("cat " + box.Etc() + "/lamedb 2>/dev/null")
		for k := range kanaly.NazvyLamedb(ld) {
			if !strings.Contains(k, "|") {
				moje[k] = true
			}
		}
		ld5, _ := box.Prikaz("cat " + box.Etc() + "/lamedb5 2>/dev/null")
		for _, m := range kanaly.ReLamedb5.FindAllStringSubmatch(ld5, -1) { // s:SID:NS:TSID:ONID:typ:…
			moje[klic(m[1], m[3], m[4], m[2])] = true
		}
		rozbalit = true
		p.Zapis(fmt.Sprintf("Naladěných kanálů je %d (z toho v přehledech %d).", len(moje), vPrehledech))
	} else {
		mo, _ := box.Prikaz("cat /proc/mounts")
		nej, typ := "", ""
		for _, r := range strings.Split(mo, "\n") {
			f := strings.Fields(r)
			if len(f) >= 3 && len(f[1]) > len(nej) && (v.Dir == f[1] || f[1] == "/" || strings.HasPrefix(v.Dir, f[1]+"/")) {
				nej, typ = f[1], f[2]
			}
		}
		if typ == "vfat" || typ == "exfat" || typ == "msdos" || typ == "fuseblk" || typ == "ntfs" {
			rozbalit = true // tyto souborové systémy neumí symbolické odkazy
		}
	}
	if moje == nil {
		if kb, e := potrebaKB(ipk, rozbalit); e == nil {
			o, _ := box.Prikaz(`d=` + v.Dir + `; while [ ! -d "$d" ]; do d=$(dirname "$d"); done; f=$(df -k "$d" | tail -1 | awk '{print $(NF-2)}'); u=0; [ -d "` + v.Dir + `" ] && u=$(du -sk "` + v.Dir + `" | cut -f1); echo $((f + u))`)
			if f, e := strconv.ParseInt(strings.TrimSpace(o), 10, 64); e == nil && f > 0 && kb+10240 > f {
				return fmt.Errorf("tato velikost se do přijímače nevejde (potřeba %d MB, k dispozici %d MB). Vyber menší velikost, nebo jen picony z mých přehledů", kb/1024, f/1024)
			}
		}
	}
	p.Krok("Nahrávám picony do přijímače…", 45)
	n, klice, logoBaliku, err := nahrajPicony(ipk, v.Dir, v.Styl, moje, rozbalit, p)
	if err != nil {
		return err
	}
	p.Zapis(fmt.Sprintf("Nahráno %d piconů z vydání %s. Ostatní zůstaly beze změny.", n, tag))
	d, err := doplnLoga(ipk, v, moje, klice) // vestavěná loga přidá do klice
	if err != nil {
		return err
	}
	if d > 0 {
		p.Zapis(fmt.Sprintf("Doplněno %d piconů nových kanálů CANAL+, které v balíku chybí.", d))
	}
	p.Krok("Vytvářím picony s názvem pro kanály bez loga…", 96)
	nz, nazvy, err := doplnNazvy(v, klice, logoBaliku)
	if err != nil {
		return err
	}
	if nz > 0 {
		p.Zapis(fmt.Sprintf("%d kanálů zatím logo nemá (nebo měly logo stanice, která dřív vysílala pod stejným číslem) – dostaly picon s názvem kanálu. Až logo vyjde, program ho při dalším spuštění nahradí.", nz))
	}
	// až nakonec: staré picony jiného typu zakrývají i vestavěná loga a picony s názvem (CANAL+ Drama × Comedy Central)
	p.Krok("Hledám staré picony, které by nové zakryly…", 98)
	vse := map[string]bool{}
	for k := range klice {
		vse[k] = true
	}
	for _, k := range nazvy {
		vse[k] = true
	}
	z, err := odklidZastinene(v.Dir, vse)
	if err != nil {
		return err
	}
	if z > 0 {
		p.Zapis(fmt.Sprintf("Odklizeno %d starých piconů, které nové zakrývaly (jsou ve složce %s.zastinene, Vrátit zpět je vrátí).", z, v.Dir))
	}
	if n := obnovVlastni(v.Dir); n > 0 {
		p.Zapis(fmt.Sprintf("Vlastní picony z editoru kanálů (%d) zůstaly beze změny.", n))
	}
	zapisStav(v, a.Name) // pro upozornění na novější vydání po připojení
	return nil
}

// doplnLoga přidá picony kanálů, které projekt picons/picons zatím nemá (9. 11. 2026). Co už v balíku je, se nepřidává,
// takže až je projekt doplní, použije se jeho verze.
func doplnLoga(ipk string, v Volby, moje map[string]bool, klice map[string]bool) (int, error) {
	t, zav, err := dataIpk(ipk)
	if err != nil {
		return 0, err
	}
	defer zav()
	vBaliku := map[string]bool{}
	for {
		h, e := t.Next()
		if e == io.EOF {
			break
		}
		if e != nil {
			return 0, errors.New("balík piconů nejde přečíst")
		}
		vBaliku[strings.TrimPrefix(h.Name, "./picon/")] = true
	}
	soubory := logaKDoplneni(v, vBaliku, moje)
	if len(soubory) == 0 {
		return 0, nil
	}
	for jm := range soubory { // vlastní logo má přednost před piconem s názvem
		if m := reTyp.FindStringSubmatch(jm); m != nil {
			klice[m[2]] = true
		}
	}
	var buf bytes.Buffer
	w := tar.NewWriter(&buf)
	for jm, data := range soubory {
		if e := w.WriteHeader(&tar.Header{Name: jm, Mode: 0o644, Size: int64(len(data)), Typeflag: tar.TypeReg, ModTime: time.Now()}); e != nil {
			return 0, e
		}
		if _, e := w.Write(data); e != nil {
			return 0, e
		}
	}
	w.Close()
	s, err := box.Relace()
	if err != nil {
		return 0, errors.New("spojení s přijímačem se přerušilo")
	}
	defer s.Close()
	s.Stdin = &buf
	if o, e := s.CombinedOutput("mkdir -p " + v.Dir + " && tar xf - -C " + v.Dir); e != nil {
		return 0, errors.New("přijímač soubory neuložil: " + strings.TrimSpace(string(o)))
	}
	return len(soubory), nil
}

// logaKDoplneni vybere z vestavěných log ta pro zvolený styl a velikost, která v balíku nejsou a kanál uživatel chce.
func logaKDoplneni(v Volby, vBaliku, moje map[string]bool) map[string][]byte {
	pozadi := "transparent"
	if strings.HasSuffix(v.Styl, "reflection") {
		pozadi = "reflection"
	}
	slozka := "loga/" + strings.SplitN(v.Rozliseni, "-", 2)[0] + "/" + pozadi
	polozky, err := loga.ReadDir(slozka)
	if err != nil { // pro tuto velikost vestavěná loga nejsou
		return nil
	}
	out := map[string][]byte{}
	for _, e := range polozky {
		jm := e.Name()
		m := reKlic.FindStringSubmatch(jm)
		if m == nil || vBaliku[jm] || (moje != nil && !moje[m[1]]) {
			continue
		}
		if b, err := loga.ReadFile(slozka + "/" + jm); err == nil {
			if b, err = podloz(v.Styl, jm, b); err == nil {
				out[jm] = b
			}
		}
	}
	return out
}

// Vrat vrátí odklizené a zazálohované picony.
func Vrat(dir string) (string, error) {
	if !box.PlatnaSlozka(dir) {
		return "", errors.New("neplatná složka piconů")
	}
	// odklizené zakrývající picony (odklidZastinene) zpět, pak původní záloha; stačí jedno z obojího
	o, err := box.Prikaz(`d=` + dir + `; z="$d.zastinene"; b=$(ls -1t "$d".zaloha-*.tar.gz 2>/dev/null | tail -1); [ -n "$b" ] || [ -d "$z" ] || { echo ZADNA; exit 0; }
if [ -d "$z" ]; then mkdir -p "$d" && ls -1 "$z" | (cd "$z" && xargs sh -c 'mv -f "$@" '"$d"'/' _) && rmdir "$z" || { echo CHYBA_ZASTINENE; exit 1; }; fi
if [ -n "$b" ]; then tar xzf "$b" -C "$(dirname "$d")" || exit 1; fi
echo HOTOVO`)
	if strings.Contains(o, "ZADNA") {
		return "", errors.New("pro tuto složku žádná záloha není")
	}
	if err != nil || !strings.Contains(o, "HOTOVO") {
		return "", errors.New("obnova se nepovedla: " + strings.TrimSpace(o))
	}
	return "Původní picony jsou obnovené. Nově přidané picony kanálů, které dřív žádný neměly, ve složce zůstaly.", nil
}

// Nabidka: vydání, velikosti, styly a styly pro každou velikost (pro výběr v okně programu).
func Nabidka() (map[string]any, error) {
	tag, as, err := vydani()
	if err != nil {
		return nil, err
	}
	roz, sty, var_ := map[string]bool{}, map[string]bool{}, map[string]map[string]bool{}
	for _, a := range as {
		if x := reAsset.FindStringSubmatch(a.Name); x != nil {
			roz[x[1]], sty[x[2]] = true, true
			if var_[x[1]] == nil {
				var_[x[1]] = map[string]bool{}
			}
			var_[x[1]][x[2]] = true
		}
	}
	k := func(s map[string]bool) []string {
		o := []string{}
		for x := range s {
			o = append(o, x)
		}
		sort.Strings(o)
		return o
	}
	pridejBilou(sty, var_)
	varianty := map[string][]string{}
	for x, s := range var_ {
		varianty[x] = k(s)
	}
	return map[string]any{"vydani": tag, "rozliseni": k(roz), "styly": k(sty), "varianty": varianty}, nil
}

// NastavZdroj: jiná adresa nabídky z ladan.cz (SAT_PICONY, jen pro zkoušky).
func NastavZdroj(u string) { hostovaneURL = u }

// minInt: místo vestavěné min() (Go 1.21+), aby šlo sestavit i Go 1.20 pro Windows 7
func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
