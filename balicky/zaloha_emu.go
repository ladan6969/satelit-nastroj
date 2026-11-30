package balicky

// Záloha nastavení softcamu do počítače (28. 11. 2026, uživatel: „možnost uložit softcam nastavení do pc“): všechny
// nalezené složky OSCamu/NCamu (oscam.conf, oscam.server, oscam.user, SoftCam.Key…) do jednoho ZIPu s plnou cestou
// (etc/tuxbox/config/oscam/oscam.server), obnova ze ZIPu zpět na stejná místa – i do čerstvého image.

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"path"
	"regexp"
	"sort"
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

var preskocenoObnova []string // soubory ze zálohy, které se softcamem nesouvisí (poslední obnova)

type souborObnovy struct {
	cesta string
	data  []byte
}

// rozeberZalohuEmu ověří celý ZIP dřív, než se cokoli zapíše
// cil: zvolená složka softcamu – soubory bez cesty nebo v jiné složce ZIPu jdou rovnou do ní (obyčejný ZIP souborů
// OSCamu, uživatel 28. 11.: „ZIP obsahuje soubor mimo složky softcamu (blacklist)“)
func rozeberZalohuEmu(data []byte, povolene []string, cil string) ([]souborObnovy, error) {
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, errors.New("soubor není ZIP se zálohou softcamu")
	}
	preskocenoObnova = nil
	var out []souborObnovy
	var celkem int64
	for _, f := range z.File {
		if f.FileInfo().IsDir() || f.Name == "E2STUDIO-SOFTCAM.txt" {
			continue
		}
		cesta := "/" + strings.TrimPrefix(path.Clean("/"+f.Name), "/")
		dir, jm := path.Split(cesta)
		dir = strings.TrimSuffix(dir, "/")
		if strings.Contains(f.Name, "..") || !reSoubor.MatchString(jm) {
			return nil, fmt.Errorf("ZIP obsahuje soubor s nepovoleným názvem (%s)", f.Name)
		}
		if !patriSoftcamu(dir, jm) { // starší záloha z E2 Studia mohla obsahovat i soubory Enigmy (blacklist, settings…)
			preskocenoObnova = append(preskocenoObnova, f.Name)
			continue
		}
		if dir == "" || !box.PlatnaSlozka(dir) || !povolenaSlozka(dir, povolene) {
			if cil == "" {
				return nil, fmt.Errorf("soubor %s v ZIPu nemá cestu do složky softcamu – v „Obnovit do“ vyber složku OSCamu, kam ho dát", f.Name)
			}
			cesta = cil + "/" + jm
		}
		if f.UncompressedSize64 > maxSouborEmu {
			return nil, fmt.Errorf("soubor %s je na konfiguraci moc velký", f.Name)
		}
		r, err := f.Open()
		if err != nil {
			return nil, errors.New("ZIP je poškozený")
		}
		b, err := io.ReadAll(io.LimitReader(r, maxSouborEmu+1))
		r.Close()
		if err != nil || len(b) > maxSouborEmu {
			return nil, errors.New("ZIP je poškozený")
		}
		celkem += int64(len(b))
		if celkem > maxZipEmu {
			return nil, errors.New("záloha je moc velká")
		}
		out = append(out, souborObnovy{cesta, b})
	}
	if len(out) == 0 {
		for _, x := range preskocenoObnova { // záloha seznamu kanálů vybraná omylem (uživatel 28. 11.)
			if b := path.Base(x); b == "lamedb" || b == "lamedb5" || b == "bouquets.tv" {
				return nil, errors.New("tohle je záloha seznamu kanálů (kanaly-….zip) – obnovíš ji v Editoru kanálů → Obnovit z počítače. Záloha softcamu se jmenuje softcam-….zip")
			}
		}
		return nil, errors.New("v ZIPu nejsou žádné soubory softcamu")
	}
	sort.Slice(out, func(i, j int) bool { return out[i].cesta < out[j].cesta })
	return out, nil
}

func povolenaSlozka(dir string, povolene []string) bool {
	for _, p := range povolene {
		if dir == p || strings.HasPrefix(dir, p+"/") {
			return true
		}
	}
	return false
}

// ObnovEmu zapíše soubory ze ZIPu na jejich místa; přepisovaný soubor se předtím uloží jako .pred-e2studio
// (jen když tam ještě není – drží původní stav před prvním zásahem programu).
// cil: složka, do které jde konfigurace ze zálohy (soubory ze složky s oscam.conf/ncam.conf) – jinak na původní místa.
// Záloha z jiného přijímače nebo jiné verze OSCamu mívá jinou složku (…/oscam × …/oscam-stable) a běžící OSCam by
// obnovené soubory neviděl (uživatel 28. 11.: „neukazuje soubory ze zálohy, ale staré“).
func ObnovEmu(data []byte, cil string) (string, error) {
	if len(data) > maxZipEmu {
		return "", errors.New("záloha je moc velká")
	}
	povolene := append([]string{}, obnovaPovoleno...)
	znamCil := cil == ""
	if sl, err := Konfigurace(); err == nil {
		for _, s := range sl {
			povolene = append(povolene, s.Cesta)
			if s.Cesta == cil {
				znamCil = true
			}
		}
	}
	// OBNOVA_CIL_V1 (29. 11. 2026, uživatel: „openpli nejde rozbalit záloha oscam – neznámá cílová složka“): nabídka
	// „Obnovit do“ v okně zůstávala z předchozího přijímače/image, když nový žádnou konfiguraci neměl. Okno ji teď
	// vždy přestaví; složku, kterou OSCam v tomto přijímači nepoužívá, dál nepřijmout (konfigurace by skončila jinde).
	if !znamCil {
		return "", errors.New("složka " + cil + " v přijímači není složkou softcamu – načti seznam znovu tlačítkem Obnovit a vyber složku z něj, nebo „původní místa ze zálohy“")
	}
	soub, err := rozeberZalohuEmu(data, povolene, cil)
	if err != nil {
		return "", err
	}
	if cil != "" { // záloha s cestami z jiné složky OSCamu (…/oscam × …/oscam-stable): její složku přesměrovat do zvolené
		hlavni := ""
		for _, s := range soub {
			if j := path.Base(s.cesta); (j == "oscam.conf" || j == "ncam.conf") && path.Dir(s.cesta) != cil {
				hlavni = path.Dir(s.cesta)
			}
		}
		for i := range soub {
			if hlavni != "" && path.Dir(soub[i].cesta) == hlavni {
				soub[i].cesta = cil + "/" + path.Base(soub[i].cesta)
			}
		}
	}
	videno := map[string]bool{}
	for _, s := range soub {
		if videno[s.cesta] {
			return "", errors.New("ZIP obsahuje " + path.Base(s.cesta) + " víckrát – nevím, který použít")
		}
		videno[s.cesta] = true
	}
	c, err := box.SFTP()
	if err != nil {
		return "", err
	}
	slozky := map[string]bool{}
	for _, s := range soub {
		dir := path.Dir(s.cesta)
		if !slozky[dir] {
			if o, _ := box.Prikaz(`mkdir -p "` + dir + `" && echo OK`); !strings.Contains(o, "OK") {
				return "", errors.New("v přijímači nejde vytvořit složka " + dir)
			}
			slozky[dir] = true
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
			return "", errors.New("přenos souboru " + s.cesta + " se přerušil")
		}
		if o, _ := box.Prikaz(`mv -f "` + tmp + `" "` + s.cesta + `" && echo OK`); !strings.Contains(o, "OK") {
			return "", errors.New("soubor " + s.cesta + " nejde uložit")
		}
	}
	box.Prikaz("sync")
	d := []string{}
	for x := range slozky {
		d = append(d, x)
	}
	sort.Strings(d)
	t := fmt.Sprintf("Obnoveno %d souborů do %s. Přepsané soubory mají zálohu .pred-e2studio. Změny se projeví po restartu softcamu.", len(soub), strings.Join(d, ", "))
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
