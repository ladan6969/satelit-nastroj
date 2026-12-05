package balicky

// Záloha nastavení softcamu do počítače (28. 11. 2026, uživatel: „možnost uložit softcam nastavení do pc“): všechny
// nalezené složky OSCamu/NCamu (oscam.conf, oscam.server, oscam.user, SoftCam.Key…) do jednoho ZIPu s plnou cestou
// (etc/tuxbox/config/oscam/oscam.server), obnova ze ZIPu zpět na stejná místa – i do čerstvého image.

import (
	"archive/zip"
	"bytes"
	"crypto/md5"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"satelit-nastroj/box"
)

const (
	maxSouborEmu = 4 << 20  // jeden soubor konfigurace
	maxZipEmu    = 40 << 20 // celý ZIP
)

// složky, kam smí obnova zapisovat i bez nalezeného emulátoru (čerstvý image)
var obnovaPovoleno = []string{"/etc/tuxbox/config", "/usr/keys", "/var/keys", "/var/tuxbox/config", "/etc/tuxbox"}

// ZalohaEmu sestaví ZIP se všemi soubory konfigurace emulátorů; vrací data a jméno souboru.
func ZalohaEmu() ([]byte, string, error) {
	sl, err := Konfigurace()
	if err != nil {
		return nil, "", err
	}
	if len(sl) == 0 {
		return nil, "", errors.New("konfigurace OSCamu ani NCamu se v přijímači nenašla")
	}
	c, err := box.SFTP()
	if err != nil {
		return nil, "", err
	}
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	pocet := 0
	popis := "Záloha nastavení softcamu z E2 Studia\nVytvořeno: " + time.Now().Format("2. 1. 2006 15:04") + "\n\n"
	for _, s := range sl {
		popis += s.Cesta + map[bool]string{true: " (běžel)", false: ""}[s.Bezi] + "\n"
		for _, f := range s.Soubory {
			if prubezny(f) || !patriSoftcamu(s.Cesta, f) {
				continue
			}
			cesta := s.Cesta + "/" + f
			r, err := c.Open(cesta)
			if err != nil {
				continue
			}
			data, err := io.ReadAll(io.LimitReader(r, maxSouborEmu+1))
			r.Close()
			if err != nil || len(data) > maxSouborEmu {
				continue // log nebo jiný velký soubor do zálohy nepatří
			}
			st, _ := c.Stat(cesta)
			h := &zip.FileHeader{Name: strings.TrimPrefix(cesta, "/"), Method: zip.Deflate}
			if st != nil {
				h.Modified = st.ModTime()
			}
			w, err := z.CreateHeader(h)
			if err != nil {
				return nil, "", err
			}
			w.Write(data)
			popis += "  " + f + "\n"
			pocet++
		}
	}
	if pocet == 0 {
		return nil, "", errors.New("soubory konfigurace nejdou přečíst")
	}
	if w, err := z.Create("E2STUDIO-SOFTCAM.txt"); err == nil {
		w.Write([]byte(popis))
	}
	if err := z.Close(); err != nil {
		return nil, "", err
	}
	host, _ := box.Prikaz("cat /etc/hostname 2>/dev/null")
	host = strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' {
			return r
		}
		return -1
	}, strings.TrimSpace(host))
	if host == "" {
		host = "prijimac"
	}
	return b.Bytes(), "softcam-" + host + "-" + time.Now().Format("2006-01-02_1504") + ".zip", nil
}

// jeSoftcam: soubor patří softcamu – ve společných složkách (/etc, /etc/enigma2…) se zálohuje a obnovuje jen takový
// (uživatel 28. 11.: záloha z E2 Studia obsahovala blacklist a další soubory Enigmy z /etc/enigma2)
var reSoftcamSoubor = regexp.MustCompile(`(?i)^(oscam\..+|ncam\..+|cccam\..+|softcam\.key|constant\.cw|.+\.srvid2?|.+\.keys?|wicardd\.conf|mg_cfg|newcamd\.list|cardservproxy\.xml|gbox_cfg|cwshare\.cfg)$`)

// vlastniSlozka: složka jen pro softcam (všechno v ní patří k němu)
func vlastniSlozka(d string) bool {
	return strings.HasPrefix(d, "/etc/tuxbox/config/") || d == "/usr/keys" || d == "/var/keys" || strings.Contains(strings.ToLower(path.Base(d)), "oscam") || strings.Contains(strings.ToLower(path.Base(d)), "ncam")
}

func patriSoftcamu(d, jm string) bool { return vlastniSlozka(d) || reSoftcamSoubor.MatchString(jm) }

// prubezny: soubory, které si OSCam/NCam za běhu přepisuje sám (cache, statistiky) – do zálohy nepatří
func prubezny(f string) bool {
	l := strings.ToLower(f)
	return strings.HasSuffix(l, ".ccache") || strings.HasSuffix(l, ".emmstat") || strings.HasSuffix(l, ".log") || strings.HasSuffix(l, ".pid") || strings.HasSuffix(l, ".e2s-part")
}

var preskocenoObnova []string // soubory ze zálohy, které se softcamem nesouvisí (poslední rozbor)

type souborObnovy struct {
	cesta   string // kam se zapíše
	puvodni string // cesta v archivu
	data    []byte
	bin     bool // program emulátoru / spouštěcí skript (chmod 755)
	ipk     bool // balík emulátoru (nainstaluje se přes opkg – v záloze OpenATV bývá v home/root)
}

const (
	maxArchivEmu = 2 << 30  // celý archiv (záloha image stovky MB; čte se ze souboru, ne do paměti)
	maxBinEmu    = 40 << 20 // jeden program emulátoru
	maxBinCelkem = 200 << 20
)

// ZALOHA_ARCHIVY_V1: programy emulátorů ze zálohy – ve společných složkách jen známá jména, ve složkách softcamů vše
var (
	binSlozky     = []string{"/usr/bin", "/usr/softcams", "/usr/camd", "/usr/emu", "/var/bin", "/var/emu", "/etc/init.d"}
	reEmuBin      = regexp.MustCompile(`(?i)^(oscam|ncam|cccam|mgcamd|wicardd|gbox|doscam|revcam|camd3|newcs|mbox|vizcam|ultracam|hypercam|evocamd|sbox|cardserver)[a-z0-9._+-]*$`)
	reInitSoftcam = regexp.MustCompile(`^(softcam|cardserver)\.[A-Za-z0-9._+-]+$`) // softcam.None = prázdné místo v image, vyřazeno v binSoubor
	reIpkEmu      = regexp.MustCompile(`(?i)^[A-Za-z0-9._+-]*(softcam|oscam|ncam|cccam|mgcamd|wicardd|gbox)[A-Za-z0-9._+-]*\.ipk$`)
)

// soubor, který patří softcamu, ať je v záloze kdekoli (moje/oscam.user) – obecné *.key ne (/etc/ssl/private/…)
var reJistySoftcam = regexp.MustCompile(`(?i)^(oscam\..+|ncam\..+|cccam\..+|softcam\.key|constant\.cw)$`)

func binSoubor(dir, jm string) bool {
	switch dir {
	case "/usr/bin", "/var/bin":
		return reEmuBin.MatchString(jm) && !strings.Contains(jm, ".conf") && !strings.Contains(jm, ".server") && !strings.Contains(jm, ".user")
	case "/etc/init.d":
		return reInitSoftcam.MatchString(jm) && !strings.HasSuffix(jm, ".None")
	case "/usr/softcams", "/usr/camd", "/usr/emu", "/var/emu":
		return true
	}
	return false
}

// softcamovaSlozka: složka ze zálohy, jejíž soubory smí jít do zvolené složky softcamu (…/oscam → …/oscam-stable)
func softcamovaSlozka(d string) bool {
	if d == "" || vlastniSlozka(d) {
		return true
	}
	b := strings.ToLower(path.Base(d))
	return strings.Contains(b, "cam") || strings.Contains(b, "keys") || strings.Contains(b, "softcam")
}

// rozeberZalohuEmu ověří celou zálohu dřív, než se cokoli zapíše (ZIP, RAR, TAR, TAR.GZ, TAR.BZ2; i zabalená do dalšího archivu)
// cil: zvolená složka softcamu – soubory bez cesty nebo ze složky jiného softcamu jdou rovnou do ní (obyčejný ZIP souborů
// OSCamu, uživatel 28. 11.: „ZIP obsahuje soubor mimo složky softcamu (blacklist)“)
func rozeberZalohuEmu(data []byte, povolene []string, cil string) ([]souborObnovy, error) {
	return rozeberZalohu(func(f func(polozkaArchivu) error) error { return projdiData(data, f) }, povolene, cil)
}

// cilPozdeji: náhled ještě nezná cílovou složku – soubory bez cesty dostanou tuhle předponu a složka se dosadí při obnově
const cilPozdeji = "/@cil@"

var imgUbi bool // v záloze je image ve formátu UBI/JFFS2 (rootfs.ubi…), který rozbalit neumím

func rozeberZalohu(projdi func(func(polozkaArchivu) error) error, povolene []string, cil string) ([]souborObnovy, error) {
	preskocenoObnova, imgUbi = nil, false
	out, err := rozeberArchiv(projdi, povolene, cil, 0)
	if err != nil {
		return nil, err
	}
	if len(out) == 0 && imgUbi {
		return nil, errors.New("záloha image má systém ve formátu UBI (rootfs.ubi / .nfi), ten rozbalit neumím – najdi v počítači zálohu nastavení (enigma2settingsbackup.tar.gz) nebo zálohu image s rootfs.tar.bz2")
	}
	if len(out) == 0 {
		for _, x := range preskocenoObnova { // záloha seznamu kanálů vybraná omylem (uživatel 28. 11.)
			if b := path.Base(x); b == "lamedb" || b == "lamedb5" || b == "bouquets.tv" {
				return nil, errors.New("tohle je záloha seznamu kanálů (kanaly-….zip) – obnovíš ji v Editoru kanálů → Obnovit z počítače. Záloha softcamu se jmenuje softcam-….zip")
			}
		}
		for _, x := range preskocenoObnova {
			if d := path.Dir("/" + strings.TrimPrefix(x, "/")); vlastniSlozka(d) || reSoftcamSoubor.MatchString(path.Base(x)) {
				if cil == "" {
					return nil, fmt.Errorf("soubor %s v záloze nemá cestu do složky softcamu – v „Obnovit do“ vyber složku OSCamu, kam ho dát", x)
				}
			}
		}
		return nil, errors.New("v záloze nejsou žádné soubory softcamu (nastavení ani programy emulátorů)")
	}
	// stejný soubor v záloze víckrát (Backup Manager OpenATV přidá oscam.conf jednou se složkou a jednou zvlášť) – platí poslední, jako při rozbalení
	posl := map[string]int{}
	for i, x := range out {
		posl[x.cesta] = i
	}
	var bez []souborObnovy
	for i, x := range out {
		if posl[x.cesta] == i {
			bez = append(bez, x)
		}
	}
	sort.SliceStable(bez, func(i, j int) bool { return bez[i].cesta < bez[j].cesta })
	return bez, nil
}

// IMG_ZALOHA_V1 (uživatel: „najít emulátory a nastavení v img – a z něj pak obnovovat“): v záloze celého image (ZIP
// s gigablue/ue4k/rootfs.tar.bz2) i v záloze zabalené do dalšího archivu se vnořený archiv projde jako proud
var reVnoreny = regexp.MustCompile(`(?i)(rootfs|backup|setting|softcam|oscam|ncam|cccam|zaloh|image)`)
var reUbi = regexp.MustCompile(`(?i)(^rootfs\.(ubi|bin|jffs2|img)$|\.nfi$|\.ubi$)`)

func rozeberArchiv(projdi func(func(polozkaArchivu) error) error, povolene []string, cil string, hloubka int) ([]souborObnovy, error) {
	var out []souborObnovy
	var celkem, celkemBin int64
	err := projdi(func(f polozkaArchivu) error {
		if f.slozka || f.jmeno == "E2STUDIO-SOFTCAM.txt" {
			return nil
		}
		jmeno := strings.TrimPrefix(strings.TrimPrefix(f.jmeno, "./"), "/")
		cesta := "/" + strings.TrimPrefix(path.Clean("/"+jmeno), "/")
		dir, jm := path.Split(cesta)
		dir = strings.TrimSuffix(dir, "/")
		if !strings.Contains(jmeno, "/") {
			dir = ""
		}
		if reIpkEmu.MatchString(jm) && len(jm) <= 160 && f.obycejny && !strings.Contains(jmeno, "..") && f.vel <= maxBinEmu { // jméno balíku bývá delší než 80 znaků
			b, err := f.cti(maxBinEmu)
			if err != nil {
				return errors.New("záloha je poškozená (" + jmeno + ")")
			}
			if celkemBin += int64(len(b)); celkemBin > maxBinCelkem {
				return errors.New("programů v záloze je moc (víc než 200 MB)")
			}
			out = append(out, souborObnovy{cesta: "ipk:" + jm, puvodni: jmeno, data: b, bin: true, ipk: true})
			return nil
		}
		if strings.Contains(jmeno, "..") || !reSoubor.MatchString(jm) || !f.obycejny {
			preskocenoObnova = append(preskocenoObnova, jmeno)
			return nil
		}
		if reUbi.MatchString(jm) {
			imgUbi = true
		}
		if hloubka == 0 && jeArchivJmeno(jm) && reVnoreny.MatchString(jmeno) && f.proud != nil {
			if rd, err := f.proud(); err == nil {
				o, err := rozeberArchiv(func(cb func(polozkaArchivu) error) error { return projdiProud(rd, cb) }, povolene, cil, 1)
				if c, ok := rd.(io.Closer); ok {
					c.Close()
				}
				if err == nil {
					for _, x := range o {
						if x.bin {
							if celkemBin += int64(len(x.data)); celkemBin > maxBinCelkem {
								return errors.New("programů v záloze je moc (víc než 200 MB)")
							}
						}
					}
					out = append(out, o...)
					return nil
				}
			}
		}
		if strings.HasSuffix(jm, ".pred-e2studio") { // stav před zásahem programu – nepřepisovat starším
			preskocenoObnova = append(preskocenoObnova, jmeno)
			return nil
		}
		if dir == "" && (reEmuBin.MatchString(jm) || reInitSoftcam.MatchString(jm)) && !reJistySoftcam.MatchString(jm) && f.vel <= maxBinEmu {
			// program nebo spouštěcí skript bez cesty (starší balíčky „oscam-11272“ + „cardserver.OSCam_11272“): podle obsahu
			b, err := f.cti(maxBinEmu)
			if err != nil {
				return errors.New("záloha je poškozená (" + jmeno + ")")
			}
			kam := ""
			if bytes.HasPrefix(b, []byte("\x7fELF")) && reEmuBin.MatchString(jm) {
				kam = "/usr/bin/" + jm
			} else if bytes.HasPrefix(b, []byte("#!")) && reInitSoftcam.MatchString(jm) {
				kam = "/etc/init.d/" + jm
			}
			if kam == "" {
				preskocenoObnova = append(preskocenoObnova, jmeno)
				return nil
			}
			if celkemBin += int64(len(b)); celkemBin > maxBinCelkem {
				return errors.New("programů v záloze je moc (víc než 200 MB)")
			}
			out = append(out, souborObnovy{cesta: kam, puvodni: jmeno, data: b, bin: true})
			return nil
		}
		if dir != "" && binSoubor(dir, jm) {
			if f.vel > maxBinEmu {
				preskocenoObnova = append(preskocenoObnova, jmeno)
				return nil
			}
			b, err := f.cti(maxBinEmu)
			if err != nil {
				return errors.New("záloha je poškozená (" + jmeno + ")")
			}
			if celkemBin += int64(len(b)); celkemBin > maxBinCelkem {
				return errors.New("programů v záloze je moc (víc než 200 MB)")
			}
			out = append(out, souborObnovy{cesta: cesta, puvodni: jmeno, data: b, bin: true})
			return nil
		}
		if !patriSoftcamu(dir, jm) || prubezny(jm) || !znameMisto(dir, jm, povolene) { // soubory Enigmy (blacklist, settings…), cache a statistiky OSCamu
			preskocenoObnova = append(preskocenoObnova, jmeno)
			return nil
		}
		if dir == "" || !box.PlatnaSlozka(dir) || !povolenaSlozka(dir, povolene) {
			if cil == "" || !softcamovaSlozka(dir) && !reJistySoftcam.MatchString(jm) {
				preskocenoObnova = append(preskocenoObnova, jmeno)
				return nil
			}
			cesta = cil + "/" + jm
		}
		if f.vel > maxSouborEmu {
			return fmt.Errorf("soubor %s je na konfiguraci moc velký", jmeno)
		}
		b, err := f.cti(maxSouborEmu)
		if err != nil {
			return errors.New("záloha je poškozená (" + jmeno + ")")
		}
		if celkem += int64(len(b)); celkem > maxZipEmu {
			return errors.New("záloha je moc velká")
		}
		out = append(out, souborObnovy{cesta: cesta, puvodni: jmeno, data: b})
		return nil
	})
	return out, err
}

// ZALOHA_SKUPINY_V1 (uživatel: „21 souborů bez výběru“, ladan.cz/837.png – v záloze image i etc/ppanels): soubor se jménem softcamu
// mimo složky softcamů bere jen z míst, kde ho emulátory čtou (CCcam.xml v /etc/ppanels je nastavení panelu, ne CCcamu)
var znamaMista = map[string]bool{"": true, "/etc": true, "/var/etc": true, "/etc/tuxbox": true, "/etc/tuxbox/config": true, "/var/tuxbox/config": true, "/usr/keys": true, "/var/keys": true}
var reNeKonf = regexp.MustCompile(`(?i)\.(xml|png|jpg|py|pyc|pyo|sh|html?|js|css|so|ipk|mo|po)$`)

func znameMisto(dir, jm string, povolene []string) bool {
	if vlastniSlozka(dir) || znamaMista[dir] {
		return true
	}
	for _, p := range povolene {
		if dir == p {
			return true
		}
	}
	// moje/oscam.user z ručně zabaleného ZIPu – jen mělká složka (ukázkové oscam.conf hluboko v pluginech image nebrat)
	return reJistySoftcam.MatchString(jm) && !reNeKonf.MatchString(jm) && (softcamovaSlozka(dir) || strings.Count(dir, "/") <= 1)
}

// povolenaSlozka: složka softcamu (i podsložky) nebo přesně nalezená složka konfigurace (/etc s CCcam.cfg – ale ne /etc/ssl…)
func povolenaSlozka(dir string, povolene []string) bool {
	for _, p := range povolene {
		if dir == p || strings.HasPrefix(dir, p+"/") && vlastniSlozka(dir) {
			return true
		}
	}
	return false
}

// ── dvoukrokový postup okna: načíst zálohu (náhled obsahu) → obnovit vybrané ──

// ObsahZalohy: co se v záloze našlo (náhled před obnovou)
type ObsahZalohy struct {
	Id         string
	Jmeno      string
	Polozky    []PolozkaZalohy
	Preskoceno int
	Ukazka     []string // pár přeskočených pro představu
}

// PolozkaZalohy: jeden soubor zálohy v náhledu; Emu = skupina v okně (emulátor, ke kterému patří; "" = společné)
type PolozkaZalohy struct {
	Id    int
	Emu   string
	Druh  string // konf | program | skript | balik
	Cesta string // cesta v záloze (nastavení) / kam se zapíše (program, skript) / jméno balíku
	Vel   int
	Ok    bool   // jde použít v tomto přijímači
	Duvod string // proč ne / co je to
}

// rodina emulátoru podle jména (oscam-stable → oscam, CCcam-2.3.9 → cccam)
func rodinaEmu(x string) string {
	l := strings.ToLower(x)
	for _, r := range []string{"oscam", "ncam", "cccam", "mgcamd", "wicardd", "gbox", "doscam", "revcam", "newcs", "mbox", "vizcam", "ultracam", "hypercam", "evocamd", "sbox", "camd3"} {
		if strings.HasPrefix(l, r) {
			return r
		}
	}
	return ""
}

// jmenoEmu: k jakému emulátoru soubor patří – vlastní jméno (program, skript, balík, složka nastavení) nebo jen rodina (CCcam.cfg, mg_cfg)
func jmenoEmu(s souborObnovy) string {
	if s.ipk {
		j := strings.TrimPrefix(s.cesta, "ipk:")
		j = strings.TrimPrefix(strings.TrimPrefix(j, "enigma2-plugin-softcams-"), "enigma2-plugin-softcam-")
		if i := strings.Index(j, "_"); i > 0 {
			j = j[:i]
		}
		return j
	}
	if s.bin {
		j := path.Base(s.cesta)
		if path.Dir(s.cesta) == "/etc/init.d" {
			j = j[strings.Index(j, ".")+1:]
		}
		return j
	}
	d := path.Dir("/" + strings.TrimPrefix(s.puvodni, "/"))
	if b := path.Base(d); vlastniSlozka(d) && b != "config" && b != "keys" && b != "/" {
		return b
	}
	jm := strings.ToLower(path.Base(s.puvodni))
	switch {
	case strings.HasPrefix(jm, "cccam"):
		return "cccam"
	case jm == "mg_cfg" || jm == "newcamd.list" || jm == "ignore.list" || jm == "priority.list" || jm == "replace.list" || jm == "cccamd.list":
		return "mgcamd"
	case jm == "wicardd.conf":
		return "wicardd"
	case jm == "gbox_cfg" || jm == "cwshare.cfg":
		return "gbox"
	case strings.HasPrefix(jm, "oscam."):
		return "oscam"
	case strings.HasPrefix(jm, "ncam."):
		return "ncam"
	}
	return "" // SoftCam.Key, constant.cw, *.srvid… – společné všem
}

// skupinyEmu: každému souboru skupinu podle emulátorů v záloze (rodina → jediný emulátor té rodiny; složka oscam → oscam-stable…)
func skupinyEmu(soub []souborObnovy) []string {
	jm := make([]string, len(soub))
	emu := map[string]bool{}
	for i, s := range soub {
		jm[i] = jmenoEmu(s)
		if s.bin && jm[i] != "" {
			emu[jm[i]] = true
		}
	}
	for i, j := range jm {
		if j == "" || emu[j] {
			continue
		}
		r, kand := rodinaEmu(j), []string{}
		for e := range emu {
			if r != "" && rodinaEmu(e) == r {
				kand = append(kand, e)
			}
		}
		if len(kand) == 1 {
			jm[i] = kand[0]
		} else {
			for _, e := range kand { // oscam-emu → oscam-emu-11228 apod.: nejdelší společný začátek
				if strings.HasPrefix(strings.ToLower(e), strings.ToLower(j)) || strings.HasPrefix(strings.ToLower(j), strings.ToLower(e)) {
					jm[i] = e
				}
			}
		}
	}
	return jm
}

var nactena struct {
	id    string
	jmeno string
	soub  []souborObnovy // rozebraná záloha (obnova už nic znovu nerozbaluje – image se rozbaluje i minutu)
	presk []string
}

// kontrolaBin: jde program spustit v přijímači? (skript a balík ano, ELF jen pro stejný procesor – elfStroj jako u nahrání z PC)
func kontrolaBin(s souborObnovy, uname string) (bool, string) {
	if s.ipk {
		return true, "balík – nainstaluje se přes opkg"
	}
	if bytes.HasPrefix(s.data, []byte("#!")) {
		return true, "spouštěcí skript"
	}
	arch, sedi, err := elfStroj(s.data, uname)
	if err != nil {
		return false, "není program ani skript"
	}
	if uname != "" && !sedi {
		return false, "pro jiný procesor (" + arch + ", přijímač má " + uname + ")"
	}
	return true, arch
}

func unamePrijimace() string { u, _ := box.Prikaz("uname -m"); return strings.TrimSpace(u) }

// NactiZalohu rozebere zálohu a ukáže, co v ní je; obnova pak přes ObnovZalohu se stejným Id
func NactiZalohu(ra io.ReaderAt, size int64, jmeno string) (*ObsahZalohy, error) {
	if size > maxArchivEmu {
		return nil, errors.New("záloha je moc velká (max. 2 GB)")
	}
	povolene := povoleneSlozky()
	soub, err := rozeberZalohu(func(f func(polozkaArchivu) error) error { return projdiArchiv(ra, size, f) }, povolene, cilPozdeji)
	if err != nil {
		return nil, err
	}
	o := &ObsahZalohy{Id: strconv.FormatInt(time.Now().UnixNano(), 36), Jmeno: jmeno, Preskoceno: len(preskocenoObnova)}
	cpu := unamePrijimace()
	sk := skupinyEmu(soub)
	for i, s := range soub {
		p := PolozkaZalohy{Id: i, Emu: sk[i], Druh: "konf", Cesta: s.puvodni, Vel: len(s.data), Ok: true}
		if s.bin {
			p.Ok, p.Duvod = kontrolaBin(s, cpu)
			p.Cesta, p.Druh = s.cesta, "program"
			if s.ipk {
				p.Cesta, p.Druh = strings.TrimPrefix(s.cesta, "ipk:"), "balik"
			} else if path.Dir(s.cesta) == "/etc/init.d" {
				p.Druh = "skript"
			}
		}
		o.Polozky = append(o.Polozky, p)
	}
	for i, x := range preskocenoObnova {
		if i == 6 {
			o.Ukazka = append(o.Ukazka, "…")
			break
		}
		o.Ukazka = append(o.Ukazka, path.Base(x))
	}
	nactena.id, nactena.jmeno, nactena.soub, nactena.presk = o.Id, jmeno, soub, preskocenoObnova
	return o, nil
}

// ZalohyVPrijimaci: zálohy na discích přijímače (Backup Manager, AutoBackup, zálohy image, softcam-….zip nahrané ručně)
func ZalohyVPrijimaci() ([]map[string]any, error) {
	o, err := box.Prikaz(`find /media -maxdepth 4 \( -path /media/net -o -path /media/autofs -o -path '/media/*/movie' -o -path '/media/*/picon' \) -prune -o -type f \( -iname '*.tar.gz' -o -iname '*.tgz' -o -iname '*.zip' -o -iname '*.rar' -o -iname '*.tar' -o -iname '*.tar.bz2' \) -print 2>/dev/null | grep -iE 'backup|softcam|oscam|ncam|cccam|setting|zaloh|/images/' | grep -viE 'picon' | head -60 | while read -r f; do stat -c '%s %Y %n' "$f"; done`)
	if err != nil {
		return nil, err
	}
	var out []map[string]any
	for _, r := range strings.Split(strings.TrimSpace(o), "\n") {
		p := strings.SplitN(r, " ", 3)
		if len(p) < 3 || !strings.HasPrefix(p[2], "/media/") {
			continue
		}
		v, _ := strconv.ParseInt(p[0], 10, 64)
		t, _ := strconv.ParseInt(p[1], 10, 64)
		if v > maxArchivEmu || v == 0 {
			continue
		}
		out = append(out, map[string]any{"cesta": p[2], "vel": v, "cas": t})
	}
	sort.Slice(out, func(i, j int) bool { return out[i]["cas"].(int64) > out[j]["cas"].(int64) })
	return out, nil
}

// NactiZalohuZPrijimace přečte zálohu z disku přijímače
func NactiZalohuZPrijimace(cesta string) (*ObsahZalohy, error) {
	if !strings.HasPrefix(cesta, "/media/") || strings.Contains(cesta, "..") || !jeArchivJmeno(cesta) {
		return nil, errors.New("neplatná cesta k záloze")
	}
	c, err := box.SFTP()
	if err != nil {
		return nil, err
	}
	r, err := c.Open(cesta)
	if err != nil {
		return nil, errors.New("zálohu " + cesta + " nejde otevřít")
	}
	defer r.Close()
	// přímé čtení po SFTP chodí po malých kouscích (image 135 MB přes 6 minut) → celý soubor najednou do dočasného souboru v PC
	t, err := os.CreateTemp("", "e2studio-zaloha-*")
	if err != nil {
		return nil, errors.New("v počítači nejde vytvořit dočasný soubor: " + err.Error())
	}
	defer os.Remove(t.Name())
	defer t.Close()
	n, err := r.WriteTo(t)
	if err != nil {
		return nil, errors.New("zálohu " + cesta + " nejde přečíst: " + err.Error())
	}
	return NactiZalohu(t, n, cesta)
}

func povoleneSlozky() []string {
	povolene := append([]string{}, obnovaPovoleno...)
	if sl, err := Konfigurace(); err == nil {
		for _, s := range sl {
			povolene = append(povolene, s.Cesta)
		}
	}
	return povolene
}

// ObnovZalohu: nastavení (konf) a vybrané programy (bin = cesty z náhledu) z naposledy načtené zálohy
func ObnovZalohu(id, cil string, vyber []int) (string, error) {
	if id == "" || id != nactena.id {
		return "", errors.New("záloha už není načtená – vyber ji znovu")
	}
	var soub []souborObnovy
	var bin []string
	videno := map[int]bool{}
	for _, i := range vyber {
		if i < 0 || i >= len(nactena.soub) || videno[i] {
			continue
		}
		videno[i] = true
		soub = append(soub, nactena.soub[i])
		if nactena.soub[i].bin {
			bin = append(bin, nactena.soub[i].cesta)
		}
	}
	if len(soub) == 0 {
		return "", errors.New("není vybráno nic k obnovení")
	}
	preskocenoObnova = nactena.presk
	return obnov(soub, cil, true, bin)
}

// ObnovEmu zapíše nastavení ze zálohy na jejich místa (bez programů); přepisovaný soubor se předtím uloží jako .pred-e2studio
// (jen když tam ještě není – drží původní stav před prvním zásahem programu).
func ObnovEmu(data []byte, cil string) (string, error) {
	if int64(len(data)) > maxArchivEmu { // int64: na 32bitovém Androidu se 2 GB do int nevejde (ANDROID_V1)
		return "", errors.New("záloha je moc velká")
	}
	vse, err := rozeberZalohuEmu(data, povoleneSlozky(), cilPozdeji)
	if err != nil {
		return "", err
	}
	return obnov(vse, cil, true, nil)
}

// cil: složka, do které jde konfigurace ze zálohy (soubory ze složky s oscam.conf/ncam.conf) – jinak na původní místa.
// Záloha z jiného přijímače nebo jiné verze OSCamu mívá jinou složku (…/oscam × …/oscam-stable) a běžící OSCam by
// obnovené soubory neviděl (uživatel 28. 11.: „neukazuje soubory ze zálohy, ale staré“).
func obnov(rozebrano []souborObnovy, cil string, konf bool, bin []string) (string, error) {
	povolene := povoleneSlozky()
	znamCil := cil == ""
	for _, p := range povolene[len(obnovaPovoleno):] {
		if p == cil {
			znamCil = true
		}
	}
	// OBNOVA_CIL_V1 (29. 11. 2026, uživatel: „openpli nejde rozbalit záloha oscam – neznámá cílová složka“): nabídka
	// „Obnovit do“ v okně zůstávala z předchozího přijímače/image, když nový žádnou konfiguraci neměl. Okno ji teď
	// vždy přestaví; složku, kterou OSCam v tomto přijímači nepoužívá, dál nepřijmout (konfigurace by skončila jinde).
	if !znamCil {
		return "", errors.New("složka " + cil + " v přijímači není složkou softcamu – načti seznam znovu tlačítkem Obnovit a vyber složku z něj, nebo „původní místa ze zálohy“")
	}
	vse := make([]souborObnovy, len(rozebrano)) // kopie – náhled zůstává pro další pokus s jinou složkou
	copy(vse, rozebrano)
	for i := range vse {
		if strings.HasPrefix(vse[i].cesta, cilPozdeji+"/") {
			if cil == "" {
				if konf {
					return "", fmt.Errorf("soubor %s v záloze nemá cestu do složky softcamu – v „Nastavení obnovit do“ vyber složku OSCamu, kam ho dát", vse[i].puvodni)
				}
				continue
			}
			vse[i].cesta = cil + strings.TrimPrefix(vse[i].cesta, cilPozdeji)
		}
	}
	chciBin := map[string]bool{}
	for _, b := range bin {
		chciBin[b] = true
	}
	cpu := unamePrijimace()
	var soub []souborObnovy
	for _, s := range vse {
		if s.bin {
			if !chciBin[s.cesta] {
				continue
			}
			if ok, d := kontrolaBin(s, cpu); !ok {
				return "", errors.New(path.Base(s.cesta) + " nejde použít: " + d)
			}
		} else if !konf {
			continue
		}
		soub = append(soub, s)
	}
	if len(soub) == 0 {
		return "", errors.New("není vybráno nic k obnovení")
	}
	if cil != "" { // záloha s cestami z jiné složky OSCamu (…/oscam × …/oscam-stable): její složku přesměrovat do zvolené
		hlavni := ""
		for _, s := range soub {
			if j := path.Base(s.cesta); !s.bin && (j == "oscam.conf" || j == "ncam.conf") && path.Dir(s.cesta) != cil {
				hlavni = path.Dir(s.cesta)
			}
		}
		for i := range soub {
			if hlavni != "" && !soub[i].bin && path.Dir(soub[i].cesta) == hlavni {
				soub[i].cesta = cil + "/" + path.Base(soub[i].cesta)
			}
		}
	}
	videno := map[string]bool{}
	for _, s := range soub {
		if videno[s.cesta] {
			return "", errors.New("záloha obsahuje " + path.Base(s.cesta) + " víckrát – nevím, který použít")
		}
		videno[s.cesta] = true
	}
	c, err := box.SFTP()
	if err != nil {
		return "", err
	}
	slozky := map[string]bool{}
	nKonf, nBin, stejne := 0, 0, 0
	var hlasky []string
	for _, s := range soub {
		if s.ipk || s.bin && path.Dir(s.cesta) == "/usr/bin" { // jako „Nahrát emulátor nebo .ipk z počítače“: opkg / seznam nahraných, verze
			jm := path.Base(s.cesta)
			if s.ipk {
				jm = strings.TrimPrefix(s.cesta, "ipk:")
				if len(jm) > 60 {
					jm = jm[:56] + ".ipk"
				}
			} else if o, _ := box.Prikaz(`md5sum "` + s.cesta + `" 2>/dev/null`); strings.HasPrefix(o, fmt.Sprintf("%x", md5.Sum(s.data))) {
				stejne++
				continue
			}
			z, err := Nahraj(jm, s.data)
			if err != nil {
				return "", errors.New(path.Base(s.puvodni) + ": " + err.Error())
			}
			hlasky = append(hlasky, path.Base(s.puvodni)+": "+z)
			nBin++
			continue
		}
		dir := path.Dir(s.cesta)
		if !slozky[dir] {
			if o, _ := box.Prikaz(`mkdir -p "` + dir + `" && echo OK`); !strings.Contains(o, "OK") {
				return "", errors.New("v přijímači nejde vytvořit složka " + dir)
			}
			slozky[dir] = true
		}
		if s.bin { // stejný program už tam je → nic nepřepisovat (flash je malý, záloha .pred-e2studio by byla zbytečná)
			if o, _ := box.Prikaz(`md5sum "` + s.cesta + `" 2>/dev/null`); strings.HasPrefix(o, fmt.Sprintf("%x", md5.Sum(s.data))) {
				stejne++
				continue
			}
		}
		box.Prikaz(`[ -f "` + s.cesta + `" ] && [ ! -f "` + s.cesta + `.pred-e2studio" ] && cp -p "` + s.cesta + `" "` + s.cesta + `.pred-e2studio"`)
		tmp := s.cesta + ".e2s-part"
		f, err := c.Create(tmp)
		if err != nil {
			return "", errors.New("soubor " + s.cesta + " nejde zapsat: " + err.Error())
		}
		_, err = f.Write(s.data)
		f.Close()
		if err != nil {
			c.Remove(tmp)
			return "", errors.New("přenos souboru " + s.cesta + " se přerušil (není plná paměť přijímače?)")
		}
		pr := ""
		if s.bin {
			pr = `chmod 755 "` + tmp + `" && `
		}
		if o, _ := box.Prikaz(pr + `mv -f "` + tmp + `" "` + s.cesta + `" && echo OK`); !strings.Contains(o, "OK") {
			return "", errors.New("soubor " + s.cesta + " nejde uložit")
		}
		if s.bin {
			nBin++
		} else {
			nKonf++
		}
	}
	box.Prikaz("sync")
	d := []string{}
	for x := range slozky {
		d = append(d, x)
	}
	sort.Strings(d)
	t := fmt.Sprintf("Obnoveno %d souborů nastavení", nKonf)
	if nBin > 0 || stejne > 0 {
		t += fmt.Sprintf(" a %d programů", nBin)
		if stejne > 0 {
			t += fmt.Sprintf(" (%d už v přijímači byly stejné)", stejne)
		}
	}
	if len(d) > 0 {
		t += " do " + strings.Join(d, ", ")
	}
	t += ". Přepsané soubory mají zálohu .pred-e2studio. Změny se projeví po restartu softcamu."
	for _, h := range hlasky {
		t += "\n" + h
	}
	if len(preskocenoObnova) > 0 {
		jm := []string{}
		for _, x := range preskocenoObnova {
			jm = append(jm, path.Base(x))
		}
		if len(jm) > 8 {
			jm = append(jm[:8], "…")
		}
		t += fmt.Sprintf(" Přeskočeno %d souborů, které se softcamem nesouvisí (%s).", len(preskocenoObnova), strings.Join(jm, ", "))
	}
	return t, nil
}

// SmazKonf smaže jeden soubor konfigurace (záloha .pred-e2studio zůstane, jde vrátit tlačítkem Vrátit původní).
func SmazKonf(c string) error {
	if !platnaKonf(c) {
		return errors.New("neplatný soubor")
	}
	o, _ := box.Prikaz(`[ -f "` + c + `" ] || { echo NENI; exit 0; }; [ -f "` + c + `.pred-e2studio" ] || cp -p "` + c + `" "` + c + `.pred-e2studio"; rm -f "` + c + `" && echo OK`)
	if strings.Contains(o, "NENI") {
		return errors.New("soubor už v přijímači není")
	}
	if !strings.Contains(o, "OK") {
		return errors.New("soubor nejde smazat")
	}
	return nil
}
