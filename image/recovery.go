package image

// Obnova z USB přes bootloader (RECOVERY_V1, 30. 11. 2026; uživatel: „měly by to nabídnout u takto staré verze“).
// Vzdálený viper4k (Amiko, HiSilicon) běžel na image z roku 2019 s ofgwrite 4.x – zápis běžícího systému tam končí
// „sh: init: command not found / Error switching runmode!“ a novější ofgwrite ve feedu starého image není. openATV pro
// HiSilicon přijímače vydává ke každému image i <jméno>_recovery_emmc.zip (usb_update.bin = celá eMMC, apploader.bin,
// fastboot.bin, bootargs.bin…): soubory do KOŘENE FAT32 flashky, pak u přijímače zapnout s podrženým tlačítkem standby
// („Updt“) a na televizi vybrat Recovery From USB (postup jako SF8008). Bez tlačítka bootloader flashku ignoruje – na
// dálku tedy jen příprava flashky, nahrání spustí člověk u přijímače.

import (
	"archive/zip"
	"crypto/md5"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"regexp"
	"strings"
	"time"

	"satelit-nastroj/box"
	"satelit-nastroj/prubeh"
)

// recoveryOdkaz: k image …_mmc.zip patří …_recovery_emmc.zip ve stejné složce
func recoveryOdkaz(mmc string) string {
	if !strings.HasSuffix(mmc, "_mmc.zip") {
		return ""
	}
	return strings.TrimSuffix(mmc, "_mmc.zip") + "_recovery_emmc.zip"
}

// velikostOdkazu: Content-Length (server openATV na chybějící soubor odpovídá 200 s nulovou délkou)
func velikostOdkazu(u string) int64 {
	q, _ := http.NewRequest("HEAD", u, nil)
	q.Header.Set("User-Agent", box.UA)
	r, err := (&http.Client{Timeout: 20 * time.Second}).Do(q)
	if err != nil {
		return 0
	}
	r.Body.Close()
	if r.StatusCode != 200 {
		return 0
	}
	return r.ContentLength
}

// fatDisky: připojené FAT32 disky (bootloader čte jen FAT32)
func fatDisky(p *Prijimac) []Disk {
	var out []Disk
	for _, d := range p.Disky {
		if d.Typ == "vfat" || d.Typ == "msdos" {
			out = append(out, d)
		}
	}
	return out
}

// RecoveryInfo: je k vybranému image obnova z USB, je ofgwrite v přijímači starý a na které flashky jde nahrát
func RecoveryInfo(odkaz string) (map[string]any, error) {
	onMu.Lock()
	_, ok := povolene[odkaz]
	onMu.Unlock()
	if !ok {
		return nil, errors.New("vyber image ze seznamu")
	}
	out := map[string]any{"dostupne": false}
	ro := recoveryOdkaz(odkaz)
	if ro == "" {
		return out, nil
	}
	vel := velikostOdkazu(ro)
	if vel < 1<<20 {
		return out, nil
	}
	p, err := InfoPrijimace()
	if err != nil {
		return nil, err
	}
	v, ok2 := ofgwriteStav()
	out["dostupne"], out["odkaz"], out["nazev"], out["velMB"] = true, ro, path.Base(ro), vel>>20
	out["ofgwrite"], out["staryOfgwrite"] = v, !ok2
	out["disky"] = fatDisky(p)
	return out, nil
}

var reRecSoubor = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,60}$`)

// PripravRecovery: stáhne …_recovery_emmc.zip do počítače a soubory nahraje do kořene FAT32 flashky v přijímači
func PripravRecovery(odkaz, disk string) error {
	onMu.Lock()
	_, ok := povolene[odkaz]
	onMu.Unlock()
	ro := recoveryOdkaz(odkaz)
	if !ok || ro == "" {
		return errors.New("vyber image ze seznamu")
	}
	p, err := InfoPrijimace()
	if err != nil {
		return err
	}
	var cil *Disk
	for _, d := range fatDisky(p) {
		if d.Cesta == disk {
			dd := d
			cil = &dd
		}
	}
	if cil == nil {
		return errors.New("vyber FAT32 flashku připojenou v přijímači")
	}
	if !Uloha.Zacni() {
		return errors.New("jiná práce s image už běží")
	}
	go func() { Uloha.Konec(pripravRecovery(ro, *cil, Uloha)) }()
	return nil
}

func pripravRecovery(ro string, d Disk, p *prubeh.Prubeh) error {
	f := OnlineSoubor{Nazev: path.Base(ro), Odkaz: ro, Vel: velikostOdkazu(ro)}
	t, err := stahni(f, p, func() (io.WriteCloser, string, error) {
		t, err := os.CreateTemp("", "e2studio-recovery-*.zip")
		if err != nil {
			return nil, "", err
		}
		return t, t.Name(), nil
	})
	if t != "" {
		defer os.Remove(t)
	}
	if err != nil {
		return err
	}
	z, err := zip.OpenReader(t)
	if err != nil {
		return errors.New("stažený ZIP je poškozený")
	}
	defer z.Close()
	var soubory []*zip.File
	var celkem uint64
	maUpdate, maApploader := false, false
	for _, x := range z.File {
		if x.FileInfo().IsDir() {
			continue
		}
		if strings.Contains(x.Name, "/") || !reRecSoubor.MatchString(x.Name) {
			return fmt.Errorf("neočekávaný soubor v ZIPu (%s) – nic jsem nenahrál", x.Name)
		}
		maUpdate = maUpdate || x.Name == "usb_update.bin"
		maApploader = maApploader || x.Name == "apploader.bin"
		soubory = append(soubory, x)
		celkem += x.UncompressedSize64
	}
	if !maUpdate || !maApploader {
		return errors.New("v ZIPu chybí usb_update.bin nebo apploader.bin – nevypadá jako obnova z USB, nic jsem nenahrál")
	}
	// RECOVERY_ZIP_V1 (uživatel: „proč to stahuje přes 600 MB“): po síti jen ZIP (~210 MB), rozbalí ho až přijímač přímo
	// na flashku (dřív se do přijímače posílalo rozbalených ~680 MB)
	zipVel := int64(0)
	if st, err := os.Stat(t); err == nil {
		zipVel = st.Size()
	}
	if int64(celkem>>20)+zipVel>>20+30 > d.VolnoMB {
		return fmt.Errorf("na %s není místo: potřeba asi %d MB (ZIP %d MB + rozbalené soubory %d MB), volno %d MB", d.Cesta, int64(celkem>>20)+zipVel>>20+30, zipVel>>20, celkem>>20, d.VolnoMB)
	}
	// md5 usb_update.bin spočítat v počítači (kontrola po rozbalení v přijímači)
	p.Krok("Kontroluji stažený image…", 31)
	var md5Update string
	var jmena []string
	for _, x := range soubory {
		jmena = append(jmena, "'"+x.Name+"'")
		if x.Name == "usb_update.bin" {
			rc, err := x.Open()
			if err != nil {
				return err
			}
			h := md5.New()
			_, err = io.Copy(h, rc)
			rc.Close()
			if err != nil {
				return errors.New("stažený ZIP je poškozený: " + err.Error())
			}
			md5Update = hex.EncodeToString(h.Sum(nil))
		}
	}
	c, err := box.SFTP()
	if err != nil {
		return err
	}
	const zjm = "e2studio-recovery.zip"
	zcesta := d.Cesta + "/" + zjm
	defer box.Prikaz("rm -f '" + zcesta + "'")
	zf, err := os.Open(t)
	if err != nil {
		return err
	}
	w, err := c.Create(zcesta)
	if err != nil {
		zf.Close()
		return errors.New("na flashku nejde zapisovat: " + err.Error())
	}
	var hotovo int64
	cr := &citac{r: zf, f: func(n int64) {
		hotovo += n
		if zipVel > 0 {
			p.Krok(fmt.Sprintf("Posílám ZIP na flashku… %d / %d MB", hotovo>>20, zipVel>>20), 32+int(48*hotovo/zipVel))
		}
	}}
	_, err = w.ReadFromWithConcurrency(cr, 64)
	if e := w.Close(); err == nil {
		err = e
	}
	zf.Close()
	if err != nil {
		return errors.New("přenos ZIPu na flashku se přerušil: " + err.Error())
	}
	p.Zapis(fmt.Sprintf("ZIP poslán na flashku (%d MB), rozbaluji ho v přijímači…", zipVel>>20))
	// rozbalení na pozadí v přijímači (busybox unzip), průběh podle velikosti usb_update.bin
	const stav = "/tmp/e2s-recovery-unzip"
	box.Prikaz("rm -f " + stav + ".rc; cd '" + d.Cesta + "' && ( unzip -o '" + zjm + "' " + strings.Join(jmena, " ") + " > " + stav + ".log 2>&1; echo $? > " + stav + ".rc; sync ) >/dev/null 2>&1 &")
	upd := int64(0)
	for _, x := range soubory {
		if x.Name == "usb_update.bin" {
			upd = int64(x.UncompressedSize64)
		}
	}
	for i := 0; ; i++ {
		time.Sleep(2 * time.Second)
		o, _ := box.Prikaz("cat " + stav + ".rc 2>/dev/null; echo; ls -l '" + d.Cesta + "/usb_update.bin' 2>/dev/null | awk '{print \"V=\" $5}'")
		var vel int64
		rc := ""
		for _, r := range strings.Split(o, "\n") {
			r = strings.TrimSpace(r)
			if strings.HasPrefix(r, "V=") {
				fmt.Sscan(strings.TrimPrefix(r, "V="), &vel)
			} else if r != "" && rc == "" {
				rc = r
			}
		}
		if upd > 0 {
			p.Krok(fmt.Sprintf("Rozbaluji v přijímači… %d / %d MB", vel>>20, upd>>20), 80+int(15*vel/upd))
		}
		if rc != "" {
			if rc != "0" {
				l, _ := box.Prikaz("tail -n 5 " + stav + ".log")
				return errors.New("rozbalení v přijímači selhalo: " + box.Zkrat(l))
			}
			break
		}
		if i > 900 {
			return errors.New("rozbalení v přijímači trvá přes 30 minut – přerušeno")
		}
	}
	for _, x := range soubory {
		p.Zapis(fmt.Sprintf("%s → %s/%s (%d MB)", x.Name, d.Cesta, x.Name, x.UncompressedSize64>>20))
	}
	p.Krok("Ověřuji usb_update.bin na flashce…", 97)
	o, _ := box.Prikaz("sync; md5sum '" + d.Cesta + "/usb_update.bin'")
	if !strings.Contains(o, md5Update) {
		return errors.New("usb_update.bin na flashce nesedí se staženým (" + box.Zkrat(o) + ") – nepoužívej ji a připrav znovu")
	}
	p.Zapis("Flashka je připravená a ověřená (usb_update.bin md5 " + md5Update[:12] + "…).")
	p.Zapis("U přijímače: vypni ho (vypínačem nebo ze zásuvky), podrž tlačítko standby na přijímači a zapni ho – na displeji se ukáže „Updt“. Na televizi vyber Recovery From USB (obnova z USB). Nahrání trvá několik minut, pak se přijímač sám restartuje do nového image.")
	p.Zapis("Pozor: přepíše se celá vnitřní paměť (systém, nastavení, kanály, multiboot). Bez podrženého tlačítka přijímač flashku ignoruje a naběhne starý systém. Po obnově soubory z flashky smaž (Soubory), ať tam nezabírají místo.")
	return nil
}
