package image

// Záloha nastavení a pluginů jako Software → Zálohovat nastavení v openATV (28. 11. 2026, uživatel: „záloha pluginů
// a nastavení jak dělá enigma“). Formát i místo stejné jako SoftwareManager/BackupRestore, aby ji po nahrání image
// sám obnovil přijímač (/etc/init.d/settings-restore = FastRestore): /media/<disk>/backup_<distro>_<machinebuild>/
// enigma2settingsbackup.tar.gz se složkami z výchozího seznamu, tmp/installed-list.txt (balíky navíc proti
// /usr/lib/package.lst), tmp/removed-list.txt, tmp/changed-configfiles.txt, tmp/passwd.txt a tmp/groups.txt.

import (
	"errors"
	"fmt"
	"io"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"satelit-nastroj/box"
	"satelit-nastroj/prubeh"
)

// výchozí seznam z BackupRestore (backupdirs_default) – co v přijímači není, se přeskočí
var zalohaCesty = []string{"/etc/enigma2/", "/etc/CCcam.cfg", "/usr/keys/", "/etc/davfs2/", "/etc/tuxbox/config/", "/etc/auto.network",
	"/etc/feeds.xml", "/etc/machine-id", "/etc/rc.local", "/etc/openvpn/", "/etc/ipsec.conf", "/etc/ipsec.secrets", "/etc/ipsec.user",
	"/etc/strongswan.conf", "/etc/vtuner.conf", "/etc/default/crond", "/etc/dropbear/", "/etc/default/dropbear", "/home/", "/etc/samba/",
	"/etc/fstab", "/etc/inadyn.conf", "/etc/network/interfaces", "/etc/wpa_supplicant.conf", "/etc/wpa_supplicant.ath0.conf", "/etc/ciplus/",
	"/etc/udev/known_devices", "/etc/wpa_supplicant.wlan0.conf", "/etc/wpa_supplicant.wlan1.conf", "/etc/resolv.conf",
	"/etc/enigma2/nameserversdns.conf", "/etc/default_gw", "/etc/hostname", "/etc/hosts", "/etc/epgimport/", "/etc/exports",
	"/etc/enigmalight.conf", "/etc/enigma2/volume.xml", "/etc/enigma2/ci_auth_slot_0.bin", "/etc/enigma2/ci_auth_slot_1.bin",
	"/etc/PrivateKey.key", "/usr/lib/enigma2/python/Plugins/Extensions/VMC/DB/", "/usr/lib/enigma2/python/Plugins/Extensions/VMC/youtv.pwd",
	"/usr/lib/enigma2/python/Plugins/Extensions/VMC/vod.config", "/usr/share/enigma2/MetrixHD/skinparts/",
	"/usr/share/enigma2/display/skin_display_usr.xml", "/usr/share/enigma2/display/userskin.png",
	"/usr/lib/enigma2/python/Plugins/Extensions/SpecialJump/keymap_user.xml", "/usr/lib/enigma2/python/Plugins/Extensions/MP3Browser/db",
	"/usr/lib/enigma2/python/Plugins/Extensions/MovieBrowser/db", "/usr/lib/enigma2/python/Plugins/Extensions/TVSpielfilm/db",
	"/etc/ConfFS", "/etc/rc3.d/S99tuner.sh", "/usr/bin/enigma2_pre_start.sh", "/var/lib/bluetooth/", "/usr/share/enigma2/keymap.usr",
	"/usr/share/enigma2/keymap_usermod.xml", "/etc/opkg/*-secret-feed.conf", "/etc/*.emu", "/usr/sundtek/*", "/opt/bin/*", "/usr/script/*",
	"/etc/cron/crontabs/root", "/var/spool/cron/crontabs/root"}

// vynechané cesty (přesně tyto, ne každá složka stejného jména): EPG a mezipaměť si přijímač vytvoří znovu.
// Pozor: výjimka „tmp“ by v GNU tar vyřadila i tmp/installed-list.txt (zjištěno 28. 11. 2026).
var zalohaVyjimky = []string{"etc/enigma2/epg.dat", "home/root/.cache"}

const pyScf = `import sys
sys.path.append('/usr/lib/enigma2/python/Tools')
sys.path.append('/usr/lib/enigma2/python/Plugins/SystemPlugins/SoftwareManager')
import ShellCompatibleFunctions as S
`

func zalohaSlozka() (distro, model string, err error) {
	ei := enigmaInfo()
	distro, model = ei["distro"], ei["machinebuild"]
	if distro == "" || model == "" || !reBezpecne.MatchString(distro) || !reBezpecne.MatchString(model) {
		return "", "", errors.New("přijímač nemá /usr/lib/enigma.info ani modul boxbranding (hodně starý image) – zálohu nastavení udělej v přijímači v menu Software")
	}
	return distro, model, nil
}

// NastaveniZaloha vytvoří zálohu nastavení a pluginů (na disk, kde už záloha je, jinak /media/hdd, jinak jiný disk/USB).
// naPC: záloha vznikne v /tmp přijímače (pár MB), stáhne se do počítače a okno ji uloží, kam uživatel zvolí – bez disku
// (uživatel 28. 11.: „V přijímači není kam zálohu uložit… proč to neuloží do pc? když zálohuji potřebuji výběr kam“).
func NastaveniZaloha(naPC bool) error {
	if !Uloha.Zacni() {
		return errors.New("jiná práce s image už běží")
	}
	go func() { Uloha.Konec(nastaveniZaloha(naPC, Uloha)) }()
	return nil
}

const nastTmp = "/tmp/e2s-nastaveni"

func nastaveniZaloha(naPC bool, p *prubeh.Prubeh) error {
	p.Krok("Zjišťuji údaje o přijímači…", 5)
	distro, model, err := zalohaSlozka()
	if err != nil {
		return err
	}
	pr, err := InfoPrijimace()
	if err != nil {
		return err
	}
	disk := ""
	for _, d := range pr.Disky { // přednost: /media/hdd jako openATV
		if d.VolnoMB >= 50 && (disk == "" || d.Cesta == "/media/hdd") {
			disk = d.Cesta
		}
	}
	if disk == "" && !naPC {
		return errors.New("V přijímači není disk ani USB flashka – zvol „Do počítače“.")
	}
	b := disk + "/backup_" + distro + "_" + model
	if naPC {
		b = nastTmp
		box.Prikaz("rm -rf " + nastTmp)
	}
	var cesty []string
	for _, c := range zalohaCesty {
		cesty = append(cesty, c)
	}
	// OBRAZY_V1: „--exclude VZOR“ (s mezerou) umí GNU tar i busybox tar z OpenPLi; --anchored ani --exclude= busybox neumí.
	// Výjimky jsou celé cesty, takže bez --anchored nezasáhnou nic jiného.
	var vyj []string
	for _, v := range zalohaVyjimky {
		vyj = append(vyj, "--exclude", v)
	}
	p.Krok("Zálohuji nastavení a seznam pluginů…", 20)
	o, err := box.Prikaz(`B="` + b + `"; mkdir -p "$B" || { echo CHYBA_SLOZKA; exit 1; }
S=/var/lib/opkg/status; [ -f $S ] || S=/usr/lib/opkg/status
awk '/^Package: /{p=$2} /^Status: .* installed/{print p}' $S | sort -u > /tmp/e2s-inst
if [ -s /usr/lib/package.lst ]; then
 awk '{print $1}' /usr/lib/package.lst 2>/dev/null | sort -u > /tmp/e2s-def
 grep -vxFf /tmp/e2s-def /tmp/e2s-inst > /tmp/installed-list.txt; grep -vxFf /tmp/e2s-inst /tmp/e2s-def > /tmp/removed-list.txt
else
 # OBRAZY_V1: OpenPLi nemá package.lst – doinstalované = instalované až po sestavení image (Installed-Time)
 # začátek = nejstarší instalace (balíky image se instalují při sestavení během pár sekund), rezerva hodina
 T0=$(awk '/^Installed-Time: /{print $2}' $S | sort -n | head -n 1)
 awk -v t=$(( ${T0:-0} + 3600 )) '/^Package: /{p=$2} /^Installed-Time: /{ if ($2 > t) print p }' $S | sort -u > /tmp/installed-list.txt
 : > /tmp/removed-list.txt
fi
rm -f /tmp/e2s-inst /tmp/e2s-def
cp /tmp/installed-list.txt /tmp/ExtraInstalledPlugins   # OBRAZ_V1: seznam pluginů pro obnovu v OpenViX (BackupManager)
opkg list-changed-conffiles > /tmp/changed-configfiles.txt 2>/dev/null
python3 - <<'PY' 2>/dev/null || python - <<'PY2' 2>/dev/null
` + pyScf + `S.backupUserDB()
PY
` + pyScf + `S.backupUserDB()
PY2
L=""; for c in ` + strings.Join(cesty, " ") + ` $(cat /tmp/changed-configfiles.txt); do [ -e "$c" ] && L="$L ${c#/}"; done
for t in installed-list.txt removed-list.txt changed-configfiles.txt passwd.txt groups.txt ExtraInstalledPlugins; do [ -f /tmp/$t ] && L="$L tmp/$t"; done
N="$B/enigma2settingsbackup.tar.gz.e2s-part"
tar -C / -czf "$N" ` + strings.Join(vyj, " ") + ` $L 2>/tmp/e2s-tar.err; e=$?
if [ $e -le 1 ] && [ -s "$N" ]; then
 [ -f "$B/enigma2settingsbackup.tar.gz" ] && mv -f "$B/enigma2settingsbackup.tar.gz" "$B/$(date +%Y%m%d-%H%M%S)-enigma2settingsbackup.tar.gz"
 mv -f "$N" "$B/enigma2settingsbackup.tar.gz"; echo "OK $(wc -l < /tmp/installed-list.txt) $(du -k "$B/enigma2settingsbackup.tar.gz" | cut -f1)"
else rm -f "$N"; echo CHYBA_TAR; tail -3 /tmp/e2s-tar.err; fi
rm -f /tmp/e2s-tar.err`)
	if strings.Contains(o, "CHYBA_SLOZKA") {
		return errors.New("na disku " + disk + " nejde vytvořit složku zálohy")
	}
	i := strings.Index(o, "OK ")
	if err != nil && i < 0 || i < 0 {
		return errors.New("záloha nastavení se nepovedla: " + box.Zkrat(o))
	}
	f := strings.Fields(o[i:])
	pl, kb := "?", "?"
	if len(f) >= 3 {
		pl, kb = f[1], f[2]
	}
	if naPC {
		p.Krok("Stahuji zálohu do počítače…", 80)
		jm := fmt.Sprintf("enigma2settingsbackup-%s_%s-%s.tar.gz", distro, model, time.Now().Format("20060102_1504"))
		err := stahniDoPC(nastTmp+"/enigma2settingsbackup.tar.gz", jm)
		box.Prikaz("rm -rf " + nastTmp)
		if err != nil {
			return err
		}
		p.Zapis(fmt.Sprintf("Záloha nastavení je hotová (%s kB, doinstalovaných balíků %s). Obnovíš ji tlačítkem „Obnovit ze souboru v počítači“, nebo ji nahraj na disk přijímače, aby ji po novém image našel sám.", kb, pl))
		return nil
	}
	p.Zapis(fmt.Sprintf("Záloha nastavení je hotová: %s/enigma2settingsbackup.tar.gz (%s kB, doinstalovaných balíků %s). Po nahrání nového image ji přijímač najde.", b, kb, pl))
	kopiePLi(distro, disk, b+"/enigma2settingsbackup.tar.gz", p.Zapis)
	kopieViX(distro, model, disk, b+"/enigma2settingsbackup.tar.gz", p.Zapis)
	return nil
}

// kopieViX (OBRAZ_V1): OpenViX nabízí obnovu (průvodce po nahrání image, Menu → ViX → Backup manager) ze souborů
// /media/<disk>/backup/vix*.tar.gz; pluginy doinstaluje podle tmp/ExtraInstalledPlugins v archivu. Jen záloha z OpenViX.
func kopieViX(distro, model, disk, soubor string, zapis func(string)) {
	if distro != "openvix" || disk == "" {
		return
	}
	jm := "vix-" + model + "-e2studio-" + time.Now().Format("2006-01-02_15-04") + ".tar.gz"
	o, _ := box.Prikaz(`mkdir -p "` + disk + `/backup" && cp -f "` + soubor + `" "` + disk + `/backup/` + jm + `" && echo OK`)
	if strings.Contains(o, "OK") && zapis != nil {
		zapis("Kopie pro obnovu v OpenViX (Backup manager / průvodce po nahrání image): " + disk + "/backup/" + jm + ".")
	}
}

// kopiePLi (OBRAZY_V1): OpenPLi po nahrání image obnovuje sám (settings-restore.sh) z /media/<disk>/backup/
// PLi-AutoBackup.tar.gz se souborem .timestamp – formát (tar.gz souborů od kořene) je stejný. Jen záloha z OpenPLi:
// OpenPLi obnoví jakoukoli zálohu v backup/, a nastavení jiného image by do něj nepatřilo.
func kopiePLi(distro, disk, soubor string, zapis func(string)) {
	if distro != "openpli" || disk == "" {
		return
	}
	o, _ := box.Prikaz(`mkdir -p "` + disk + `/backup" && cp -f "` + soubor + `" "` + disk + `/backup/PLi-AutoBackup.tar.gz" && date > "` + disk + `/backup/.timestamp" && echo OK`)
	if strings.Contains(o, "OK") && zapis != nil {
		zapis("Kopie pro automatickou obnovu OpenPLi: " + disk + "/backup/PLi-AutoBackup.tar.gz.")
	}
}

type ZalohaNast struct {
	Cesta  string `json:"cesta"`
	Vel    int64  `json:"vel"`
	Cas    int64  `json:"cas"`
	Hlavni bool   `json:"hlavni"` // enigma2settingsbackup.tar.gz – tu obnoví přijímač po nahrání image
}

// SeznamNastaveni: zálohy nastavení na všech discích
func SeznamNastaveni() ([]ZalohaNast, error) {
	o, err := box.Prikaz(`for f in /media/*/backup_*/*enigma2settingsbackup.tar.gz; do [ -f "$f" ] && echo "$(stat -c '%s %Y' "$f") $f"; done; true`)
	if err != nil && o == "" {
		return nil, errors.New("přijímač neodpovídá")
	}
	out := []ZalohaNast{}
	for _, r := range strings.Split(strings.TrimSpace(o), "\n") {
		f := strings.SplitN(r, " ", 3)
		if len(f) != 3 || !reNast.MatchString(f[2]) {
			continue
		}
		v, _ := strconv.ParseInt(f[0], 10, 64)
		c, _ := strconv.ParseInt(f[1], 10, 64)
		out = append(out, ZalohaNast{Cesta: f[2], Vel: v, Cas: c, Hlavni: path.Base(f[2]) == "enigma2settingsbackup.tar.gz"})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Cas > out[j].Cas })
	return out, nil
}

var reNast = regexp.MustCompile(`^/media/[A-Za-z0-9_.+-]+/backup_[A-Za-z0-9_.+-]+/[A-Za-z0-9_.+-]*enigma2settingsbackup\.tar\.gz$`)

// NahrajNastaveni uloží zálohu z počítače jako aktuální (předchozí přejmenuje s datem).
func NahrajNastaveni(r io.Reader) (string, error) {
	distro, model, err := zalohaSlozka()
	if err != nil {
		return "", err
	}
	pr, err := InfoPrijimace()
	if err != nil {
		return "", err
	}
	disk := ""
	for _, d := range pr.Disky {
		if d.VolnoMB >= 50 && (disk == "" || d.Cesta == "/media/hdd") {
			disk = d.Cesta
		}
	}
	if disk == "" {
		return "", errors.New("V přijímači není kam zálohu uložit. Vlož USB flashku a zkus to znovu.")
	}
	b := disk + "/backup_" + distro + "_" + model
	c, err := box.SFTP()
	if err != nil {
		return "", err
	}
	box.Prikaz(`mkdir -p "` + b + `"`)
	f, err := c.Create(b + "/enigma2settingsbackup.tar.gz.e2s-part")
	if err != nil {
		return "", errors.New("zálohu nejde uložit do přijímače: " + err.Error())
	}
	hl := make([]byte, 2)
	n, _ := io.ReadFull(r, hl)
	if n < 2 || hl[0] != 0x1f || hl[1] != 0x8b {
		f.Close()
		c.Remove(b + "/enigma2settingsbackup.tar.gz.e2s-part")
		return "", errors.New("soubor není záloha nastavení (enigma2settingsbackup.tar.gz)")
	}
	f.Write(hl)
	_, err = io.Copy(f, io.LimitReader(r, 200<<20))
	f.Close()
	if err != nil {
		c.Remove(b + "/enigma2settingsbackup.tar.gz.e2s-part")
		return "", errors.New("přenos zálohy se přerušil")
	}
	if o, _ := box.Prikaz(`B="` + b + `"; if tar -tzf "$B/enigma2settingsbackup.tar.gz.e2s-part" etc/enigma2/settings >/dev/null 2>&1; then
[ -f "$B/enigma2settingsbackup.tar.gz" ] && mv -f "$B/enigma2settingsbackup.tar.gz" "$B/$(date +%Y%m%d-%H%M%S)-enigma2settingsbackup.tar.gz"
mv -f "$B/enigma2settingsbackup.tar.gz.e2s-part" "$B/enigma2settingsbackup.tar.gz" && echo OK; else rm -f "$B/enigma2settingsbackup.tar.gz.e2s-part"; fi`); !strings.Contains(o, "OK") {
		return "", errors.New("soubor není platná záloha nastavení (chybí etc/enigma2/settings)")
	}
	kopiePLi(distro, disk, b+"/enigma2settingsbackup.tar.gz", nil)
	kopieViX(distro, model, disk, b+"/enigma2settingsbackup.tar.gz", nil)
	return "Záloha je uložená v " + b + " jako aktuální.", nil
}

const obnovaTmp = "/tmp/e2s-obnova-enigma2settingsbackup.tar.gz"

// ObnovZPC: záloha nastavení z počítače do /tmp přijímače a hned obnova (bez disku)
func ObnovZPC(r io.Reader, pluginy bool) error {
	c, err := box.SFTP()
	if err != nil {
		return err
	}
	hl := make([]byte, 2)
	if n, _ := io.ReadFull(r, hl); n < 2 || hl[0] != 0x1f || hl[1] != 0x8b {
		return errors.New("soubor není záloha nastavení (enigma2settingsbackup.tar.gz)")
	}
	f, err := c.Create(obnovaTmp)
	if err != nil {
		return errors.New("zálohu nejde nahrát do přijímače: " + err.Error())
	}
	f.Write(hl)
	_, err = io.Copy(f, io.LimitReader(r, 200<<20))
	f.Close()
	if err != nil {
		c.Remove(obnovaTmp)
		return errors.New("přenos zálohy se přerušil")
	}
	return ObnovNastaveni(obnovaTmp, pluginy)
}

// SmazNastaveni smaže zálohu nastavení.
func SmazNastaveni(cesta string) error {
	if !reNast.MatchString(cesta) || strings.Contains(cesta, "..") {
		return errors.New("neplatná cesta")
	}
	if o, _ := box.Prikaz("rm -f '" + cesta + "' && echo OK"); !strings.Contains(o, "OK") {
		return errors.New("zálohu nejde smazat")
	}
	return nil
}

// ObnovNastaveni: obnova do běžícího systému jako FastRestore – zastavit GUI, rozbalit (bez blacklistu), práva,
// uživatelé, případně doinstalovat pluginy, restart přijímače.
func ObnovNastaveni(cesta string, pluginy bool) error {
	if cesta != obnovaTmp && (!reNast.MatchString(cesta) || strings.Contains(cesta, "..")) {
		return errors.New("neplatná cesta")
	}
	if box.Nahrava() {
		return errors.New("přijímač právě nahrává, obnov nastavení až po skončení nahrávání")
	}
	if !Uloha.Zacni() {
		return errors.New("jiná práce s image už běží")
	}
	go func() { Uloha.Konec(obnov(cesta, pluginy, Uloha)) }()
	return nil
}

func obnov(cesta string, pluginy bool, p *prubeh.Prubeh) error {
	p.Krok("Zastavuji GUI a obnovuji nastavení…", 20)
	o, _ := box.Prikaz(`Z='` + cesta + `'; tar -tzf "$Z" etc/enigma2/settings >/dev/null 2>&1 || { echo NEPLATNA; exit 0; }
BL=$(python3 - <<'PY' 2>/dev/null
` + pyScf + `print(" ".join("--exclude=" + x for x in S.BLACKLISTED))
PY
)
RS=$(python3 - <<'PY' 2>/dev/null
` + pyScf + `print(S.MANDATORY_RIGHTS)
PY
)
` + box.ZastavGUI + `
tar -C / -xzf "$Z" $BL 2>/dev/null; [ -n "$RS" ] && eval "$RS" >/dev/null 2>&1
python3 - <<'PY' >/dev/null 2>&1
` + pyScf + `S.restoreUserDB()
PY
echo HOTOVO; wc -w < /tmp/installed-list.txt 2>/dev/null`)
	if strings.Contains(o, "NEPLATNA") {
		return errors.New("soubor není platná záloha nastavení")
	}
	if !strings.Contains(o, "HOTOVO") {
		box.Prikaz("init 3")
		return errors.New("obnova se nepovedla: " + box.Zkrat(o))
	}
	p.Zapis("Nastavení je obnovené.")
	if pluginy {
		p.Krok("Doinstalovávám pluginy ze zálohy (opkg)…", 50)
		o, _ := box.Prikaz(box.CekejNaOpkg + `opkg update >/dev/null 2>&1
for f in $(cat /tmp/installed-list.txt 2>/dev/null); do case "$f" in *-feed-*) opkg --force-overwrite install "$f" >/dev/null 2>&1;; esac; done; opkg update >/dev/null 2>&1
P=""; for f in $(cat /tmp/installed-list.txt 2>/dev/null); do case "$f" in *-feed-*) ;; *) P="$P $f";; esac; done
[ -n "$P" ] && opkg --force-overwrite install $P 2>&1 | tail -n 5; echo KONEC`)
		p.Zapis("Pluginy: " + box.Zkrat(strings.ReplaceAll(strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(o), "KONEC")), "\n", " · ")))
	}
	p.Krok("Restartuji přijímač…", 95)
	box.Prikaz("sync; (sleep 2; reboot) >/dev/null 2>&1 </dev/null &")
	p.Zapis("Přijímač se restartuje s obnoveným nastavením. Po naběhnutí se připoj znovu (heslo root se obnovou nemění).")
	return nil
}

// priznakObnovy: příznaky pro FastRestore v nově nahraném image (/media/<disk>/images/config/settings + plugins).
func priznakObnovy(disk string, pluginy bool) error {
	druh := "noplugins"
	if pluginy {
		druh = "plugins"
	}
	o, _ := box.Prikaz(`ls /media/*/backup_*/enigma2settingsbackup.tar.gz >/dev/null 2>&1 || { echo ZADNA; exit 0; }
mkdir -p '` + disk + `/images/config' && rm -f '` + disk + `/images/config/plugins' '` + disk + `/images/config/noplugins' && touch '` + disk + `/images/config/settings' '` + disk + `/images/config/` + druh + `' && echo OK`)
	if strings.Contains(o, "ZADNA") {
		return errors.New("v přijímači není záloha nastavení – nejdřív ji vytvoř (Záloha nastavení a pluginů)")
	}
	if !strings.Contains(o, "OK") {
		return errors.New("příznaky obnovy nejde zapsat")
	}
	return nil
}
