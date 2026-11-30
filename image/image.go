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
	MistoOK   bool     `json:"mistoOK"`          // je kam rozbalit (disk/USB nebo RAM)
	MistoText string   `json:"mistoText"`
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
	Model       string    `json:"model"`  // machinemake / box_type (gbue4k)
	Znacka      string    `json:"znacka"` // brandoem (gigablue)
	Multi       bool      `json:"multi"`  // multiboot
	Sloty       []Slot    `json:"sloty"`
	Disky       []Disk    `json:"disky"`
	Ofgwrite    bool      `json:"ofgwrite"`
	Zipy        []Soubor  `json:"zipy"` // ZIPy už v přijímači
	Nepripojene []NepDisk `json:"nepripojene"`
	RamMB       int64     `json:"ramMB"`   // volno v /tmp (RAM) – náhradní místo, když není disk ani USB
	FlashMB     int64     `json:"flashMB"` // volno ve vnitřní paměti (/) – jen pro přehled, image se tam rozbalit nedá (přepisuje se)
}

// Pamet: náhradní místo pro rozbalení image v RAM. ofgwrite při zápisu přesouvá /var/volatile (/tmp) do nového
// kořene („Move mountpoint of image files“), takže image z /tmp zapsat umí – i do běžícího systému bez multibootu.
const Pamet = "/tmp"

// KamRozbalit: disk/USB s místem (přednost má disk, kde už ZIP leží), jinak /tmp, když se vejde do RAM; "" = nikam
func (p *Prijimac) KamRozbalit(potrebaMB int64, zip string) string {
	disk := ""
	for _, d := range p.Disky {
		if d.VolnoMB >= potrebaMB && (disk == "" || zip != "" && strings.HasPrefix(zip, d.Cesta+"/")) {
			disk = d.Cesta
		}
	}
	if disk == "" && p.RamMB >= potrebaMB+rezervaRAM {
		disk = Pamet
	}
	return disk
}

const rezervaRAM = 120 // MB, které musí v RAM zůstat pro přijímač a ofgwrite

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
	Typ     string `json:"typ,omitempty"` // ext4, vfat, fuseblk (NTFS přes ntfs-3g)…
}

// NepDisk: zasunutá flashka / disk, který přijímač nepřipojil (nejčastěji NTFS nebo exFAT bez ovladače)
type NepDisk struct {
	Dev string `json:"dev"`
	Typ string `json:"typ"`
	MB  int64  `json:"mb"`
}

// infoSkript: OBRAZY_V1 – i OpenPLi (bez /etc/image-version, /boot nepřipojený): box.IVInfo, box.BootNajdi
var infoSkript = box.IVInfo + box.BootNajdi + `grep -hE '^(machinemake|box_type|brandoem)=' /etc/image-version 2>/dev/null
[ -f /etc/image-version ] || sed -n "s/^\(machinebuild\|brand\)=['\"]\{0,1\}\([^'\"]*\).*/\1=\2/p" /usr/lib/enigma.info 2>/dev/null | sed 's/^machinebuild=/machinemake=/; s/^brand=/brandoem=/'
echo "host=$(cat /etc/hostname 2>/dev/null)"
command -v ofgwrite >/dev/null && echo ofg=1
A=$(cat $B/STARTUP 2>/dev/null)
for f in $B/STARTUP_[0-9]*; do [ -f "$f" ] || continue; n=${f##*_}; case "$n" in *[!0-9]*) continue;; esac
 r=$(grep -o 'root=[^ ]*' "$f" | head -n 1 | cut -d= -f2-); sd=$(grep -o 'rootsubdir=[^ ]*' "$f" | head -n 1 | cut -d= -f2-)
 k=$(grep -o 'kernel[0-9]*' "$f" | head -n 1); akt=0; [ "$(cat "$f")" = "$A" ] && akt=1
 iv=; odp=
 if [ $akt = 1 ]; then iv=/
 else
  mp=$(grep "^$r " /proc/mounts | head -n 1 | cut -d' ' -f2)
  # sloty v podsložkách jednoho oddílu (rootsubdir=linuxrootfsN): oddíl připojený jako / ukazuje jen podsložku běžícího
  # slotu – jiný slot je vidět jen po samostatném připojení (28. 11.: slot 1 se ukazoval prázdný, když běžel slot 2)
  [ -n "$sd" ] && [ "$mp" = / ] && mp=""
  t=$(blkid "$r" 2>/dev/null | grep -o ' TYPE="[^"]*"' | cut -d'"' -f2)
  if [ -z "$mp" ] && [ -b "$r" ] && [ -n "$t" ]; then mkdir -p /tmp/e2s-slot && { mount -t "$t" -o ro "$r" /tmp/e2s-slot 2>/dev/null || mount -t "$t" "$r" /tmp/e2s-slot 2>/dev/null; } && mp=/tmp/e2s-slot && odp=1; fi
  [ -n "$mp" ] && iv="$mp/$sd"
 fi
 o=
 if [ -n "$iv" ]; then o=$(ivinfo "${iv%/}"); [ -z "$o" ] && [ -d "${iv%/}/etc" ] && o="neznámý image|"; fi
 [ "$odp" = 1 ] && umount /tmp/e2s-slot 2>/dev/null
 echo "slot=$n|$akt|$k $r${sd:+ $sd}|$o"
done
rmdir /tmp/e2s-slot 2>/dev/null
` + box.BootKonec + `
# disky: všechno skutečné (/dev/…) připojené pod /media, s typem souborového systému; nep= zasunuté, ale nepřipojené
# (uživatel 28. 11.: „nejde nahrát img, protože nevidí flashku“ – flashka NTFS, image ji nepřipojil)
for d in $(awk '$1 ~ /^\/dev\// && $2 ~ /^\/media\// && $2 !~ /^\/media\/autofs/ {print $2}' /proc/mounts | sort -u); do
 echo "disk=$d|$(df -k "$d" | tail -1 | awk '{print $(NF-2)}')|$(awk -v m="$d" '$2==m {print $3; exit}' /proc/mounts)"
 for z in "$d"/images/*.zip; do [ -f "$z" ] && echo "zip=$z|$(stat -c %s "$z")"; done
 # ZIP v kořeni disku jen když je to image (kernel/rootfs uvnitř) – ne doplňky Kodi apod. (uživatel 28. 11.)
 for z in "$d"/*.zip; do [ -f "$z" ] && unzip -l "$z" 2>/dev/null | grep -qE '(rootfs[^/ ]*[.](tar|bin|ubi|ext4)|kernel[^/ ]*[.]bin|kernel_auto[.]bin|root_cfe_auto|uImage)' && echo "zip=$z|$(stat -c %s "$z")"; done
done
echo "flash=$(df -k / 2>/dev/null | tail -1 | awk '{print $(NF-2)}')"
echo "ram=$(df -k /tmp 2>/dev/null | tail -1 | awk '{print $(NF-2)}')|$(awk '/^MemAvailable:/{print $2}' /proc/meminfo)"
for b in /sys/block/sd*; do [ -e "$b" ] || continue; c=$(ls -d $b/sd* 2>/dev/null); [ -n "$c" ] || c=$b
 for x in $c; do v=/dev/${x##*/}; grep -q "^$v " /proc/mounts && continue
  t=$(blkid "$v" 2>/dev/null | grep -o ' TYPE="[^"]*"' | cut -d'"' -f2); echo "nep=$v|$t|$(( $(cat $x/size) / 2048 ))"; done
done
true`

func InfoPrijimace() (*Prijimac, error) {
	o, err := box.Prikaz(infoSkript)
	if err != nil && o == "" {
		return nil, errors.New("přijímač neodpovídá")
	}
	p := &Prijimac{Sloty: []Slot{}, Disky: []Disk{}, Zipy: []Soubor{}, Nepripojene: []NepDisk{}}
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
			x := strings.SplitN(v, "|", 3)
			if len(x) >= 2 {
				kb, _ := strconv.ParseInt(x[1], 10, 64)
				d := Disk{Cesta: x[0], VolnoMB: kb / 1024}
				if len(x) == 3 {
					d.Typ = x[2]
				}
				p.Disky = append(p.Disky, d)
			}
		case "nep":
			x := strings.SplitN(v, "|", 3)
			if len(x) == 3 {
				mb, _ := strconv.ParseInt(x[2], 10, 64)
				p.Nepripojene = append(p.Nepripojene, NepDisk{Dev: x[0], Typ: x[1], MB: mb})
			}
		case "flash":
			kb, _ := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
			p.FlashMB = kb / 1024
		case "ram":
			x := strings.SplitN(v, "|", 2)
			if len(x) == 2 {
				a, _ := strconv.ParseInt(strings.TrimSpace(x[0]), 10, 64)
				b, _ := strconv.ParseInt(strings.TrimSpace(x[1]), 10, 64)
				if b > 0 && b < a {
					a = b
				}
				p.RamMB = a / 1024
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
	return rozeberPC(f.Name(), jmeno)
}

// rozeberPC: rozbor ZIPu uloženého v počítači
func rozeberPC(cesta, jmeno string) (*Rozbor, error) {
	z, err := zip.OpenReader(cesta)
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
	r2.Zdroj, r2.Zip, r2.Nazev = "pc", cesta, path.Base(strings.ReplaceAll(jmeno, `\`, "/"))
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
	r.MistoOK, r.MistoText = mistoPro(r, p)
	mu.Lock()
	posledni = r
	mu.Unlock()
	return r, nil
}

// potrebaPro: místo v MB na rozbalení kernelu a rootfs (stejný výpočet kontroluje flash)
func potrebaPro(r *Rozbor) int64 { return r.Velikost/1048576 + 100 }

// mistoPro: upozornění na místo hned po načtení ZIPu (ne až při nahrávání)
func mistoPro(r *Rozbor, p *Prijimac) (bool, string) {
	potreba := potrebaPro(r)
	zipBox := ""
	if r.Zdroj == "box" {
		zipBox = r.Zip
	}
	kam := p.KamRozbalit(potreba, zipBox)
	if kam == "" && r.Zdroj == "pc" && strings.HasSuffix(r.Rootfs, ".tar.bz2") && p.Multi {
		return true, "Disk ani flashka nejsou potřeba: do slotu, který neběží, se image nahraje přímo z počítače. Do běžícího slotu by byla potřeba flashka."
	}
	switch kam {
	case "":
		return false, fmt.Sprintf("V přijímači není místo: na rozbalení je potřeba asi %d MB, %s a v RAM je volno jen %d MB (vnitřní paměť použít nejde, nový image ji celou přepíše). Vlož do přijímače USB flashku s aspoň %d MB volného místa a klikni na Zkontrolovat místo znovu.", potreba, popisDisku(p.Disky), p.RamMB, potreba)
	case Pamet:
		return true, fmt.Sprintf("Disk ani USB flashka není, image se rozbalí do paměti přijímače (potřeba asi %d MB, volno %d MB). Obnova nastavení po nahrání bez flashky nejde.", potreba, p.RamMB)
	default:
		return true, fmt.Sprintf("Místo je: image se rozbalí na %s (potřeba asi %d MB).", kam, potreba)
	}
}

func popisDisku(d []Disk) string {
	if len(d) == 0 {
		return "disk ani USB není připojený"
	}
	s := []string{}
	for _, x := range d {
		s = append(s, fmt.Sprintf("%s %d MB", x.Cesta, x.VolnoMB))
	}
	return "na disku je volno jen " + strings.Join(s, ", ")
}

// ZnovuMisto: nová kontrola místa pro naposledy načtený ZIP (po vložení flashky)
func ZnovuMisto() (*Rozbor, error) {
	mu.Lock()
	r := posledni
	mu.Unlock()
	if r == nil {
		return nil, errors.New("nejdřív načti ZIP s image")
	}
	return dokonci(r)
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
	v, _ := box.Prikaz("unzip -p '" + cesta + "' '" + path.Join(r.Slozka, "imageversion") + "' 2>/dev/null | head -n 40")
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
	if box.Nahrava() {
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
	potreba := potrebaPro(r)
	zipBox := ""
	if r.Zdroj == "box" {
		zipBox = r.Zip
	}
	disk := pr.KamRozbalit(potreba, zipBox)
	if (disk == "" || disk == Pamet) && muzePrimo(r, pr, v.Slot) {
		// bez disku/flashky: do slotu, který neběží, rovnou z počítače (primo.go)
		if v.Obnovit {
			return errors.New("obnova nastavení po nahrání potřebuje disk nebo USB flashku se zálohou – vlož flashku, nebo nahraj image bez obnovy")
		}
		if err := flashPrimo(r, v, p); err != nil || v.Nanecisto {
			return err
		}
		box.Prikaz("rm -f /media/*/images/config/settings /media/*/images/config/plugins /media/*/images/config/noplugins")
		if v.Restart {
			if err := prepniSlot(v.Slot); err != nil {
				return err
			}
			p.Zapis("Přijímač se restartuje do nového image. Spojení se teď přeruší – po naběhnutí se připoj znovu (nový image může mít jiné heslo nebo jen telnet).")
		} else {
			p.Zapis("Do nového image přepneš v přijímači v menu multibootu (nebo tady tlačítkem Spustit u slotu).")
		}
		return nil
	}
	if disk == "" {
		return fmt.Errorf("V přijímači není kam image rozbalit (potřeba %d MB, v paměti volno %d MB). Vlož do přijímače USB flashku s aspoň %d MB volného místa a zkus to znovu.", potreba, pr.RamMB, potreba)
	}
	if disk == Pamet {
		if v.Obnovit {
			return errors.New("obnova nastavení po nahrání potřebuje disk nebo USB flashku se zálohou – vlož flashku, zálohuj nastavení a zkus to znovu (nebo nahraj image bez obnovy)")
		}
		p.Zapis(fmt.Sprintf("Disk ani USB není – image rozbalím do paměti přijímače (%s, volno %d MB).", Pamet, pr.RamMB))
	}
	if !pr.Ofgwrite {
		p.Krok("Instaluji ofgwrite…", 2)
		if o, err := box.Prikaz(box.CekejNaOpkg + "opkg update >/dev/null 2>&1; opkg install ofgwrite 2>&1"); err != nil {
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
			if err := prepniSlot(v.Slot); err != nil {
				return err
			}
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
	if s, _ := filepath.Glob(filepath.Join(os.TempDir(), "e2studio-zaloha-*")); len(s) > 0 {
		for _, f := range s {
			os.Remove(f)
		}
	}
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
	case box.Nahrava():
		return errors.New("přijímač právě nahrává, restartuj až po skončení nahrávání")
	}
	return prepniSlot(n)
}

// prepniSlot: /boot/STARTUP = STARTUP_<n>, ověřit, teprve pak restart (28. 11.: dřív běžel celý řetězec i s „echo OK“
// na pozadí → prázdná odpověď, „přepnutí slotu se nepovedlo“ a přijímač se nerestartoval)
func prepniSlot(n int) error {
	o, _ := box.Prikaz("rw=1\n" + box.BootNajdi + fmt.Sprintf(`f=$B/STARTUP_%d; [ -f $f ] || { echo CHYBI; `+box.BootKonec+` exit 0; }
grep -q " $B " /proc/mounts && mount -o remount,rw $B 2>/dev/null
cp $f $B/STARTUP 2>&1 && sync && cmp -s $f $B/STARTUP && echo E2S_OK
`, n) + box.BootKonec)
	switch {
	case strings.Contains(o, "CHYBI"):
		return fmt.Errorf("přijímač nemá /boot/STARTUP_%d", n)
	case !strings.Contains(o, "E2S_OK"):
		return errors.New("přepnutí slotu se nepovedlo – /boot/STARTUP nejde přepsat: " + box.Zkrat(o))
	}
	box.Prikaz("(sleep 2; reboot) >/dev/null 2>&1 </dev/null &")
	return nil
}
