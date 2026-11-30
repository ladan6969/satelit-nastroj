// Package disky: správa disků přijímače (29. 11. 2026, uživatel: „e2 – disk mount umount – format atd“).
// Přehled disků a oddílů, připojení / odpojení, trvalé připojení po startu (/etc/fstab podle UUID), formátování
// (ext4, FAT32, exFAT – celý disk s novou tabulkou oddílů, nebo jen oddíl), kontrola souborového systému a stav SMART.
//
// Bezpečnost: disk, ze kterého přijímač startuje (root z /proc/cmdline, /boot, oddíly kernel*/rootfs*/startup/…,
// aktivní swap, vnitřní eMMC), program jen ukáže – žádnou akci na něm nedovolí. Každá akce si stav zjistí znovu
// a zařízení bere jen ze zjištěného seznamu (nikdy cestu z okna napřímo).
package disky

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"satelit-nastroj/box"
	"satelit-nastroj/prubeh"
)

var Uloha = &prubeh.Prubeh{}

type Oddil struct {
	Dev      string   `json:"dev"` // /dev/sda1 (u disku bez tabulky oddílů /dev/sdb)
	Bajty    int64    `json:"bajty"`
	Typ      string   `json:"typ"` // ext4, vfat, exfat, ntfs, swap… ("" = neznámý / prázdný)
	Stitek   string   `json:"stitek"`
	UUID     string   `json:"uuid"`
	Pripojen []string `json:"pripojen"` // přípojné body
	VolnoKB  int64    `json:"volnoKB"`
	CelkemKB int64    `json:"celkemKB"`
	Fstab    string   `json:"fstab"` // kam se připojí po startu (podle /etc/fstab), "" = automaticky / nikam
	System   bool     `json:"system"`
}

type Disk struct {
	Jmeno   string  `json:"jmeno"` // sda
	Popis   string  `json:"popis"` // výrobce a model
	Bajty   int64   `json:"bajty"`
	USB     bool    `json:"usb"`
	SD      bool    `json:"sd"`
	Rotacni bool    `json:"rotacni"`
	System  bool    `json:"system"`
	Duvod   string  `json:"duvod,omitempty"` // proč je systémový
	Oddily  []Oddil `json:"oddily"`
}

type Stav struct {
	Disky []Disk `json:"disky"`
}

var (
	reJmeno = regexp.MustCompile(`^(sd[a-z]+|mmcblk[0-9]+|nvme[0-9]+n[0-9]+|loop[0-9]+)$`)
	reBlkid = regexp.MustCompile(`([A-Z_]+)="([^"]*)"`)
	reKam   = regexp.MustCompile(`^/media/[A-Za-z0-9_-]{1,32}$`)
	// oddíly, ze kterých přijímač startuje nebo které image používá (stejný seznam jako openATV mount.sh + boot/rescue/splash)
	reSysStitek = regexp.MustCompile(`^(kernel[0-9]*|linuxkernel[0-9]*|rootfs[0-9]*|linuxrootfs[0-9]*|startup|userdata|dreambox-rootfs|boot|rescue|splash|swap|recovery|misc|bootoptions)$`)
)

// testy: SAT_DISKY_LOOP=1 ukáže i zařízení loop (zkušební obraz disku)
func skript() string {
	loop := ""
	if os.Getenv("SAT_DISKY_LOOP") != "" {
		loop = "1"
	}
	return `LOOP=` + loop + `
for d in /sys/block/*; do n=${d##*/}
  case $n in mtdblock*|ram*|zram*|*boot0|*boot1|sr*|md*|dm-*) continue;; loop*) [ -n "$LOOP" ] && [ "$(cat $d/size)" -gt 0 ] || continue;; esac
  echo "D|$n|$(cat $d/size)|$(cat $d/removable 2>/dev/null)|$(cat $d/device/vendor 2>/dev/null | tr -s ' ')|$(cat $d/device/model 2>/dev/null | tr -s ' ')|$(readlink -f $d)|$(cat $d/queue/rotational 2>/dev/null)"
  for p in $d/$n*; do [ -e $p/partition ] && echo "P|$n|${p##*/}|$(cat $p/size)"; done
done
blkid 2>/dev/null | sed 's/^/B|/'
sed 's/^/M|/' /proc/mounts
df -kP 2>/dev/null | sed 's/^/S|/'
grep -v '^[[:space:]]*#' /etc/fstab 2>/dev/null | sed 's/^/F|/'
tail -n +2 /proc/swaps 2>/dev/null | sed 's/^/W|/'
echo "C|$(cat /proc/cmdline)"`
}

func cislo(s string) int64 { n, _ := strconv.ParseInt(strings.TrimSpace(s), 10, 64); return n }

// Zjisti vrátí aktuální disky přijímače.
func Zjisti() (*Stav, error) {
	o, err := box.Prikaz(skript())
	if err != nil && !strings.Contains(o, "D|") && !strings.Contains(o, "C|") {
		return nil, fmt.Errorf("disky nejde zjistit: %v", err)
	}
	return rozeber(o), nil
}

func oddilDev(_, cast string) string { return "/dev/" + cast }

// rozeber: výstup skriptu → disky (samostatně kvůli testům)
func rozeber(o string) *Stav {
	type blk struct{ typ, stitek, uuid, partlabel, partuuid string }
	bl := map[string]blk{}
	mounty := map[string][]string{}
	df := map[string][2]int64{}
	var fstab [][]string
	swap := map[string]bool{}
	cmdline := ""
	var disky []*Disk
	podle := map[string]*Disk{}
	for _, r := range strings.Split(o, "\n") {
		r = strings.TrimRight(r, "\r")
		if len(r) < 2 || r[1] != '|' {
			continue
		}
		t := r[2:]
		switch r[0] {
		case 'D':
			f := strings.Split(t, "|")
			if len(f) < 7 || !reJmeno.MatchString(f[0]) {
				continue
			}
			popis := strings.TrimSpace(strings.TrimSpace(f[3]) + " " + strings.TrimSpace(f[4]))
			d := &Disk{Jmeno: f[0], Popis: popis, Bajty: cislo(f[1]) * 512, USB: strings.Contains(f[5], "/usb"),
				SD: strings.HasPrefix(f[0], "mmcblk"), Rotacni: strings.TrimSpace(f[6]) == "1"}
			disky = append(disky, d)
			podle[d.Jmeno] = d
		case 'P':
			f := strings.Split(t, "|")
			if len(f) < 3 {
				continue
			}
			if d := podle[f[0]]; d != nil {
				d.Oddily = append(d.Oddily, Oddil{Dev: oddilDev(f[0], f[1]), Bajty: cislo(f[2]) * 512})
			}
		case 'B':
			i := strings.Index(t, ":")
			if i < 0 {
				continue
			}
			b := blk{}
			for _, m := range reBlkid.FindAllStringSubmatch(t[i:], -1) {
				switch m[1] {
				case "TYPE":
					b.typ = m[2]
				case "LABEL":
					b.stitek = m[2]
				case "UUID":
					b.uuid = m[2]
				case "PARTLABEL":
					b.partlabel = m[2]
				case "PARTUUID":
					b.partuuid = m[2]
				}
			}
			bl[t[:i]] = b
		case 'M':
			f := strings.Fields(t)
			if len(f) >= 3 && strings.HasPrefix(f[0], "/dev/") {
				mounty[f[0]] = append(mounty[f[0]], odescapuj(f[1]))
			}
		case 'S':
			f := strings.Fields(t)
			if len(f) >= 6 && strings.HasPrefix(f[0], "/dev/") {
				df[odescapuj(f[5])] = [2]int64{cislo(f[1]), cislo(f[3])}
			}
		case 'F':
			if f := strings.Fields(t); len(f) >= 2 {
				fstab = append(fstab, f)
			}
		case 'W':
			if f := strings.Fields(t); len(f) >= 1 {
				swap[f[0]] = true
			}
		case 'C':
			cmdline = t
		}
	}
	// startovací oddíl z root=
	root := ""
	for _, a := range strings.Fields(cmdline) {
		if strings.HasPrefix(a, "root=") {
			root = strings.TrimPrefix(a, "root=")
		}
	}
	jeRoot := func(dev string, b blk) bool {
		switch {
		case root == "":
			return false
		case strings.HasPrefix(root, "/dev/"):
			return dev == root
		case strings.HasPrefix(root, "PARTUUID="):
			return b.partuuid != "" && strings.EqualFold(b.partuuid, strings.TrimPrefix(root, "PARTUUID="))
		case strings.HasPrefix(root, "UUID="):
			return b.uuid != "" && strings.EqualFold(b.uuid, strings.TrimPrefix(root, "UUID="))
		case strings.HasPrefix(root, "LABEL="):
			return b.stitek == strings.TrimPrefix(root, "LABEL=")
		}
		return false
	}
	pofstab := func(dev string, b blk) string {
		for _, f := range fstab {
			if f[0] == dev || (b.uuid != "" && strings.EqualFold(f[0], "UUID="+b.uuid)) || (b.stitek != "" && f[0] == "LABEL="+b.stitek) ||
				(b.partuuid != "" && strings.EqualFold(f[0], "PARTUUID="+b.partuuid)) {
				return f[1]
			}
		}
		return ""
	}
	for _, d := range disky {
		celek := "/dev/" + d.Jmeno
		if len(d.Oddily) == 0 { // disk bez tabulky oddílů (superfloppy) nebo prázdný
			d.Oddily = []Oddil{{Dev: celek, Bajty: d.Bajty}}
		}
		sort.Slice(d.Oddily, func(i, j int) bool { return poradi(d.Oddily[i].Dev) < poradi(d.Oddily[j].Dev) })
		for i := range d.Oddily {
			p := &d.Oddily[i]
			b := bl[p.Dev]
			p.Typ, p.Stitek, p.UUID = b.typ, b.stitek, b.uuid
			p.Pripojen = mounty[p.Dev]
			if p.Pripojen == nil {
				p.Pripojen = []string{}
			}
			for _, mp := range p.Pripojen {
				if s, ok := df[mp]; ok {
					p.CelkemKB, p.VolnoKB = s[0], s[1]
					break
				}
			}
			p.Fstab = pofstab(p.Dev, b)
			duvod := ""
			switch {
			case jeRoot(p.Dev, b):
				duvod = "startuje z něj systém"
			case reSysStitek.MatchString(strings.ToLower(b.partlabel)):
				duvod = "oddíl " + b.partlabel + " patří k systému"
			case swap[p.Dev]:
				duvod = "používá se jako swap"
			}
			for _, mp := range p.Pripojen {
				if mp == "/" || mp == "/boot" || strings.HasPrefix(mp, "/boot/") || mp == "/usr" || mp == "/var" {
					duvod = "je připojený jako " + mp
				}
			}
			if duvod != "" {
				p.System = true
				if !d.System {
					d.System, d.Duvod = true, p.Dev+" "+duvod
				}
			}
		}
		if d.Jmeno == "mmcblk0" && !d.USB && !d.System { // vnitřní eMMC většiny přijímačů – i bez rozpoznaných štítků
			d.System, d.Duvod = true, "vnitřní paměť přijímače"
		}
	}
	s := &Stav{Disky: []Disk{}}
	for _, d := range disky {
		s.Disky = append(s.Disky, *d)
	}
	return s
}

// poradi: sda2 < sda10
func poradi(dev string) string {
	i := len(dev)
	for i > 0 && dev[i-1] >= '0' && dev[i-1] <= '9' {
		i--
	}
	return fmt.Sprintf("%s%08s", dev[:i], dev[i:])
}

// /proc/mounts kóduje mezery jako \040
func odescapuj(s string) string {
	return strings.NewReplacer(`\040`, " ", `\011`, "\t", `\012`, "\n", `\134`, `\`).Replace(s)
}

// ── hledání v aktuálním stavu ────────────────────────────────────────────

func najdiOddil(dev string) (*Disk, *Oddil, error) {
	s, err := Zjisti()
	if err != nil {
		return nil, nil, err
	}
	for i := range s.Disky {
		for j := range s.Disky[i].Oddily {
			if s.Disky[i].Oddily[j].Dev == dev {
				d := &s.Disky[i]
				return d, &d.Oddily[j], nil
			}
		}
	}
	return nil, nil, errors.New(dev + " v přijímači není (odpojený disk?) – načti disky znovu")
}

func najdiDisk(jmeno string) (*Disk, error) {
	s, err := Zjisti()
	if err != nil {
		return nil, err
	}
	for i := range s.Disky {
		if s.Disky[i].Jmeno == jmeno {
			return &s.Disky[i], nil
		}
	}
	return nil, errors.New(jmeno + " v přijímači není (odpojený disk?) – načti disky znovu")
}

func chranSystem(d *Disk, o *Oddil) error {
	if d.System || (o != nil && o.System) {
		return errors.New("systémový disk přijímače (" + d.Duvod + ") – tady ho program měnit nedovolí")
	}
	return nil
}

// q: bezpečné uvozovky pro shell
func q(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// ── připojení a odpojení ─────────────────────────────────────────────────

func kontrolaKam(kam string, dev string) error {
	if !reKam.MatchString(kam) {
		return errors.New("přípojný bod musí být /media/<jméno> (písmena, číslice, _ a -)")
	}
	s, err := Zjisti()
	if err != nil {
		return err
	}
	for _, d := range s.Disky {
		for _, o := range d.Oddily {
			for _, mp := range o.Pripojen {
				if mp == kam && o.Dev != dev {
					return fmt.Errorf("na %s je už připojený %s – nejdřív ho odpoj", kam, o.Dev)
				}
			}
		}
	}
	return nil
}

// Pripoj připojí oddíl na kam; natrvalo = zapsat do /etc/fstab (připojí se tak i po startu).
func Pripoj(dev, kam string, natrvalo bool) (string, error) {
	d, o, err := najdiOddil(dev)
	if err != nil {
		return "", err
	}
	if err := chranSystem(d, o); err != nil {
		return "", err
	}
	if o.Typ == "" || o.Typ == "swap" {
		return "", errors.New(dev + " nemá souborový systém, který jde připojit – nejdřív ho naformátuj")
	}
	if err := kontrolaKam(kam, dev); err != nil {
		return "", err
	}
	uz := false
	for _, mp := range o.Pripojen {
		uz = uz || mp == kam
	}
	if !uz {
		if out, err := box.Prikaz("mkdir -p " + q(kam) + " && mount " + q(dev) + " " + q(kam) + " 2>&1 && echo E2S_OK"); !strings.Contains(out, "E2S_OK") {
			return "", fmt.Errorf("%s nejde připojit: %s", dev, strings.TrimSpace(out+" "+chybaText(err)))
		}
	}
	if kam == "/media/hdd" { // Enigma nahrává do /media/hdd/movie
		box.Prikaz("mkdir -p /media/hdd/movie")
	}
	if natrvalo {
		if err := zapisFstab(o, kam); err != nil {
			return "", err
		}
		return dev + " je připojený na " + kam + " a připojí se tam i po startu.", nil
	}
	return dev + " je připojený na " + kam + ".", nil
}

func chybaText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// Odpoj odpojí oddíl (všechna jeho přípojná místa). sGUI: když ho něco používá, na chvíli zastavit Enigmu.
func Odpoj(dev string, sGUI bool) (string, error) {
	d, o, err := najdiOddil(dev)
	if err != nil {
		return "", err
	}
	if err := chranSystem(d, o); err != nil {
		return "", err
	}
	if len(o.Pripojen) == 0 {
		return dev + " není připojený.", nil
	}
	odp, zpet := "sync", "true"
	for _, mp := range o.Pripojen {
		odp += "; umount " + q(mp) + " 2>&1 || r=1"
		zpet += "; grep -q ' " + mp + " ' /proc/mounts || mount " + q(dev) + " " + q(mp) + " 2>/dev/null"
	}
	if !sGUI {
		out, _ := box.Prikaz("r=0; " + odp + "; [ $r = 0 ] && echo E2S_OK")
		if strings.Contains(out, "E2S_OK") {
			return dev + " je odpojený.", nil
		}
		box.Prikaz(zpet)
		if strings.Contains(strings.ToLower(out), "busy") {
			return "", &ErrPouziva{Dev: dev, Kdo: kdoPouziva(o.Pripojen)}
		}
		return "", fmt.Errorf("%s nejde odpojit: %s", dev, strings.TrimSpace(out))
	}
	out, _ := box.Prikaz(box.ZastavGUI + "\nr=0; " + odp + "; init 3; [ $r = 0 ] && echo E2S_OK")
	if strings.Contains(out, "E2S_GUI_BEZI") {
		return "", errors.New("GUI přijímače se nezastavilo – disk zůstal připojený")
	}
	if !strings.Contains(out, "E2S_OK") {
		box.Prikaz(zpet)
		return "", fmt.Errorf("%s nejde odpojit ani se zastaveným GUI: %s", dev, strings.TrimSpace(out))
	}
	return dev + " je odpojený (GUI se restartovalo).", nil
}

// ErrPouziva: disk něco používá – okno nabídne odpojení se zastaveným GUI.
type ErrPouziva struct{ Dev, Kdo string }

func (e *ErrPouziva) Error() string {
	t := e.Dev + " se právě používá"
	if e.Kdo != "" {
		t += " (" + e.Kdo + ")"
	}
	return t + "."
}

func kdoPouziva(mp []string) string {
	c := ""
	for _, m := range mp {
		c += " " + q(m)
	}
	out, _ := box.Prikaz("for m in" + c + `; do fuser -m "$m" 2>/dev/null; done | tr ' ' '\n' | grep -E '^[0-9]+' | sed 's/[^0-9]//g' | sort -u | while read p; do cat /proc/$p/comm 2>/dev/null; done | sort -u | head -n 5 | tr '\n' ' '`)
	return strings.TrimSpace(out)
}

// ── /etc/fstab ───────────────────────────────────────────────────────────

// zapisFstab: řádek UUID=… kam auto defaults 0 0; odstraní staré řádky téhož oddílu a jiné datové disky na stejném místě.
func zapisFstab(o *Oddil, kam string) error {
	if o.UUID == "" {
		return errors.New(o.Dev + " nemá UUID – trvalé připojení nejde zapsat")
	}
	novy := "UUID=" + o.UUID + "\t" + kam + "\tauto\tdefaults,nofail\t0  0"
	return upravFstab(o, kam, novy)
}

// ZrusTrvale odebere oddíl z /etc/fstab (připojení teď zůstane, po startu ho připojí automatika image).
func ZrusTrvale(dev string) (string, error) {
	d, o, err := najdiOddil(dev)
	if err != nil {
		return "", err
	}
	if err := chranSystem(d, o); err != nil {
		return "", err
	}
	if o.Fstab == "" {
		return dev + " v /etc/fstab není.", nil
	}
	if err := upravFstab(o, "", ""); err != nil {
		return "", err
	}
	return dev + " už se po startu nepřipojuje napevno (automatika image ho připojí podle sebe).", nil
}

func upravFstab(o *Oddil, kam, novy string) error {
	puv, err := box.Prikaz("cat /etc/fstab")
	if err != nil && puv == "" {
		return fmt.Errorf("/etc/fstab nejde přečíst: %v", err)
	}
	var out []string
	for _, r := range strings.Split(strings.TrimRight(puv, "\n"), "\n") {
		f := strings.Fields(r)
		if len(f) >= 2 && !strings.HasPrefix(f[0], "#") {
			tenhle := f[0] == o.Dev || (o.UUID != "" && strings.EqualFold(f[0], "UUID="+o.UUID)) || (o.Stitek != "" && f[0] == "LABEL="+o.Stitek)
			datovy := strings.HasPrefix(f[0], "UUID=") || strings.HasPrefix(f[0], "LABEL=") || strings.HasPrefix(f[0], "/dev/sd")
			if tenhle || (kam != "" && f[1] == kam && datovy) {
				continue
			}
		}
		out = append(out, r)
	}
	if novy != "" {
		out = append(out, novy)
	}
	obsah := strings.Join(out, "\n") + "\n"
	_, err = box.PrikazVstup("[ -f /etc/fstab.pred-e2studio ] || cp -p /etc/fstab /etc/fstab.pred-e2studio; cat > /etc/fstab.e2s-novy && mv /etc/fstab.e2s-novy /etc/fstab && sync", strings.NewReader(obsah))
	if err != nil {
		return fmt.Errorf("/etc/fstab nejde zapsat: %v", err)
	}
	return nil
}

// ── formátování ──────────────────────────────────────────────────────────

type Format struct {
	Cil      string // disk (sda) = celý disk s novou tabulkou oddílů, nebo oddíl (/dev/sda1)
	FS       string // ext4 | vfat | exfat
	Stitek   string
	Kam      string // po naformátování připojit sem ("" = nepřipojovat)
	Natrvalo bool
	SGUI     bool // když se disk používá, na chvíli zastavit Enigmu
}

var reStitek = regexp.MustCompile(`^[A-Za-z0-9_ -]{0,16}$`)

// Formatuj spustí formátování na pozadí (Uloha).
func Formatuj(f Format) error {
	if f.FS != "ext4" && f.FS != "vfat" && f.FS != "exfat" {
		return errors.New("neznámý souborový systém")
	}
	if !reStitek.MatchString(f.Stitek) {
		return errors.New("štítek smí mít nejvýš 16 znaků (písmena bez diakritiky, číslice, mezera, _ a -)")
	}
	if f.FS == "vfat" && len(f.Stitek) > 11 {
		return errors.New("štítek FAT32 smí mít nejvýš 11 znaků")
	}
	if f.Kam != "" && !reKam.MatchString(f.Kam) {
		return errors.New("přípojný bod musí být /media/<jméno>")
	}
	var d *Disk
	var o *Oddil
	var err error
	if strings.HasPrefix(f.Cil, "/dev/") {
		d, o, err = najdiOddil(f.Cil)
	} else {
		d, err = najdiDisk(f.Cil)
	}
	if err != nil {
		return err
	}
	if err := chranSystem(d, o); err != nil {
		return err
	}
	if o != nil && o.Typ == "swap" {
		return errors.New(o.Dev + " je swap – ten program neformátuje")
	}
	if f.Kam != "" {
		if err := kontrolaKam(f.Kam, ""); err != nil {
			// místo může obsadit právě formátovaný disk – to nevadí, odpojí se
			ok := false
			for _, x := range d.Oddily {
				for _, mp := range x.Pripojen {
					if mp == f.Kam {
						ok = true
					}
				}
			}
			if !ok {
				return err
			}
		}
	}
	if !Uloha.Zacni() {
		return errors.New("jiná úprava disku ještě běží")
	}
	go func() { Uloha.Konec(formatuj(f, d, o)) }()
	return nil
}

var reCisloNaKonci = regexp.MustCompile(`[0-9]$`)

func prvniOddil(disk string) string {
	if reCisloNaKonci.MatchString(disk) {
		return "/dev/" + disk + "p1" // mmcblk0p1, loop0p1, nvme0n1p1
	}
	return "/dev/" + disk + "1"
}

func formatuj(f Format, d *Disk, o *Oddil) error {
	u := Uloha
	cil := f.Cil
	var oddily []string
	if o != nil {
		oddily = []string{o.Dev}
	} else {
		for _, x := range d.Oddily {
			oddily = append(oddily, x.Dev)
		}
		cil = "/dev/" + d.Jmeno
	}
	// 0) nástroje (NASTROJE_V1: OpenPLi nemá sfdisk, mkfs.vfat, mkfs.exfat)
	u.Krok("Kontroluji nástroje v přijímači…", 2)
	potreba := []box.Nastroj{map[string]box.Nastroj{"ext4": box.MkfsExt4, "vfat": box.MkfsVfat, "exfat": box.MkfsExfat}[f.FS]}
	if o == nil {
		potreba = append(potreba, box.Sfdisk)
	}
	if err := box.Zajisti(u.Zapis, potreba...); err != nil {
		return err
	}
	// 1) odpojit
	u.Krok("Odpojuji "+cil+"…", 5)
	odp, zpet := "sync; r=0", "true"
	var mp []string
	for _, x := range d.Oddily {
		for _, p := range oddily {
			if x.Dev == p {
				for _, m := range x.Pripojen {
					odp += "; umount " + q(m) + " 2>&1 || r=1"
					zpet += "; grep -q ' " + m + " ' /proc/mounts || mount " + q(x.Dev) + " " + q(m) + " 2>/dev/null"
					mp = append(mp, m)
				}
			}
		}
	}
	gui := false
	out, _ := box.Prikaz(odp + "; [ $r = 0 ] && echo E2S_OK")
	if !strings.Contains(out, "E2S_OK") {
		if !f.SGUI {
			box.Prikaz(zpet)
			return &ErrPouziva{Dev: cil, Kdo: kdoPouziva(mp)}
		}
		u.Krok("Disk se používá – zastavuji GUI…", 8)
		out, _ = box.Prikaz(box.ZastavGUI + "\n" + odp + "; [ $r = 0 ] && echo E2S_OK")
		gui = true
		if strings.Contains(out, "E2S_GUI_BEZI") {
			return errors.New("GUI přijímače se nezastavilo – nic se nezměnilo")
		}
		if !strings.Contains(out, "E2S_OK") {
			box.Prikaz(zpet + "; init 3")
			return fmt.Errorf("%s nejde odpojit: %s", cil, strings.TrimSpace(out))
		}
	}
	if gui {
		defer box.Prikaz("init 3")
	}
	// 2) celý disk: nová tabulka oddílů s jedním oddílem
	dev := cil
	if o == nil {
		u.Krok("Vytvářím novou tabulkou oddílů…", 15)
		stitek, typ := "dos", map[string]string{"ext4": "83", "vfat": "c", "exfat": "7"}[f.FS]
		if d.Bajty > 2<<40 { // nad 2 TB jen GPT
			stitek, typ = "gpt", map[string]string{"ext4": "L", "vfat": "EBD0A0A2-B9E5-4433-87C0-68B6B72699C7", "exfat": "EBD0A0A2-B9E5-4433-87C0-68B6B72699C7"}[f.FS]
		}
		dev = prvniOddil(d.Jmeno)
		out, _ := box.Prikaz(`echo 'type=` + typ + `' | sfdisk -q --wipe always --wipe-partitions always --label ` + stitek + ` ` + cil + ` 2>&1; s=$?
blockdev --rereadpt ` + cil + ` 2>/dev/null; partprobe ` + cil + ` 2>/dev/null
i=0; while [ ! -b ` + dev + ` ] && [ $i -lt 20 ]; do sleep 1; i=$((i+1)); done
[ $s = 0 ] && [ -b ` + dev + ` ] && echo E2S_OK`)
		if !strings.Contains(out, "E2S_OK") {
			return fmt.Errorf("tabulka oddílů se nepovedla: %s", strings.TrimSpace(out))
		}
	}
	// automatika image (udev mount.sh) může nový oddíl hned připojit – před formátováním odpojit
	odpojNovy := `sleep 2; i=0; while grep -q "^` + dev + ` " /proc/mounts && [ $i -lt 10 ]; do for m in $(grep "^` + dev + ` " /proc/mounts | cut -d' ' -f2); do umount "$m" 2>/dev/null; done; sleep 1; i=$((i+1)); done; `
	// 3) souborový systém
	u.Krok("Formátuji "+dev+" na "+map[string]string{"ext4": "ext4", "vfat": "FAT32", "exfat": "exFAT"}[f.FS]+"…", 30)
	var mkfs string
	switch f.FS {
	case "ext4":
		mkfs = "mkfs.ext4 -F -q -m 0 " // bez rezervy pro root – na datovém disku zbytečná
		if f.Stitek != "" {
			mkfs += "-L " + q(f.Stitek) + " "
		}
	case "vfat":
		mkfs = "mkfs.vfat -F 32 "
		if f.Stitek != "" {
			mkfs += "-n " + q(strings.ToUpper(f.Stitek)) + " "
		}
	case "exfat":
		mkfs = "$(command -v mkfs.exfat || command -v mkexfatfs) "
		if f.Stitek != "" {
			mkfs += "-n " + q(f.Stitek) + " "
		}
	}
	out, _ = box.Prikaz(odpojNovy + mkfs + dev + " 2>&1 && echo E2S_OK")
	if !strings.Contains(out, "E2S_OK") {
		return fmt.Errorf("formátování se nepovedlo: %s", strings.TrimSpace(zkrat(out)))
	}
	u.Zapis(dev + " naformátovaný na " + map[string]string{"ext4": "ext4", "vfat": "FAT32", "exfat": "exFAT"}[f.FS] + ".")
	// staré řádky /etc/fstab přeformátovaných oddílů (jejich UUID už neexistuje)
	for i := range d.Oddily {
		x := d.Oddily[i]
		if x.Fstab != "" && (o == nil || x.Dev == o.Dev) {
			if err := upravFstab(&x, "", ""); err != nil {
				u.Zapis("Starý záznam v /etc/fstab nejde odstranit: " + err.Error())
			}
		}
	}
	// 4) připojit
	if f.Kam == "" {
		box.Prikaz(odpojNovy + "true")
		return nil
	}
	u.Krok("Připojuji na "+f.Kam+"…", 85)
	box.Prikaz(odpojNovy + "true")
	t, err := Pripoj(dev, f.Kam, f.Natrvalo)
	if err != nil {
		return fmt.Errorf("naformátováno, ale %v", err)
	}
	u.Zapis(t)
	return nil
}

func zkrat(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 400 {
		s = "…" + s[len(s)-400:]
	}
	return s
}

// ── kontrola souborového systému ─────────────────────────────────────────

// Kontroluj odpojí oddíl, zkontroluje a opraví souborový systém a připojí ho zpět, kde byl.
func Kontroluj(dev string, sGUI bool) error {
	d, o, err := najdiOddil(dev)
	if err != nil {
		return err
	}
	if err := chranSystem(d, o); err != nil {
		return err
	}
	var prog string
	switch o.Typ {
	case "ext2", "ext3", "ext4":
		prog = "e2fsck -f -y"
	case "vfat":
		prog = "fsck.vfat -a -w"
	case "exfat":
		prog = "$(command -v fsck.exfat || command -v exfatfsck)"
	default:
		return errors.New("kontrolu umí program jen u ext4, FAT32 a exFAT")
	}
	if !Uloha.Zacni() {
		return errors.New("jiná úprava disku ještě běží")
	}
	nastroj := map[string]box.Nastroj{"vfat": box.FsckVfat, "exfat": box.FsckExfat}[o.Typ]
	if nastroj.Prikaz == "" {
		nastroj = box.E2fsck
	}
	go func() {
		if err := box.Zajisti(Uloha.Zapis, nastroj); err != nil { // NASTROJE_V1
			Uloha.Konec(err)
			return
		}
		Uloha.Konec(kontroluj(o, prog, sGUI))
	}()
	return nil
}

func kontroluj(o *Oddil, prog string, sGUI bool) error {
	u := Uloha
	u.Krok("Odpojuji "+o.Dev+"…", 5)
	odp, zpet := "sync; r=0", "true"
	for _, mp := range o.Pripojen {
		odp += "; umount " + q(mp) + " 2>&1 || r=1"
		zpet += "; grep -q ' " + mp + " ' /proc/mounts || mount " + q(o.Dev) + " " + q(mp) + " 2>&1"
	}
	gui := false
	out, _ := box.Prikaz(odp + "; [ $r = 0 ] && echo E2S_OK")
	if !strings.Contains(out, "E2S_OK") {
		if !sGUI {
			box.Prikaz(zpet)
			return &ErrPouziva{Dev: o.Dev, Kdo: kdoPouziva(o.Pripojen)}
		}
		u.Krok("Disk se používá – zastavuji GUI…", 8)
		out, _ = box.Prikaz(box.ZastavGUI + "\n" + odp + "; [ $r = 0 ] && echo E2S_OK")
		gui = true
		if strings.Contains(out, "E2S_GUI_BEZI") {
			return errors.New("GUI přijímače se nezastavilo – nic se nezměnilo")
		}
		if !strings.Contains(out, "E2S_OK") {
			box.Prikaz(zpet + "; init 3")
			return fmt.Errorf("%s nejde odpojit: %s", o.Dev, strings.TrimSpace(out))
		}
	}
	u.Krok("Kontroluji "+o.Dev+" (u velkého disku i několik minut)…", 20)
	out, _ = box.Prikaz(prog + " " + o.Dev + " 2>&1; echo E2S_KOD=$?")
	kod := -1
	if i := strings.LastIndex(out, "E2S_KOD="); i >= 0 {
		kod = int(cislo(out[i+8:]))
		out = out[:i]
	}
	u.Krok("Připojuji zpět…", 90)
	box.Prikaz(zpet)
	if gui {
		box.Prikaz("init 3")
	}
	switch {
	case kod == 0:
		u.Zapis(o.Dev + ": bez chyb.")
	case kod == 1 || kod == 2:
		u.Zapis(o.Dev + ": chyby byly nalezeny a opraveny.")
	default:
		return fmt.Errorf("kontrola %s skončila s chybami, které se nepodařilo opravit (kód %d): %s", o.Dev, kod, zkrat(out))
	}
	return nil
}

// ── SMART ────────────────────────────────────────────────────────────────

// Smart: stručný stav disku (zdraví, teplota, hodiny provozu, vadné sektory).
func Smart(jmeno string) (map[string]string, error) {
	d, err := najdiDisk(jmeno)
	if err != nil {
		return nil, err
	}
	if err := box.Zajisti(nil, box.Smartctl); err != nil { // NASTROJE_V1: OpenPLi smartctl nemá
		return nil, err
	}
	out, _ := box.Prikaz("smartctl -H -A /dev/" + d.Jmeno + " 2>&1; smartctl -H -A -d sat /dev/" + d.Jmeno + " 2>/dev/null | sed 's/^/SAT|/'")
	return rozeberSmart(out), nil
}

func rozeberSmart(out string) map[string]string {
	v := map[string]string{}
	for _, r := range strings.Split(out, "\n") {
		r = strings.TrimPrefix(r, "SAT|")
		if i := strings.Index(r, "overall-health self-assessment test result:"); i >= 0 && v["zdravi"] == "" {
			v["zdravi"] = strings.TrimSpace(r[i+len("overall-health self-assessment test result:"):])
		}
		if i := strings.Index(r, "SMART Health Status:"); i >= 0 && v["zdravi"] == "" {
			v["zdravi"] = strings.TrimSpace(r[i+len("SMART Health Status:"):])
		}
		f := strings.Fields(r)
		if len(f) >= 10 {
			syrove := f[9]
			switch f[1] {
			case "Temperature_Celsius", "Airflow_Temperature_Cel":
				if v["teplota"] == "" {
					v["teplota"] = syrove + " °C"
				}
			case "Power_On_Hours":
				v["hodiny"] = syrove
			case "Reallocated_Sector_Ct":
				v["realokovane"] = syrove
			case "Current_Pending_Sector":
				v["cekajici"] = syrove
			}
		}
	}
	if v["zdravi"] == "" {
		v["zdravi"] = "neznámé (disk nebo USB převodník SMART nepodporuje)"
	}
	return v
}
