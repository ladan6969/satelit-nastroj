package image

// Záloha image z přijímače (28. 11. 2026, uživatel: „ještě mi chybí zálohování img z přijímače“). Stejně jako
// Software → Záloha image v openATV (Screens/ImageBackup): kernel dd z oddílu, rootfs tar (bind mount běžícího systému,
// nebo jiný slot připojený jen pro čtení) se stejnými výjimkami, bzip2/pbzip2, imageversion, ZIP se složkou modelu
// (enigma.info imagedir, např. gigablue/ue4k) – takový ZIP umí nahrát přijímač (Flash Manager) i E2 Studio.
// Práce běží v přijímači na pozadí (komprimace trvá minuty), program jen sleduje stavový soubor.

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"

	"satelit-nastroj/box"
	"satelit-nastroj/prubeh"
)

const zalohaSkript = "/tmp/e2studio-zaloha.sh"

var reInfo = regexp.MustCompile(`(?m)^([a-z]+)='?([^'\n]*)'?\s*$`)

// BOXBRANDING_V1 (30. 11. 2026, hlášení „přijímač nemá /usr/lib/enigma.info (starší image)“): openATV 6.x a OpenPLi 7/8
// mají tytéž údaje v Python modulu boxbranding (ověřeno na openATV 6.4 gbue4k v chrootu) – vypíše je ve formátu enigma.info.
// Pozor na jména: enigma.info machinebuild = getMachineMake (gbue4k), model = getMachineBuild (gb7252).
const boxbrandingSkript = `P=$(command -v python3 || command -v python || command -v python2) || exit 0
$P - 2>/dev/null <<'E2S'
import sys
sys.path.insert(0, "/usr/lib/enigma2/python")
try:
	import boxbranding as b
except Exception:
	sys.exit(0)
for k, f in (("imagedir", "getImageFolder"), ("kernelfile", "getMachineKernelFile"), ("rootfile", "getMachineRootFile"),
		("mtdkernel", "getMachineMtdKernel"), ("mtdrootfs", "getMachineMtdRoot"), ("machinebuild", "getMachineMake"),
		("model", "getMachineBuild"), ("distro", "getImageDistro"), ("imageversion", "getImageVersion"),
		("imagebuild", "getImageBuild"), ("displaybrand", "getMachineBrand"), ("brand", "getBrandOEM")):
	try:
		print("%s='%s'" % (k, getattr(b, f)()))
	except Exception:
		pass
E2S`

// enigmaInfo: /usr/lib/enigma.info (openATV 7+, OpenPLi 9+), u starších image z modulu boxbranding
func enigmaInfo() map[string]string {
	o, _ := box.Prikaz("cat /usr/lib/enigma.info 2>/dev/null")
	if !strings.Contains(o, "imagedir=") {
		if b, _ := box.Prikaz(boxbrandingSkript); strings.Contains(b, "imagedir=") {
			o = b
		}
	}
	m := map[string]string{}
	for _, x := range reInfo.FindAllStringSubmatch(o, -1) {
		m[x[1]] = strings.TrimSpace(x[2])
	}
	return m
}

var reBezpecne = regexp.MustCompile(`^[A-Za-z0-9._/+-]{1,100}$`)

// ZalohaStart spustí zálohu zvoleného slotu (0 = přijímač bez multibootu / běžící systém). naPC: přijímač data jen
// posílá a ZIP vzniká v počítači (Stažené soubory) – bez disku/USB v přijímači (uživatel 28. 11.: „proč když chci
// zálohovat img do pc nepoužije pc na odkládání a chce flashku“).
func ZalohaStart(slot int, naPC bool) error {
	if !Uloha.Zacni() {
		return errors.New("jiná práce s image už běží")
	}
	go func() { Uloha.Konec(zaloha(slot, naPC, Uloha)) }()
	return nil
}

func zaloha(slot int, naPC bool, p *prubeh.Prubeh) error {
	p.Krok("Zjišťuji údaje o přijímači…", 1)
	ei := enigmaInfo()
	imagedir, kfile, rfile := ei["imagedir"], ei["kernelfile"], ei["rootfile"]
	if imagedir == "" || kfile == "" || rfile == "" {
		return errors.New("přijímač nemá /usr/lib/enigma.info ani modul boxbranding (hodně starý image) – zálohu udělej v přijímači v menu Software → Záloha image")
	}
	if err := box.Zajisti(p.Zapis, box.Bzip2); err != nil { // NASTROJE_V1: OpenPLi nemá bzip2
		return err
	}
	if !strings.HasSuffix(rfile, ".tar.bz2") {
		return errors.New("tento přijímač má jiný typ flash (" + rfile + ") – zálohu udělej v přijímači v menu Software → Záloha image")
	}
	for _, x := range []string{imagedir, kfile, rfile, ei["mtdkernel"], ei["machinebuild"], ei["distro"], ei["imageversion"]} {
		if x != "" && !reBezpecne.MatchString(x) {
			return errors.New("neočekávané údaje v enigma.info")
		}
	}
	pr, err := InfoPrijimace()
	if err != nil {
		return err
	}
	// zdroj: kernel + rootfs
	kdev, rootdev, subdir, popis, bezi := "/dev/"+ei["mtdkernel"], "", "", "běžící systém", true
	if pr.Multi {
		var sl *Slot
		for i := range pr.Sloty {
			if pr.Sloty[i].Cislo == slot {
				sl = &pr.Sloty[i]
			}
		}
		if sl == nil {
			return errors.New("vyber slot, který se má zálohovat")
		}
		if sl.Image == "" {
			return errors.New("slot je prázdný, není co zálohovat")
		}
		if sl.Usb { // USB_SLOT_V1: kernel USB slotu neumíme najít – záloha by vzala kernel z vnitřní paměti
			return errors.New("slot je na USB flashce – jeho zálohu E2 Studio zatím neumí; udělej ji v přijímači v menu Software → Záloha image")
		}
		o, _ := box.Prikaz(box.BootNajdi + fmt.Sprintf("f=$B/STARTUP_%d\n", slot) + SkriptOddilySlotu + box.BootKonec)
		for _, r := range strings.Split(o, "\n") {
			k, v, _ := strings.Cut(strings.TrimSpace(r), "=")
			switch k {
			case "k":
				if v != "" {
					kdev = v
				}
			case "r":
				rootdev = v
			case "s":
				subdir = v
			}
		}
		bezi = sl.Aktualni
		popis = fmt.Sprintf("slot %d (%s)", slot, sl.Image)
	}
	if bezi {
		// běžící slot je připojený jako / i u multibootu s podsložkami (rootsubdir=linuxrootfs1) – bind mount / už je
		// obsah té podsložky, podsložka se nepřidává (chyba 28. 11.: „cd: /tmp/e2s-zaloha-root/linuxrootfs1: No such file“)
		subdir = ""
	}
	if !reBezpecne.MatchString(kdev) || (rootdev != "" && !reBezpecne.MatchString(rootdev)) || (subdir != "" && !reBezpecne.MatchString(subdir)) {
		return errors.New("oddíly slotu se nepodařilo zjistit")
	}
	if !bezi && rootdev == "" {
		return errors.New("oddíl slotu se nepodařilo zjistit")
	}
	// místo: tar + bz2 + zip ≈ 1,7 × obsazené místo systému
	o, _ := box.Prikaz("du -sxm / 2>/dev/null | tail -1 | cut -f1")
	velMB, _ := strconv.ParseInt(strings.TrimSpace(o), 10, 64)
	if velMB <= 0 {
		velMB = 800
	}
	distro := ei["distro"]
	if distro == "" {
		distro = "image"
	}
	jmeno := fmt.Sprintf("%s-%s-%s-backup-%s_usb.zip", distro, ei["imageversion"], ei["machinebuild"], time.Now().Format("20060102_1504"))
	jmeno = strings.ReplaceAll(jmeno, "--", "-")
	if naPC {
		return zalohaPC(zdrojZalohy{imagedir, kfile, rfile, kdev, rootdev, subdir, jmeno, bezi, velMB}, popis, p)
	}
	potreba := velMB*17/10 + 100
	disk := ""
	for _, d := range pr.Disky {
		if d.VolnoMB >= potreba && disk == "" {
			disk = d.Cesta
		}
	}
	if disk == "" {
		return fmt.Errorf("V přijímači není kam zálohu uložit (potřeba asi %d MB). Zvol „Do počítače“, nebo vlož do přijímače USB flashku s aspoň %d MB volného místa.", potreba, potreba)
	}
	pz := bezi
	skript := zalohaSh(disk, imagedir, kfile, rfile, kdev, rootdev, subdir, jmeno, pz, velMB)
	if err := box.ZapisSoubor(zalohaSkript, skript); err != nil {
		return errors.New("zálohovací skript nejde nahrát do přijímače: " + err.Error())
	}
	p.Zapis("Zálohuji " + popis + " na " + disk + "/images (" + jmeno + ").")
	if _, err := box.Prikaz("nohup sh " + zalohaSkript + " >/dev/null 2>&1 </dev/null &"); err != nil {
		return errors.New("zálohu nejde spustit")
	}
	stav := disk + "/images/e2studio-zaloha.stav"
	for t := 0; t < 3*3600; t += 3 {
		time.Sleep(3 * time.Second)
		s, _ := box.Prikaz("tail -n 1 '" + stav + "' 2>/dev/null")
		s = strings.TrimSpace(s)
		switch {
		case strings.HasPrefix(s, "HOTOVO "):
			cil := strings.TrimPrefix(s, "HOTOVO ")
			v, _ := box.Prikaz("stat -c %s '" + cil + "' 2>/dev/null")
			n, _ := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
			p.Zapis(fmt.Sprintf("Záloha je hotová: %s (%d MB). Najdeš ji v seznamu záloh níže, můžeš ji stáhnout do počítače.", cil, n>>20))
			box.Prikaz("rm -f '" + stav + "' " + zalohaSkript)
			return nil
		case strings.HasPrefix(s, "CHYBA "):
			box.Prikaz("rm -f '" + stav + "' " + zalohaSkript)
			return errors.New("záloha se nepovedla: " + strings.TrimPrefix(s, "CHYBA "))
		case strings.HasPrefix(s, "KROK "):
			f := strings.SplitN(s, " ", 3)
			if len(f) == 3 {
				pct, _ := strconv.Atoi(f[1])
				p.Krok(f[2], pct)
			}
		}
	}
	return errors.New("záloha neskončila ani za 3 hodiny – zkontroluj přijímač")
}

// tarVyjimky: stejné jako openATV ImageBackup
const tarVyjimky = `--exclude ./boot/kernel.img --exclude ./var/nmbd --exclude ./.resizerootfs --exclude ./.resize-rootfs --exclude ./.resize-linuxrootfs --exclude ./.resize-userdata --exclude ./var/lib/samba/private/msg.sock --exclude './var/lib/samba/msg.sock/*' --exclude ./run/avahi-daemon/socket --exclude ./run/chrony/chronyd.sock --exclude ./run/udev/control`

// zalohaSh: skript zálohy pro přijímač (busybox sh). Stav: řádky KROK <pct> <text>, nakonec HOTOVO <zip> / CHYBA <text>.
func zalohaSh(disk, imagedir, kfile, rfile, kdev, rootdev, subdir, jmeno string, bezi bool, velMB int64) string {
	pripoj := `mount --bind / "$M" || chyba "běžící systém nejde připojit"`
	if !bezi {
		pripoj = `t=$(blkid "` + rootdev + `" 2>/dev/null | grep -o ' TYPE="[^"]*"' | cut -d'"' -f2); { mount ${t:+-t $t} -o ro "` + rootdev + `" "$M" 2>/dev/null || mount ${t:+-t $t} "` + rootdev + `" "$M"; } || chyba "oddíl slotu nejde připojit"`
	}
	return `#!/bin/sh
# Záloha image – E2 Studio (jako Software → Záloha image v openATV)
D="` + disk + `/images"; W="$D/e2studio-zaloha.tmp"; S="$D/e2studio-zaloha.stav"; M=/tmp/e2s-zaloha-root
Z="$D/` + jmeno + `"; I="$W/` + imagedir + `"
krok() { echo "KROK $1 $2" >> "$S"; }
uklid() { umount "$M" 2>/dev/null; rmdir "$M" 2>/dev/null; rm -rf "$W"; }
chyba() { uklid; rm -f "$Z"; echo "CHYBA $1" >> "$S"; exit 1; }
mkdir -p "$D"; : > "$S"; rm -rf "$W"; mkdir -p "$I" || chyba "na disku nejde vytvořit složku"
krok 3 "Kopíruji kernel…"
dd if="` + kdev + `" of="$I/` + kfile + `" bs=1M 2>/dev/null || chyba "kernel nejde přečíst (` + kdev + `)"
krok 6 "Připojuji systém…"
mkdir -p "$M"; ` + pripoj + `
krok 8 "Balím systém (tar)…"
( cd "$M/` + subdir + `" && tar -cf "$W/rootfs.tar" ` + tarVyjimky + ` . ) &
P=$!; while kill -0 $P 2>/dev/null; do s=$(du -m "$W/rootfs.tar" 2>/dev/null | cut -f1); krok $(( 8 + 30 * ${s:-0} / ` + strconv.FormatInt(velMB+1, 10) + ` )) "Balím systém (tar)… ${s:-0} / asi ` + strconv.FormatInt(velMB, 10) + ` MB"; sleep 3; done
wait $P; e=$?; [ $e -le 1 ] || chyba "tar skončil chybou $e"
umount "$M" 2>/dev/null; rmdir "$M" 2>/dev/null
krok 40 "Komprimuji systém (bzip2) – trvá to nejdéle…"
B=bzip2; command -v pbzip2 >/dev/null && B="pbzip2 -p$(nproc 2>/dev/null || echo 2)"
T=$(du -m "$W/rootfs.tar" | cut -f1)
( $B -c "$W/rootfs.tar" > "$I/` + rfile + `" ) &
P=$!; while kill -0 $P 2>/dev/null; do s=$(du -m "$I/` + rfile + `" 2>/dev/null | cut -f1); o=$(( ${T:-1} * 35 / 100 + 1 )); krok $(( 40 + 45 * ${s:-0} / o > 85 ? 85 : 40 + 45 * ${s:-0} / o )) "Komprimuji systém (bzip2)… ${s:-0} MB"; sleep 3; done
wait $P || chyba "komprimace selhala (málo místa?)"
rm -f "$W/rootfs.tar"
echo "` + strings.TrimSuffix(jmeno, "_usb.zip") + `" > "$I/imageversion"
krok 88 "Vytvářím ZIP…"
rm -f "$Z"; ( cd "$W" && zip -r -0 -q "$Z" "` + strings.SplitN(imagedir, "/", 2)[0] + `" ) || chyba "ZIP nejde vytvořit (málo místa?)"
sync; rm -rf "$W"
echo "HOTOVO $Z" >> "$S"
`
}

var reZaloha = regexp.MustCompile(`^/media/[A-Za-z0-9_.+-]+/(images/)?[A-Za-z0-9_.+-]+\.zip$`)

// SmazZip smaže ZIP s image v přijímači (/media/*/images).
func SmazZip(cesta string) error {
	if !reZaloha.MatchString(cesta) || strings.Contains(cesta, "..") {
		return errors.New("neplatná cesta")
	}
	o, err := box.Prikaz("rm -f '" + cesta + "' && echo OK")
	if err != nil || !strings.Contains(o, "OK") {
		return errors.New("ZIP nejde smazat: " + box.Zkrat(o))
	}
	return nil
}

// StahniZip pošle ZIP z přijímače do prohlížeče (uloží se do Stažených souborů).
func StahniZip(w http.ResponseWriter, cesta string) error {
	if !(reZaloha.MatchString(cesta) || reNast.MatchString(cesta)) || strings.Contains(cesta, "..") {
		return errors.New("neplatná cesta")
	}
	c, err := box.SFTP()
	if err != nil {
		return err
	}
	f, err := c.Open(cesta)
	if err != nil {
		return errors.New("ZIP v přijímači není")
	}
	defer f.Close()
	if st, err := f.Stat(); err == nil {
		w.Header().Set("Content-Length", strconv.FormatInt(st.Size(), 10))
	}
	if strings.HasSuffix(cesta, ".zip") {
		w.Header().Set("Content-Type", "application/zip")
	} else {
		w.Header().Set("Content-Type", "application/gzip")
	}
	w.Header().Set("Content-Disposition", `attachment; filename="`+path.Base(cesta)+`"`)
	_, err = f.WriteTo(w)
	if err != nil && err != io.EOF {
		return nil // přenos přerušil prohlížeč – hlavičky už odešly
	}
	return nil
}
