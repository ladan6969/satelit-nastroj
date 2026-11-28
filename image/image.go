// Package image: nahrání zálohy image ze ZIPu do přijímače (28. 11. 2026, uživatel: „možnost nahrát backup img ze zip“).
// ZIP (openATV ImageBackup / image ke stažení) z počítače nebo už ležící v přijímači v /media/*/images. Z něj se vezme
// složka modelu (např. gigablue/ue4k) s kernel*.bin a rootfs.*, rozbalí se na disk přijímače a flashne ofgwrite –
// u multiboot přijímačů do zvoleného slotu (/boot/STARTUP_N). Kontroly: model, místo, nahrávání, nanečisto (ofgwrite -n).
package image

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"

	"satelit-nastroj/box"
	"satelit-nastroj/prubeh"
)

// Uloha: běžící nahrávání/flash s logem
var Uloha = &prubeh.Prubeh{}

const cilSlozka = "images/e2studio-flash" // na disku přijímače (/media/hdd/…)

// skript ofgwrite si do tmpfs /newroot zkopíruje ofgwrite_bin a nechá ho připojený – po zkoušce a zápisu do jiného slotu uklidit
const uklidNewroot = `while grep -q " /newroot " /proc/mounts; do umount /newroot 2>/dev/null || break; done; rmdir /newroot 2>/dev/null; true`

// Soubor v ZIPu
type Soubor struct {
	Jmeno string `json:"jmeno"`
	Vel   int64  `json:"vel"`
}

// Rozbor: co v ZIPu je a zda sedí na přijímač
type Rozbor struct {
	Zdroj     string   `json:"zdroj"` // pc | box
	Zip       string   `json:"zip"`   // cesta (na PC nebo v přijímači)
	Nazev     string   `json:"nazev"` // jméno souboru
	Slozka    string   `json:"slozka"`
	Kernel    string   `json:"kernel"`
	Rootfs    string   `json:"rootfs"`
	Verze     string   `json:"verze,omitempty"` // obsah imageversion
	Velikost  int64    `json:"velikost"`        // kernel + rootfs
	ModelSedi bool     `json:"modelSedi"`
	ModelText string   `json:"modelText"`
	Slozky    []string `json:"slozky,omitempty"` // víc modelů v jednom ZIPu
	soubory   []string
}

var reKernel = regexp.MustCompile(`^(kernel|kernel_auto|oe_kernel|uImage)(\.bin)?$`)
var reRootfs = regexp.MustCompile(`^(rootfs\.(tar\.bz2|tar\.xz|bin|ubi|ext4)|root_cfe_auto\.(bin|jffs2)|rootfs\.tar)$`)

// rozeber najde v seznamu souborů ZIPu složku s kernelem a rootfs.
func rozeber(polozky []Soubor) (*Rozbor, error) {
	type sl struct {
		kernel, rootfs, verze string
		vel                   int64
	}
	sez := map[string]*sl{}
	for _, p := range polozky {
		d, f := path.Split(strings.TrimPrefix(p.Jmeno, "./"))
		d = strings.TrimSuffix(d, "/")
		if sez[d] == nil {
			sez[d] = &sl{}
		}
		switch {
		case reKernel.MatchString(f):
			sez[d].kernel = f
			sez[d].vel += p.Vel
		case reRootfs.MatchString(f):
			sez[d].rootfs = f
			sez[d].vel += p.Vel
		case f == "imageversion":
			sez[d].verze = f
		}
	}
	var kand []string
	for d, s := range sez {
		if s.kernel != "" && s.rootfs != "" {
			kand = append(kand, d)
		}
	}
	if len(kand) == 0 {
		return nil, errors.New("v ZIPu není image pro Enigma2 (chybí kernel a rootfs)")
	}
	sort.Strings(kand)
	s := sez[kand[0]]
	r := &Rozbor{Slozka: kand[0], Kernel: s.kernel, Rootfs: s.rootfs, Velikost: s.vel, Slozky: kand}
	for _, f := range []string{s.kernel, s.rootfs, s.verze} {
		if f != "" {
			r.soubory = append(r.soubory, path.Join(kand[0], f))
		}
	}
	return r, nil
}

// ── přijímač: model, sloty, místo ────────────────────────────────────────

type Prijimac struct {
	Model    string   `json:"model"`  // machinemake / box_type (gbue4k)
	Znacka   string   `json:"znacka"` // brandoem (gigablue)
	Multi    bool     `json:"multi"`  // multiboot
	Sloty    []Slot   `json:"sloty"`
	Disky    []Disk   `json:"disky"`
	Ofgwrite bool     `json:"ofgwrite"`
	Zipy     []Soubor `json:"zipy"` // ZIPy už v přijímači
}

type Slot struct {
	Cislo     int    `json:"cislo"`
	Aktualni  bool   `json:"aktualni"`
	Popis     string `json:"popis"`
	Image     string `json:"image"` // „openatv 7.5.1“, „neznámý image“, "" = prázdný
	Sestaveni string `json:"sestaveni,omitempty"`
}

type Disk struct {
	Cesta   string `json:"cesta"`
	VolnoMB int64  `json:"volnoMB"`
}

const infoSkript = `grep -hE '^(machinemake|box_type|brandoem)=' /etc/image-version 2>/dev/null
echo "host=$(cat /etc/hostname 2>/dev/null)"
command -v ofgwrite >/dev/null && echo ofg=1
A=$(cat /boot/STARTUP 2>/dev/null)
for f in /boot/STARTUP_[0-9]*; do [ -f "$f" ] || continue; n=${f##*_}; case "$n" in *[!0-9]*) continue;; esac
 r=$(grep -o 'root=[^ ]*' "$f" | head -1 | cut -d= -f2-); sd=$(grep -o 'rootsubdir=[^ ]*' "$f" | head -1 | cut -d= -f2-)
 k=$(grep -o 'kernel[0-9]*' "$f" | head -1); akt=0; [ "$(cat "$f")" = "$A" ] && akt=1
 iv=; odp=
 if [ $akt = 1 ]; then iv=/etc/image-version
 else
  mp=$(grep "^$r " /proc/mounts | head -1 | cut -d' ' -f2)
  t=$(blkid "$r" 2>/dev/null | grep -o ' TYPE="[^"]*"' | cut -d'"' -f2)
  if [ -z "$mp" ] && [ -b "$r" ] && [ -n "$t" ]; then mkdir -p /tmp/e2s-slot && mount -t "$t" -o ro "$r" /tmp/e2s-slot 2>/dev/null && mp=/tmp/e2s-slot && odp=1; fi
  [ -n "$mp" ] && iv="$mp/$sd/etc/image-version"
 fi
 o=
 if [ -n "$iv" ] && [ -f "$iv" ]; then o="$(grep -h '^distro=' "$iv" | cut -d= -f2) $(grep -h '^imageversion=' "$iv" | cut -d= -f2)|$(grep -hE '^(imagebuild|build)=' "$iv" | head -1 | cut -d= -f2)"
 elif [ -n "$iv" ] && [ -d "${iv%/etc/image-version}/etc" ]; then o="neznámý image|"; fi
 [ "$odp" = 1 ] && umount /tmp/e2s-slot 2>/dev/null
 echo "slot=$n|$akt|$k $r${sd:+ $sd}|$o"
done
rmdir /tmp/e2s-slot 2>/dev/null
for d in /media/hdd /media/usb /media/mmc /media/sdcard /media/usb2; do
 mountpoint -q "$d" 2>/dev/null || continue
 echo "disk=$d|$(df -k "$d" | tail -1 | awk '{print $(NF-2)}')"
 for z in "$d"/images/*.zip "$d"/*.zip; do [ -f "$z" ] && echo "zip=$z|$(stat -c %s "$z")"; done
done
true`

func InfoPrijimace() (*Prijimac, error) {
	o, err := box.Prikaz(infoSkript)
	if err != nil && o == "" {
		return nil, errors.New("přijímač neodpovídá")
	}
	p := &Prijimac{Sloty: []Slot{}, Disky: []Disk{}, Zipy: []Soubor{}}
	host := ""
	for _, r := range strings.Split(o, "\n") {
		k, v, ok := strings.Cut(strings.TrimSpace(r), "=")
		if !ok {
			continue
		}
		switch k {
		case "machinemake":
			p.Model = v
		case "box_type":
			if p.Model == "" {
				p.Model = v
			}
		case "brandoem":
			p.Znacka = v
		case "host":
			host = v
		case "ofg":
			p.Ofgwrite = true
		case "slot":
			x := strings.SplitN(v, "|", 5)
			if len(x) >= 3 {
				n, _ := strconv.Atoi(x[0])
				sl := Slot{Cislo: n, Aktualni: x[1] == "1", Popis: strings.TrimSpace(x[2])}
				if len(x) == 5 {
					sl.Image, sl.Sestaveni = strings.TrimSpace(x[3]), strings.TrimSpace(x[4])
				}
				p.Sloty = append(p.Sloty, sl)
			}
		case "disk":
			x := strings.SplitN(v, "|", 2)
			if len(x) == 2 {
				kb, _ := strconv.ParseInt(x[1], 10, 64)
				p.Disky = append(p.Disky, Disk{Cesta: x[0], VolnoMB: kb / 1024})
			}
		case "zip":
			x := strings.SplitN(v, "|", 2)
			if len(x) == 2 {
				b, _ := strconv.ParseInt(x[1], 10, 64)
				p.Zipy = append(p.Zipy, Soubor{Jmeno: x[0], Vel: b})
			}
		}
	}
	if p.Model == "" {
		p.Model = host
	}
	sort.Slice(p.Sloty, func(i, j int) bool { return p.Sloty[i].Cislo < p.Sloty[j].Cislo })
	p.Multi = len(p.Sloty) > 1
	return p, nil
}

// modelSedi: image je pro tento přijímač? Podle jména ZIPu (openatv-7.5.1-gbue4k-…) nebo složky (gigablue/ue4k).
func modelSedi(r *Rozbor, p *Prijimac) (bool, string) {
	m := strings.ToLower(p.Model)
	if m == "" {
		return false, "Model přijímače se nepodařilo zjistit."
	}
	jm := strings.ToLower(r.Nazev)
	if regexp.MustCompile(`(^|[-_.])` + regexp.QuoteMeta(m) + `([-_.]|$)`).MatchString(jm) {
		return true, "Image je pro " + p.Model + " (podle názvu ZIPu)."
	}
	casti := strings.Split(strings.ToLower(r.Slozka), "/")
	posl := casti[len(casti)-1]
	if posl == m || (len(posl) >= 3 && strings.HasSuffix(m, posl) && (p.Znacka == "" || casti[0] == strings.ToLower(p.Znacka))) {
		return true, "Image je pro " + p.Model + " (podle složky " + r.Slozka + ")."
	}
	return false, "Image vypadá jako pro jiný přijímač (složka " + r.Slozka + ", soubor " + r.Nazev + "), přijímač je " + p.Model + ". Nahrání cizího image může přijímač zablokovat."
}

// ── ZIP z počítače ───────────────────────────────────────────────────────

var (
	mu       sync.Mutex
	pcZip    string // dočasný soubor nahraný z prohlížeče
	posledni *Rozbor
)

// UlozZip uloží ZIP z prohlížeče do dočasného souboru (starý smaže) a rozebere ho.
func UlozZip(jmeno string, r io.Reader) (*Rozbor, error) {
	f, err := os.CreateTemp("", "e2studio-image-*.zip")
	if err != nil {
		return nil, err
	}
	if _, err := io.Copy(f, r); err != nil {
		f.Close()
		os.Remove(f.Name())
		return nil, errors.New("ZIP se nepodařilo přijmout")
	}
	f.Close()
	mu.Lock()
	if pcZip != "" {
		os.Remove(pcZip)
	}
	pcZip = f.Name()
	mu.Unlock()
	z, err := zip.OpenReader(f.Name())
	if err != nil {
		return nil, errors.New("soubor není platný ZIP")
	}
	defer z.Close()
	var pol []Soubor
	for _, x := range z.File {
		pol = append(pol, Soubor{Jmeno: x.Name, Vel: int64(x.UncompressedSize64)})
	}
	r2, err := rozeber(pol)
	if err != nil {
		return nil, err
	}
	r2.Zdroj, r2.Zip, r2.Nazev = "pc", f.Name(), path.Base(strings.ReplaceAll(jmeno, `\`, "/"))
	for _, x := range z.File {
		if x.Name == path.Join(r2.Slozka, "imageversion") {
			if rc, err := x.Open(); err == nil {
				b, _ := io.ReadAll(io.LimitReader(rc, 4096))
				rc.Close()
				r2.Verze = strings.TrimSpace(string(b))
			}
		}
	}
	return dokonci(r2)
}

func dokonci(r *Rozbor) (*Rozbor, error) {
	p, err := InfoPrijimace()
	if err != nil {
		return nil, err
	}
	r.ModelSedi, r.ModelText = modelSedi(r, p)
	mu.Lock()
	posledni = r
	mu.Unlock()
	return r, nil
}

// ── ZIP už v přijímači ───────────────────────────────────────────────────

var reZipBox = regexp.MustCompile(`^/media/[A-Za-z0-9_.+-]+/([A-Za-z0-9_.+-]+/)?[A-Za-z0-9_.+-]+\.zip$`)

// RozeberBox rozebere ZIP uložený v přijímači (unzip -l).
func RozeberBox(cesta string) (*Rozbor, error) {
	if !reZipBox.MatchString(cesta) || strings.Contains(cesta, "..") {
		return nil, errors.New("neplatná cesta k ZIPu")
	}
	o, err := box.Prikaz("unzip -l '" + cesta + "' 2>&1")
	if err != nil {
		return nil, errors.New("ZIP v přijímači nejde přečíst: " + box.Zkrat(o))
	}
	var pol []Soubor
	for _, r := range strings.Split(o, "\n") {
		f := strings.Fields(r)
		if len(f) >= 4 {
			if n, err := strconv.ParseInt(f[0], 10, 64); err == nil && strings.Contains(f[1], "-") {
				pol = append(pol, Soubor{Jmeno: strings.Join(f[3:], " "), Vel: n})
			}
		}
	}
	r, err := rozeber(pol)
	if err != nil {
		return nil, err
	}
	r.Zdroj, r.Zip, r.Nazev = "box", cesta, path.Base(cesta)
	v, _ := box.Prikaz("unzip -p '" + cesta + "' '" + path.Join(r.Slozka, "imageversion") + "' 2>/dev/null | head -c 2000")
	r.Verze = strings.TrimSpace(v)
	return dokonci(r)
}

// ── nahrání a flash ──────────────────────────────────────────────────────

type Volby struct {
	Slot           int  // 0 = bez multibootu
	Restart        bool // po flashi jiného slotu do něj restartovat
	Nanecisto      bool // ofgwrite -n
	CiziModel      bool // uživatel potvrdil image, jehož model se neověřil
	Obnovit        bool // po nahrání obnovit nastavení ze zálohy (FastRestore v novém image)
	ObnovitPluginy bool
}

func Flash(v Volby) error {
	mu.Lock()
	r := posledni
	mu.Unlock()
	if r == nil {
		return errors.New("nejdřív vyber ZIP s image")
	}
	if !r.ModelSedi && !v.CiziModel {
		return errors.New(r.ModelText)
	}
	if !Uloha.Zacni() {
		return errors.New("nahrávání image už běží")
	}
	go func() { Uloha.Konec(flash(r, v, Uloha)) }()
	return nil
}

func flash(r *Rozbor, v Volby, p *prubeh.Prubeh) error {
	pr, err := InfoPrijimace()
	if err != nil {
		return err
	}
	if strings.Contains(box.API("/web/timerlist"), "<e2state>2") {
		return errors.New("přijímač právě nahrává, image nahraj až po skončení nahrávání")
	}
	aktualni := !pr.Multi
	if pr.Multi {
		ok := false
		for _, s := range pr.Sloty {
			if s.Cislo == v.Slot {
				ok, aktualni = true, s.Aktualni
			}
		}
		if !ok {
			return errors.New("vyber slot, do kterého se image nahraje")
		}
	}
	// disk s místem (rootfs se rozbaluje mimo flash; ofgwrite čte z disku)
	potreba := r.Velikost/1048576 + 100
	disk := ""
	for _, d := range pr.Disky {
		if d.VolnoMB >= potreba && (disk == "" || r.Zdroj == "box" && strings.HasPrefix(r.Zip, d.Cesta+"/")) {
			disk = d.Cesta
		}
	}
	if disk == "" {
		return fmt.Errorf("V přijímači není kam image rozbalit (potřeba %d MB). Vlož do přijímače USB flashku s aspoň %d MB volného místa a zkus to znovu.", potreba, potreba)
	}
	if !pr.Ofgwrite {
		p.Krok("Instaluji ofgwrite…", 2)
		if o, err := box.Prikaz("opkg update >/dev/null 2>&1; opkg install ofgwrite 2>&1"); err != nil {
			return errors.New("ofgwrite se nepodařilo nainstalovat: " + box.Zkrat(o))
		}
	}
	cil := disk + "/" + cilSlozka
	if o, err := box.Prikaz("rm -rf '" + cil + "' && mkdir -p '" + cil + "' && echo OK"); err != nil || !strings.Contains(o, "OK") {
		return errors.New("na disku přijímače nejde vytvořit složka " + cil)
	}
	if r.Zdroj == "box" {
		p.Krok("Rozbaluji image v přijímači…", 10)
		arg := ""
		for _, f := range r.soubory {
			arg += " '" + f + "'"
		}
		o, err := box.Prikaz("unzip -o -j '" + r.Zip + "'" + arg + " -d '" + cil + "' 2>&1")
		if err != nil {
			return errors.New("rozbalení se nepovedlo: " + box.Zkrat(o))
		}
	} else if err := nahrajZPC(r, cil, p); err != nil {
		return err
	}
	p.Zapis(fmt.Sprintf("Image %s je připravený v %s.", r.Nazev, cil))
	if !v.Obnovit && !v.Nanecisto { // staré příznaky by nový image nečekaně obnovil
		box.Prikaz("rm -f /media/*/images/config/settings /media/*/images/config/plugins /media/*/images/config/noplugins")
	}
	if v.Obnovit && !v.Nanecisto {
		if err := priznakObnovy(disk, v.ObnovitPluginy); err != nil {
			return err
		}
		p.Zapis("Po prvním startu nového image se obnoví nastavení" + map[bool]string{true: " i pluginy", false: ""}[v.ObnovitPluginy] + " ze zálohy (jen když je nový image stejná distribuce).")
	}
	par := "-k -r"
	if pr.Multi {
		par += fmt.Sprintf(" -m%d", v.Slot)
	}
	if v.Nanecisto {
		p.Krok("Zkouška nanečisto (ofgwrite -n)…", 90)
		o, _ := box.Prikaz("ofgwrite -n " + par + " '" + cil + "' 2>&1 | tail -n 40")
		p.Zapis("Výpis ofgwrite v režimu bez zápisu (hlášky „Successfully flashed“ jen ukazují, co by se udělalo):")
		for _, x := range strings.Split(strings.TrimSpace(o), "\n") {
			p.Zapis(x)
		}
		box.Prikaz("rm -rf '" + cil + "'; " + uklidNewroot)
		p.Zapis("Nanečisto: nic se nezapsalo, rozbalený image je zase smazaný.")
		return nil
	}
	if !aktualni {
		p.Krok(fmt.Sprintf("Zapisuji image do slotu %d (obvykle 1–3 minuty)…", v.Slot), 70)
		o, _ := box.Prikaz("ofgwrite " + par + " '" + cil + "' 2>&1 | tail -n 25")
		for _, x := range strings.Split(strings.TrimSpace(o), "\n") {
			p.Zapis(x)
		}
		box.Prikaz("rm -rf '" + cil + "'; " + uklidNewroot)
		if !strings.Contains(o, "Successfully flashed") || strings.Contains(o, "Error flashing") || strings.Contains(o, "error!") {
			return errors.New("ofgwrite neohlásil úspěch – podrobnosti v logu výše")
		}
		p.Zapis(fmt.Sprintf("Image je ve slotu %d.", v.Slot))
		if v.Restart {
			box.Prikaz(fmt.Sprintf("cp /boot/STARTUP_%d /boot/STARTUP && sync && (sleep 2; reboot) >/dev/null 2>&1 </dev/null &", v.Slot))
			p.Zapis("Přijímač se restartuje do nového image. Spojení se teď přeruší – po naběhnutí se připoj znovu (nový image může mít jiné heslo nebo jen telnet).")
		} else {
			p.Zapis("Do nového image přepneš v přijímači v menu multibootu (nebo tady znovu s volbou restartu).")
		}
		return nil
	}
	// běžící systém: ofgwrite zastaví Enigmu, zapíše a restartuje – spojení se přeruší, proto na pozadí s logem na disku
	p.Krok("Zapisuji image do běžícího systému – přijímač se po zápisu sám restartuje…", 80)
	box.Prikaz("nohup ofgwrite -f " + par + " '" + cil + "' > '" + disk + "/images/e2studio-ofgwrite.log' 2>&1 </dev/null &")
	p.Zapis("ofgwrite běží. Přijímač teď vypne obraz, zapíše image (několik minut) a restartuje se. Nevypínej ho ze sítě!")
	p.Zapis("Po naběhnutí se připoj znovu – čerstvý image nemá heslo root, program ho pak nastaví přes telnet. Log zápisu: " + disk + "/images/e2studio-ofgwrite.log")
	return nil
}

func nahrajZPC(r *Rozbor, cil string, p *prubeh.Prubeh) error {
	z, err := zip.OpenReader(r.Zip)
	if err != nil {
		return errors.New("ZIP z počítače už není k dispozici, vyber ho znovu")
	}
	defer z.Close()
	c, err := box.SFTP()
	if err != nil {
		return err
	}
	var hotovo int64
	for _, x := range z.File {
		chci := false
		for _, f := range r.soubory {
			if x.Name == f {
				chci = true
			}
		}
		if !chci {
			continue
		}
		rc, err := x.Open()
		if err != nil {
			return err
		}
		w, err := c.Create(cil + "/" + path.Base(x.Name))
		if err != nil {
			rc.Close()
			return errors.New("do přijímače nejde zapisovat: " + err.Error())
		}
		cr := &citac{r: rc, f: func(n int64) {
			hotovo += n
			if r.Velikost > 0 {
				p.Krok(fmt.Sprintf("Nahrávám image do přijímače… %d / %d MB", hotovo>>20, r.Velikost>>20), 10+int(70*hotovo/r.Velikost))
			}
		}}
		_, err = w.ReadFromWithConcurrency(cr, 64)
		if e := w.Close(); err == nil {
			err = e
		}
		rc.Close()
		if err != nil {
			return errors.New("přenos image se přerušil: " + err.Error())
		}
	}
	return nil
}

type citac struct {
	r io.Reader
	f func(int64)
}

func (c *citac) Read(b []byte) (int, error) {
	n, err := c.r.Read(b)
	if n > 0 {
		c.f(int64(n))
	}
	return n, err
}

// Uklid smaže ZIP nahraný z počítače (konec programu nebo nový výběr).
func Uklid() {
	mu.Lock()
	if pcZip != "" {
		os.Remove(pcZip)
		pcZip = ""
	}
	mu.Unlock()
}

// UklidStare smaže dočasné ZIPy po minulém běhu programu (okno se zavřelo dřív, než se uklidily).
func UklidStare() {
	if s, _ := filepath.Glob(filepath.Join(os.TempDir(), "e2studio-image-*.zip")); len(s) > 0 {
		for _, f := range s {
			os.Remove(f)
		}
	}
}

// SpustSlot restartuje přijímač do jiného slotu multibootu (jako menu multibootu v přijímači).
func SpustSlot(n int) error {
	p, err := InfoPrijimace()
	if err != nil {
		return err
	}
	var sl *Slot
	for i := range p.Sloty {
		if p.Sloty[i].Cislo == n {
			sl = &p.Sloty[i]
		}
	}
	switch {
	case sl == nil:
		return errors.New("takový slot přijímač nemá")
	case sl.Aktualni:
		return errors.New("tento slot už běží")
	case sl.Image == "":
		return errors.New("slot je prázdný – nejdřív do něj nahraj image")
	case strings.Contains(box.API("/web/timerlist"), "<e2state>2"):
		return errors.New("přijímač právě nahrává, restartuj až po skončení nahrávání")
	}
	o, _ := box.Prikaz(fmt.Sprintf("cp /boot/STARTUP_%d /boot/STARTUP && sync && echo OK && (sleep 2; reboot) >/dev/null 2>&1 </dev/null &", n))
	if !strings.Contains(o, "OK") {
		return errors.New("přepnutí slotu se nepovedlo: " + box.Zkrat(o))
	}
	return nil
}
