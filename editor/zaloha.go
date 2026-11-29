package editor

// Záloha a obnova seznamu kanálů z počítače (28. 11. 2026, uživatel: „editor kanálů – záloha a obnova z pc“).
// ZIP jako u běžných balíčků nastavení kanálů (Vhannibal, Morpheus…): lamedb, lamedb5, bouquets.*, userbouquet.*,
// blacklist, whitelist a satellites.xml naplocho. Obnova přijme i ZIP s jednou podsložkou. Před obnovou se současný
// seznam zabalí do přijímače (jen poslední), „Vrátit obnovu“ ho vrátí.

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

const zalohaObnovy = ".zaloha-pred-obnovou-kanalu.tar.gz"
const satPred = ".pred-obnovou-kanalu" // kopie satellites.xml před obnovou (vedle originálu)

var reSouborKanalu = regexp.MustCompile(`^(lamedb|lamedb5|bouquets\.(tv|radio)|userbouquet\.[A-Za-z0-9_.+-]{1,100}\.(tv|radio)|blacklist|whitelist|satellites\.xml)$`)

const maxKanaly = 30 << 20

// satellitesXML: v přijímači /etc/tuxbox, při zkouškách (SAT_ETC) vedle přehledů
func satellitesXML() string {
	if box.Etc() == "/etc/enigma2" {
		return "/etc/tuxbox/satellites.xml"
	}
	return box.Etc() + "/satellites.xml"
}

func cestaKanalu(jm string) string {
	if jm == "satellites.xml" {
		return satellitesXML()
	}
	return box.Etc() + "/" + jm
}

// ZalohaKanalu: ZIP se seznamem kanálů z přijímače
func ZalohaKanalu() ([]byte, string, error) {
	o, err := box.Prikaz("cd " + box.Etc() + " && ls -1 lamedb lamedb5 bouquets.tv bouquets.radio userbouquet.*.tv userbouquet.*.radio blacklist whitelist 2>/dev/null")
	if err != nil && o == "" {
		return nil, "", errors.New("přijímač neodpovídá")
	}
	jmena := []string{}
	for _, j := range strings.Fields(o) {
		if reSouborKanalu.MatchString(j) {
			jmena = append(jmena, j)
		}
	}
	if !obsahuje(jmena, "bouquets.tv") {
		return nil, "", errors.New("v přijímači není seznam kanálů (bouquets.tv)")
	}
	jmena = append(jmena, "satellites.xml")
	c, err := box.SFTP()
	if err != nil {
		return nil, "", err
	}
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for _, j := range jmena {
		f, err := c.Open(cestaKanalu(j))
		if err != nil {
			if j == "satellites.xml" {
				continue
			}
			return nil, "", errors.New(j + " nejde přečíst")
		}
		data, err := io.ReadAll(io.LimitReader(f, maxKanaly))
		f.Close()
		if err != nil {
			return nil, "", errors.New("čtení " + j + " se přerušilo")
		}
		h := &zip.FileHeader{Name: j, Method: zip.Deflate, Modified: time.Now()}
		w, err := z.CreateHeader(h)
		if err != nil {
			return nil, "", err
		}
		w.Write(data)
	}
	if err := z.Close(); err != nil {
		return nil, "", err
	}
	host, _ := box.Prikaz("cat /etc/hostname 2>/dev/null")
	return b.Bytes(), "kanaly-" + bezpecne(host) + "-" + time.Now().Format("2006-01-02_1504") + ".zip", nil
}

func bezpecne(s string) string {
	s = strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' {
			return r
		}
		return -1
	}, strings.TrimSpace(s))
	if s == "" {
		return "prijimac"
	}
	return s
}

func obsahuje(s []string, x string) bool {
	for _, a := range s {
		if a == x {
			return true
		}
	}
	return false
}

// rozeberZalohuKanalu: soubory seznamu kanálů ze ZIPu (naplocho nebo v jedné podsložce); ostatní soubory přeskočí
func rozeberZalohuKanalu(data []byte) (map[string][]byte, []string, error) {
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, nil, errors.New("soubor není ZIP se seznamem kanálů")
	}
	out := map[string][]byte{}
	slozka := map[string]string{}
	var preskoceno []string
	var celkem int64
	for _, f := range z.File {
		if f.FileInfo().IsDir() || strings.Contains(f.Name, "..") || strings.HasPrefix(path.Base(f.Name), "._") {
			continue
		}
		jm, dir := path.Base(f.Name), path.Dir(f.Name)
		if !reSouborKanalu.MatchString(jm) {
			preskoceno = append(preskoceno, f.Name)
			continue
		}
		if d, byl := slozka[jm]; byl {
			return nil, nil, fmt.Errorf("ZIP obsahuje %s víckrát (%s a %s) – nevím, který použít", jm, d, dir)
		}
		slozka[jm] = dir
		if f.UncompressedSize64 > maxKanaly {
			return nil, nil, fmt.Errorf("%s je moc velký", jm)
		}
		r, err := f.Open()
		if err != nil {
			return nil, nil, errors.New("ZIP je poškozený")
		}
		b, err := io.ReadAll(io.LimitReader(r, maxKanaly+1))
		r.Close()
		if err != nil || len(b) > maxKanaly {
			return nil, nil, errors.New("ZIP je poškozený")
		}
		if celkem += int64(len(b)); celkem > 3*maxKanaly {
			return nil, nil, errors.New("ZIP je na seznam kanálů moc velký")
		}
		out[jm] = b
	}
	if out["bouquets.tv"] == nil {
		for _, f := range z.File { // záloha softcamu vybraná omylem
			if b := path.Base(f.Name); strings.HasPrefix(b, "oscam.") || strings.HasPrefix(b, "ncam.") || b == "SoftCam.Key" {
				return nil, nil, errors.New("tohle je záloha softcamu (softcam-….zip) – obnovíš ji v sekci Emulátory → Obnovit z počítače. Záloha seznamu kanálů se jmenuje kanaly-….zip")
			}
		}
		return nil, nil, errors.New("v ZIPu chybí bouquets.tv – nejde o seznam kanálů pro Enigma2")
	}
	if out["lamedb"] == nil && out["lamedb5"] == nil {
		return nil, nil, errors.New("v ZIPu chybí lamedb – bez něj by kanály v přehledech nešly naladit")
	}
	if !bytes.HasPrefix(bytes.TrimSpace(out["lamedb"]), []byte("eDVB services")) && out["lamedb"] != nil {
		return nil, nil, errors.New("lamedb v ZIPu není seznam služeb Enigma2")
	}
	return out, preskoceno, nil
}

// ObnovKanaly: nahraje seznam kanálů ze ZIPu (současný předtím zabalí), pak přijímač seznam znovu načte.
func ObnovKanaly(data []byte) (string, error) {
	if len(data) > 4*maxKanaly {
		return "", errors.New("ZIP je na seznam kanálů moc velký")
	}
	soub, presk, err := rozeberZalohuKanalu(data)
	if err != nil {
		return "", err
	}
	et := box.Etc()
	sat := satellitesXML()
	if o, err := box.Prikaz("cd " + et + " && tar czf " + zalohaObnovy + ".nova $(ls -1 lamedb lamedb5 bouquets.tv bouquets.radio userbouquet.*.tv userbouquet.*.radio blacklist whitelist 2>/dev/null) && mv -f " + zalohaObnovy + ".nova " + zalohaObnovy + " && rm -f " + sat + satPred + " && { [ ! -f " + sat + " ] || cp -p " + sat + " " + sat + satPred + "; } && echo OK 2>&1"); err != nil || !strings.Contains(o, "OK") {
		return "", errors.New("současný seznam kanálů se nepodařilo zazálohovat, nic jsem neměnil: " + box.Zkrat(o))
	}
	// nový soubor celý vedle (.nove), teprve pak výměna – přerušení nenechá půlku seznamu
	jmena := make([]string, 0, len(soub))
	for j := range soub {
		jmena = append(jmena, j)
	}
	sort.Strings(jmena)
	c, err := box.SFTP()
	if err != nil {
		return "", err
	}
	for _, j := range jmena {
		f, err := c.Create(cestaKanalu(j) + ".nove")
		if err != nil {
			uklidNove(jmena)
			return "", errors.New(j + " nejde zapsat: " + err.Error())
		}
		_, err = f.Write(soub[j])
		f.Close()
		if err != nil {
			uklidNove(jmena)
			return "", errors.New("přenos " + j + " se přerušil, nic jsem neměnil")
		}
	}
	prikaz := "cd " + et + " && rm -f userbouquet.*.tv userbouquet.*.radio"
	if soub["lamedb5"] == nil {
		prikaz += " lamedb5" // starý lamedb5 by měl přednost před nahraným lamedb
	}
	for _, j := range jmena {
		prikaz += " && mv -f '" + cestaKanalu(j) + ".nove' '" + cestaKanalu(j) + "'"
	}
	if o, err := box.Prikaz(prikaz + " && sync && echo OK"); err != nil || !strings.Contains(o, "OK") {
		return "", errors.New("výměna seznamu se nepovedla (" + box.Zkrat(o) + ") – tlačítko Vrátit obnovu vrátí původní")
	}
	Reset()
	t := fmt.Sprintf("Seznam kanálů je nahraný (souborů: %d). ", len(jmena)) + nactiVse()
	if soub["satellites.xml"] != nil {
		t += " Nový satellites.xml se projeví po restartu GUI."
	}
	if len(presk) > 0 {
		t += fmt.Sprintf(" Přeskočeno %d jiných souborů v ZIPu.", len(presk))
	}
	return t + " Předchozí seznam je v záloze, vrátí ho Vrátit obnovu.", nil
}

func uklidNove(jmena []string) {
	prikaz := "rm -f"
	for _, j := range jmena {
		prikaz += " '" + cestaKanalu(j) + ".nove'"
	}
	box.Prikaz(prikaz)
}

// nactiVse: přijímač znovu načte lamedb i přehledy (OpenWebif mode=0)
func nactiVse() string {
	if box.NactiSeznam("0") {
		return "Přijímač seznam načetl."
	}
	return "Přijímač nový seznam načte po restartu GUI (webové rozhraní neodpovědělo)."
}

// VratObnovu vrátí seznam kanálů ze zálohy před poslední obnovou z počítače.
func VratObnovu() (string, error) {
	et := box.Etc()
	obsah, err := box.Prikaz("tar tzf " + et + "/" + zalohaObnovy + " 2>/dev/null || echo NENI")
	if err != nil || strings.Contains(obsah, "NENI") {
		return "", errors.New("záloha před obnovou tu není (obnova z počítače ještě neproběhla)")
	}
	maLamedb5 := false
	for _, j := range strings.Fields(obsah) {
		if !reSouborKanalu.MatchString(j) || j == "satellites.xml" {
			return "", errors.New("záloha před obnovou obsahuje neznámý soubor " + j)
		}
		maLamedb5 = maLamedb5 || j == "lamedb5"
	}
	prikaz := "cd " + et + " && rm -f userbouquet.*.tv userbouquet.*.radio"
	if !maLamedb5 {
		prikaz += " lamedb5"
	}
	sat := satellitesXML()
	prikaz += " && tar xzf " + zalohaObnovy + " && { [ ! -f " + sat + satPred + " ] || cp -p " + sat + satPred + " " + sat + "; } && sync && echo OK"
	if o, err := box.Prikaz(prikaz); err != nil || !strings.Contains(o, "OK") {
		return "", errors.New("vrácení se nepovedlo: " + box.Zkrat(o))
	}
	Reset()
	return "Seznam kanálů je vrácený do stavu před obnovou z počítače. " + nactiVse(), nil
}
