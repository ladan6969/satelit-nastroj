package image

// Nahrání image do slotu, který neběží, přímo z počítače – bez disku/flashky (28. 11. 2026, uživatel: „flash do
// přijímače z pc potřebuje také flashku?“ → „ano“). Jako ofgwrite u neběžícího slotu, jen data neleží v přijímači:
// rootfs.tar.bz2 teče přes SSH do `bzip2 -dc | tar x` rovnou do slotu, kernel.bin přes `dd` na kernelový oddíl slotu.
// Slot s vlastním oddílem (rootfsN) se nejdřív naformátuje (mkfs.ext4 -F, stejně jako ofgwrite); slot v podsložce
// sdíleného oddílu (rootsubdir=linuxrootfsN) se neformátuje, smaže se jen obsah jeho podsložky. eMMC (mmcblk) a od
// 30. 11. 2026 i USB slot (kernel i rootfs na oddílech flashky, USB_SLOT_V2),
// běžící slot se tímto způsobem nikdy nepřepisuje (kontrola proti /proc/cmdline i proti kernelu běžícího slotu).

import (
	"archive/zip"
	"crypto/md5"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"

	"satelit-nastroj/box"
	"satelit-nastroj/prubeh"
)

var reMMC = regexp.MustCompile(`^/dev/mmcblk[0-9]+p[0-9]+$`)

// USB_SLOT_V2 (30. 11. 2026, viper4k Amiko HiSilicon: STARTUP_2 „boot usb0.sda1 'root=/dev/sda2 …'“, STARTUP_3 usb0.sda3 /
// sda4): kernel na samostatném oddílu flashky (zápis dd jako u eMMC), rootfs na dalším oddílu (mkfs.ext4 + rozbalení)
var reUSB = regexp.MustCompile(`^/dev/sd[a-z][0-9]+$`)
var reSubdir = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,40}$`)

type oddilySlotu struct{ kdev, rootdev, subdir string }

// SkriptOddilySlotu: z $f (STARTUP_N) vypíše k= kernelový oddíl, r= rootfs, s= podsložku (kernel=… nebo emmcflash0.kernelN)
const SkriptOddilySlotu = `k=$(grep -o 'kernel=/dev/[^ ]*' $f | head -n 1 | cut -d= -f2)
[ -z "$k" ] && u=$(grep -o 'usb0\.sd[a-z][0-9][0-9]*' $f | head -n 1 | cut -d. -f2) && [ -n "$u" ] && k=/dev/$u
[ -z "$k" ] && l=$(grep -o 'kernel[0-9][0-9]*' $f | head -n 1) && [ -n "$l" ] && k=$(readlink -f /dev/block/by-name/$l 2>/dev/null)
[ -z "$k" ] && [ -n "$l" ] && k=$(blkid 2>/dev/null | grep "PARTLABEL=\"$l\"" | head -n 1 | cut -d: -f1)
echo "k=$k"; echo "r=$(grep -o 'root=[^ ]*' $f | head -n 1 | cut -d= -f2-)"; echo "s=$(grep -o 'rootsubdir=[^ ]*' $f | head -n 1 | cut -d= -f2-)"
`

// slotOddily: kernel, rootfs a podsložka slotu podle /boot/STARTUP_<n> (kernel=… nebo emmcflash0.kernelN → by-name)
func slotOddily(n int) (oddilySlotu, error) {
	o, _ := box.Prikaz(box.BootNajdi + fmt.Sprintf(`f=$B/STARTUP_%d; [ -f $f ] || { echo CHYBI; `+box.BootKonec+` exit 0; }
`, n) + SkriptOddilySlotu + box.BootKonec)
	if strings.Contains(o, "CHYBI") {
		return oddilySlotu{}, errors.New("slot v přijímači není")
	}
	var x oddilySlotu
	for _, r := range strings.Split(o, "\n") {
		k, v, _ := strings.Cut(strings.TrimSpace(r), "=")
		switch k {
		case "k":
			x.kdev = strings.Trim(v, `'"`)
		case "r":
			x.rootdev = strings.Trim(v, `'"`)
		case "s":
			x.subdir = strings.Trim(v, `'"`)
		}
	}
	if reUSB.MatchString(x.kdev) && reUSB.MatchString(x.rootdev) && x.subdir == "" {
		return x, usbKontrola(n, x)
	}
	if !reMMC.MatchString(x.kdev) || !reMMC.MatchString(x.rootdev) || (x.subdir != "" && !reSubdir.MatchString(x.subdir)) {
		return x, fmt.Errorf("oddíly slotu %d nejsou na vnitřní paměti eMMC ani na USB flashce (%s, %s) – nahrání přímo z počítače tu nejde", n, x.kdev, x.rootdev)
	}
	return x, nil
}

// usbKontrola: flashka připojená, oddíly na stejném disku, oddíl kernelu bez souborového systému a malý (do 64 MB),
// rootfs aspoň 300 MB – jinak by dd/mkfs mohly zničit data na obyčejné flashce
func usbKontrola(n int, x oddilySlotu) error {
	o, _ := box.Prikaz(`for d in ` + x.kdev + ` ` + x.rootdev + `; do b=$(basename $d)
 if [ -b $d ]; then echo "$b|1|$(cat /sys/class/block/$b/size 2>/dev/null)|$(blkid $d 2>/dev/null | grep -o ' TYPE="[^"]*"' | cut -d'"' -f2)"; else echo "$b|0||"; fi; done`)
	info := map[string][]string{}
	for _, r := range strings.Split(strings.TrimSpace(o), "\n") {
		f := strings.Split(strings.TrimSpace(r), "|")
		if len(f) == 4 {
			info["/dev/"+f[0]] = f
		}
	}
	k, r := info[x.kdev], info[x.rootdev]
	if k == nil || r == nil || k[1] != "1" || r[1] != "1" {
		return fmt.Errorf("slot %d je na USB flashce (%s, %s), ale flashka s těmito oddíly není připojená", n, x.kdev, x.rootdev)
	}
	if strings.TrimRight(x.kdev, "0123456789") != strings.TrimRight(x.rootdev, "0123456789") {
		return fmt.Errorf("oddíly slotu %d nejsou na stejné flashce (%s, %s) – přerušeno", n, x.kdev, x.rootdev)
	}
	ks, _ := strconv.ParseInt(k[2], 10, 64)
	rs, _ := strconv.ParseInt(r[2], 10, 64)
	if k[3] != "" {
		return fmt.Errorf("oddíl pro kernel slotu %d (%s) má souborový systém %s – nevypadá jako multiboot flashka, nic se nezapíše (data na ní by se ztratila)", n, x.kdev, k[3])
	}
	if ks <= 0 || ks*512 > 64<<20 {
		return fmt.Errorf("oddíl pro kernel slotu %d (%s, %d MB) je moc velký – nevypadá jako multiboot flashka, nic se nezapíše", n, x.kdev, ks*512>>20)
	}
	if rs*512 < 300<<20 {
		return fmt.Errorf("oddíl pro systém slotu %d (%s, %d MB) je na image moc malý", n, x.rootdev, rs*512>>20)
	}
	return nil
}

// muzePrimo: jde image nahrát do slotu přímo z počítače (multiboot, slot neběží, ZIP v počítači, rootfs.tar.bz2)
func muzePrimo(r *Rozbor, pr *Prijimac, slot int) bool {
	if r != nil && (r.Zdroj != "pc" || !strings.HasSuffix(r.Rootfs, ".tar.bz2")) {
		return false
	}
	if !pr.Multi {
		return false
	}
	for _, s := range pr.Sloty {
		if s.Cislo == slot {
			return !s.Aktualni
		}
	}
	return false
}

// zipPolozka: otevřený soubor ze ZIPu v počítači
func zipPolozka(z *zip.ReadCloser, jm string) (*zip.File, error) {
	for _, f := range z.File {
		if f.Name == jm {
			return f, nil
		}
	}
	return nil, errors.New("v ZIPu chybí " + jm)
}

type citacPrimo struct {
	r        io.Reader
	n, cel   int64
	co       string
	od, do   int
	p        *prubeh.Prubeh
	posledni time.Time
}

func (c *citacPrimo) Read(b []byte) (int, error) {
	n, err := c.r.Read(b)
	c.n += int64(n)
	if time.Since(c.posledni) > time.Second {
		c.posledni = time.Now()
		pct := c.od
		if c.cel > 0 {
			pct = c.od + int(int64(c.do-c.od)*c.n/c.cel)
		}
		c.p.Krok(fmt.Sprintf("%s %d / %d MB", c.co, c.n>>20, c.cel>>20), pct)
	}
	return n, err
}

// cilSlotu: oddíly slotu, který NEběží (kontrola proti /proc/cmdline i kernelu běžícího slotu), a velikost jeho kernelového oddílu
func cilSlotu(slot int) (oddilySlotu, int64, error) {
	x, err := slotOddily(slot)
	if err != nil {
		return x, 0, err
	}
	o, _ := box.Prikaz(box.BootNajdi + `c=$(cat /proc/cmdline); echo "r=$(echo "$c" | grep -o 'root=[^ ]*' | head -n 1 | cut -d= -f2-)"; echo "s=$(echo "$c" | grep -o 'rootsubdir=[^ ]*' | head -n 1 | cut -d= -f2-)"
for f in $B/STARTUP_[0-9]*; do [ "$(cat $f)" = "$(cat $B/STARTUP 2>/dev/null)" ] && echo "n=${f##*_}"; done
v=$(blockdev --getsize64 ` + x.kdev + ` 2>/dev/null); [ -z "$v" ] && v=$(( $(cat /sys/class/block/$(basename ` + x.kdev + `)/size 2>/dev/null || echo 0) * 512 ))
echo "v=$v"
` + box.BootKonec)
	var bRoot, bSub, bSlot string
	var kOddil int64
	for _, l := range strings.Split(o, "\n") {
		k, val, _ := strings.Cut(strings.TrimSpace(l), "=")
		switch k {
		case "r":
			bRoot = val
		case "s":
			bSub = val
		case "n":
			bSlot = val
		case "v":
			kOddil, _ = strconv.ParseInt(val, 10, 64)
		}
	}
	if bRoot == "" || (x.rootdev == bRoot && x.subdir == bSub) || bSlot == strconv.Itoa(slot) {
		return x, 0, errors.New("slot " + strconv.Itoa(slot) + " je běžící systém – ten takhle měnit nejde")
	}
	if bs, err := slotOddily(mustAtoi(bSlot)); err == nil && bs.kdev == x.kdev {
		return x, 0, errors.New("kernel slotu je stejný jako kernel běžícího systému – přerušeno")
	}
	if x.subdir == "" && x.rootdev == bRoot {
		return x, 0, errors.New("slot sdílí oddíl s běžícím systémem bez podsložky – přerušeno")
	}
	return x, kOddil, nil
}

func flashPrimo(r *Rozbor, v Volby, p *prubeh.Prubeh) error {
	x, kOddil, err := cilSlotu(v.Slot)
	if err != nil {
		return err
	}
	z, err := zip.OpenReader(r.Zip)
	if err != nil {
		return errors.New("ZIP z počítače už není k dispozici, vyber ho znovu")
	}
	defer z.Close()
	kf, err := zipPolozka(z, strings.TrimPrefix(r.Slozka+"/"+r.Kernel, "/"))
	if err != nil {
		return err
	}
	rf, err := zipPolozka(z, strings.TrimPrefix(r.Slozka+"/"+r.Rootfs, "/"))
	if err != nil {
		return err
	}
	if kOddil > 0 && int64(kf.UncompressedSize64) > kOddil {
		return fmt.Errorf("kernel (%d MB) je větší než kernelový oddíl slotu (%d MB) – image asi není pro tento přijímač", kf.UncompressedSize64>>20, kOddil>>20)
	}
	cil := x.rootdev
	if x.subdir != "" {
		cil += " / " + x.subdir
	}
	plan := fmt.Sprintf("Slot %d: systém (%d MB) → %s%s, kernel (%d MB) → %s.", v.Slot, rf.UncompressedSize64>>20, cil,
		map[bool]string{true: " (smaže se obsah podsložky)", false: " (oddíl se naformátuje)"}[x.subdir != ""], kf.UncompressedSize64>>20, x.kdev)
	p.Zapis("Disk ani flashka nejsou potřeba – image se nahraje přímo z počítače do slotu, který neběží.")
	p.Zapis(plan)
	if v.Nanecisto {
		p.Zapis("Nanečisto: oddíly i velikosti sedí, nic se nezapsalo.")
		return nil
	}

	ip, heslo, ok := box.Udaje()
	if !ok {
		return errors.New("přijímač není připojený")
	}
	c := &spojeni{ip: ip, heslo: heslo}
	if err := c.obnov(); err != nil {
		return err
	}
	defer c.zavri()
	const M = "/tmp/e2s-flash-slot"
	T := M
	if x.subdir != "" {
		T = M + "/" + x.subdir
	}
	defer c.krok(`cd /; umount `+M+` 2>/dev/null; rmdir `+M+` 2>/dev/null; true`, nil)
	if x.subdir == "" {
		p.Krok(fmt.Sprintf("Formátuji slot %d (%s)…", v.Slot, x.rootdev), 3)
		if o, ok, err := c.krok(`grep -q "^`+x.rootdev+` " /proc/mounts && umount `+x.rootdev+`; mkfs.ext4 -F `+x.rootdev+` >/dev/null && mkdir -p `+M+` && mount -t ext4 `+x.rootdev+` `+M, nil); !ok {
			return fmt.Errorf("slot nejde naformátovat a připojit: %s %v", box.Zkrat(o), err)
		}
	} else {
		p.Krok(fmt.Sprintf("Mažu starý obsah slotu %d (%s)…", v.Slot, x.subdir), 3)
		if o, ok, err := c.krok(`mkdir -p `+M+` && t=$(blkid "`+x.rootdev+`" | grep -o ' TYPE="[^"]*"' | cut -d'"' -f2) && mount ${t:+-t $t} `+x.rootdev+` `+M+` && rm -rf "`+T+`" && mkdir -p "`+T+`"`, nil); !ok {
			return fmt.Errorf("slot nejde připojit a vyprázdnit: %s %v", box.Zkrat(o), err)
		}
	}

	rr, err := rf.Open()
	if err != nil {
		return err
	}
	o, ok2, err := c.krok(`cd "`+T+`" && { if command -v bzip2 >/dev/null; then bzip2 -dc; else bzcat; fi; } | tar xf - && sync`, &citacPrimo{r: rr, cel: int64(rf.UncompressedSize64), co: "Nahrávám systém přímo do slotu…", od: 5, do: 92, p: p})
	rr.Close()
	if !ok2 {
		return fmt.Errorf("rozbalení systému do slotu selhalo (slot je teď prázdný, přijímač běží dál): %s %v", box.Zkrat(o), err)
	}
	if o, ok, err := c.krok(`[ -f "`+T+`/etc/image-version" ] || [ -x "`+T+`/usr/bin/enigma2" ]`, nil); !ok {
		return fmt.Errorf("v nahraném systému chybí Enigma2 – kernel jsem nezapsal (%s %v)", box.Zkrat(o), err)
	}
	p.Zapis(fmt.Sprintf("Systém je ve slotu %d.", v.Slot))

	kr, err := kf.Open()
	if err != nil {
		return err
	}
	p.Krok("Zapisuji kernel…", 94)
	o, ok3, err := c.krok(`dd of=`+x.kdev+` bs=1M && sync`, &citacPrimo{r: kr, cel: int64(kf.UncompressedSize64), co: "Zapisuji kernel…", od: 94, do: 97, p: p})
	kr.Close()
	if !ok3 {
		return fmt.Errorf("zápis kernelu selhal: %s %v", box.Zkrat(o), err)
	}
	// kontrola: md5 zapsaného kernelu = md5 kernelu ze ZIPu (dd by po přerušeném přenosu zapsal jen část)
	kr2, err := kf.Open()
	if err != nil {
		return err
	}
	h := md5.New()
	io.Copy(h, kr2)
	kr2.Close()
	// přesně N bajtů z oddílu (busybox v OpenPLi nemá head -c): celé 512B bloky + zbytek po bajtech
	n := kf.UncompressedSize64
	o, _, err = c.krok(fmt.Sprintf(`{ dd bs=512 count=%d 2>/dev/null; dd bs=1 count=%d 2>/dev/null; } < %s | md5sum`, n/512, n%512, x.kdev), nil)
	if !strings.Contains(o, hex.EncodeToString(h.Sum(nil))) {
		return fmt.Errorf("zapsaný kernel nesedí se ZIPem (%s %v) – slot nepoužívej a nahraj image znovu", box.Zkrat(o), err)
	}
	p.Zapis(fmt.Sprintf("Kernel zapsán na %s a ověřen. Image je ve slotu %d.", x.kdev, v.Slot))
	return nil
}

func mustAtoi(s string) int { n, _ := strconv.Atoi(strings.TrimSpace(s)); return n }

// spojeni: vlastní SSH spojení pro nahrávání s obnovou – výsledek každého kroku se zapíše do souboru v přijímači,
// takže když se výstup ztratí (spojení spadne po skončení příkazu), přečte se po novém připojení (zjištěno 28. 11.:
// rozbalení proběhlo, ale „E2S_OK“ nedorazilo)
type spojeni struct {
	k         *ssh.Client
	ip, heslo string
	n         int
}

func (c *spojeni) obnov() error {
	if c.k != nil {
		c.k.Close()
	}
	k, err := box.Vytoc(c.ip, c.heslo)
	if err != nil {
		return errors.New("spojení s přijímačem se přerušilo a nejde obnovit: " + err.Error())
	}
	c.k = k
	return nil
}

// krok: příkaz (volitelně se vstupem); vrací výstup a jestli skončil úspěchem (exit 0)
func (c *spojeni) krok(prikaz string, vstup io.Reader) (string, bool, error) {
	c.n++
	stav := fmt.Sprintf("/tmp/e2s-primo-%d.stav", c.n)
	plny := "rm -f " + stav + "; ( " + prikaz + " ) > " + stav + ".out 2>&1; echo $? > " + stav + "; cat " + stav + ".out | tail -5"
	var out string
	var err error
	if vstup != nil {
		out, err = spustNaVstup(c.k, plny, vstup)
	} else {
		out, err = spustNa(c.k, plny, nil)
	}
	if err != nil {
		box.Ladeni("primo krok %d: %v (výstup %q)", c.n, err, box.Zkrat(out))
	}
	for pokus := 0; pokus < 3; pokus++ {
		e, err2 := spustNa(c.k, "cat "+stav+" 2>/dev/null; echo ---; tail -5 "+stav+".out 2>/dev/null; rm -f "+stav+" "+stav+".out", nil)
		box.Ladeni("primo čtení %d/%d: první %q | čtení %q %v", c.n, pokus, out, e, err2)
		if err2 == nil && strings.Contains(e, "---") {
			kod, zbytek, _ := strings.Cut(e, "---")
			kod = strings.TrimSpace(kod)
			if kod == "" {
				if vstup == nil {
					return strings.TrimSpace(zbytek), false, errors.New("příkaz v přijímači nedoběhl")
				}
				return strings.TrimSpace(zbytek), false, errors.New("přenos do přijímače se přerušil")
			}
			if strings.TrimSpace(zbytek) != "" {
				out = strings.TrimSpace(zbytek)
			}
			return out, kod == "0", nil
		}
		time.Sleep(3 * time.Second)
		if e := c.obnov(); e != nil {
			return out, false, e
		}
	}
	return out, false, errors.New("výsledek z přijímače nejde přečíst")
}

func (c *spojeni) zavri() {
	if c.k != nil {
		c.k.Close()
	}
}

// spustNaVstup: příkaz na vlastním spojení se vstupem; vrací stdout+stderr
func spustNaVstup(k *ssh.Client, prikaz string, vstup io.Reader) (string, error) {
	s, err := k.NewSession()
	if err != nil {
		return "", errors.New("spojení s přijímačem se přerušilo")
	}
	defer s.Close()
	s.Stdin = vstup
	o, err := s.CombinedOutput(prikaz)
	return string(o), err
}

// VyprazdniSlot smaže image ze slotu, který neběží (uživatel 28. 11.: „a jak vyprázdním img ze slotu“): vlastní oddíl
// se naformátuje (prázdný ext4), podsložka sdíleného oddílu se smaže; začátek kernelového oddílu se vynuluje, aby se
// omylem nespustil starý kernel bez systému. STARTUP_N zůstává – slot jde dál použít pro nový image.
func VyprazdniSlot(slot int) error {
	pr, err := InfoPrijimace()
	if err != nil {
		return err
	}
	if !muzePrimo(nil, pr, slot) {
		return errors.New("vyprázdnit jde jen slot multibootu, který neběží")
	}
	if box.Nahrava() {
		return errors.New("přijímač právě nahrává, slot vyprázdni až po skončení nahrávání")
	}
	if !Uloha.Zacni() {
		return errors.New("jiná práce s image už běží")
	}
	go func() { Uloha.Konec(vyprazdni(slot, Uloha)) }()
	return nil
}

func vyprazdni(slot int, p *prubeh.Prubeh) error {
	x, _, err := cilSlotu(slot)
	if err != nil {
		return err
	}
	const M = "/tmp/e2s-flash-slot"
	var prikaz string
	if x.subdir == "" {
		p.Krok(fmt.Sprintf("Formátuji slot %d (%s)…", slot, x.rootdev), 30)
		prikaz = `grep -q "^` + x.rootdev + ` " /proc/mounts && umount ` + x.rootdev + `; mkfs.ext4 -F ` + x.rootdev + ` >/dev/null 2>&1 || exit 3`
	} else {
		p.Krok(fmt.Sprintf("Mažu slot %d (%s)…", slot, x.subdir), 30)
		prikaz = `mkdir -p ` + M + ` && t=$(blkid "` + x.rootdev + `" | grep -o ' TYPE="[^"]*"' | cut -d'"' -f2) && mount ${t:+-t $t} ` + x.rootdev + ` ` + M + ` || exit 4; rm -rf "` + M + `/` + x.subdir + `"; e=$?; umount ` + M + `; rmdir ` + M + `; [ $e = 0 ] || exit 5`
	}
	prikaz += `; dd if=/dev/zero of=` + x.kdev + ` bs=1M count=1 2>/dev/null; sync; echo E2S_OK`
	if o, err := box.Prikaz(prikaz); !strings.Contains(o, "E2S_OK") {
		return fmt.Errorf("slot nejde vyprázdnit: %s %v", box.Zkrat(o), err)
	}
	p.Zapis(fmt.Sprintf("Slot %d je prázdný. Nový image do něj nahraješ tlačítkem Nahrát image…", slot))
	return nil
}
