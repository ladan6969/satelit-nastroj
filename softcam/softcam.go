// Package softcam: jména kanálů pro OSCam/NCam (oscam.srvid a srvid2) z ladan.cz, zálohy a vrácení.
package softcam

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path"
	"regexp"
	"satelit-nastroj/box"
	"satelit-nastroj/picony"
	"satelit-nastroj/prubeh"
	"strings"
	"time"
)

// oscam.srvid z ladan.cz jen podepsaným odkazem (28. 11. 2026, stejně jako velikosti piconů – picony/podpis.go):
// jména se skládají z přehledů přijímače autora po Fast Scanu, doplněná z KingOfSat a ručně
const srvidSoubor = "oscam.srvid"

// ── oscam.srvid ──────────────────────────────────────────────────────────
func souborSrvid(dir string) (string, error) {
	if !box.PlatnaSlozka(dir) {
		return "", errors.New("neplatná složka OSCamu")
	}
	o, _ := box.Prikaz(`[ -d "` + dir + `" ] || echo CHYBI; [ -f "` + dir + `/ncam.conf" ] && [ ! -f "` + dir + `/oscam.conf" ] && echo NCAM; true`)
	if strings.Contains(o, "CHYBI") {
		return "", errors.New("složka OSCamu " + dir + " v přijímači není")
	}
	if strings.Contains(o, "NCAM") {
		return dir + "/ncam.srvid", nil
	}
	return dir + "/oscam.srvid", nil
}

func restartSoftcam(p *prubeh.Prubeh) string {
	if box.Zkouska() {
		return ""
	}
	o, _ := box.Prikaz(`if [ -x /etc/init.d/softcam ]; then /etc/init.d/softcam restart >/dev/null 2>&1; sleep 3; echo RESTART; else echo NIC; fi`)
	if strings.Contains(o, "RESTART") {
		return " OSCam je restartovaný."
	}
	return " Nová jména se načtou po restartu OSCamu."
}

// naSrvid2 převede oscam.srvid (CAID,CAID:SID|Poskytovatel|Název|Typ|Popis) na formát oscam.srvid2 (SID:CAID,CAID|Název|Typ|Popis|Poskytovatel).
func naSrvid2(d []byte) []byte {
	var o bytes.Buffer
	for _, r := range strings.Split(strings.TrimRight(string(d), "\r\n"), "\n") {
		r = strings.TrimRight(r, "\r")
		if strings.HasPrefix(r, "#") || strings.TrimSpace(r) == "" {
			o.WriteString(r + "\n")
			continue
		}
		m := reSrvid.FindStringSubmatch(r)
		if m == nil {
			continue
		}
		f := append(strings.Split(m[3], "|"), "", "", "", "")
		fmt.Fprintf(&o, "%s:%s|%s|%s|%s|%s\n", m[2], m[1], f[1], f[2], f[3], f[0])
	}
	return o.Bytes()
}

var reSrvid = regexp.MustCompile(`^([0-9A-Fa-f@,]+):([0-9A-Fa-f]+)\|(.*)$`)

// ulozSrvid uloží soubor; původní verzi zazálohuje jen poprvé.
func ulozSrvid(f string, data []byte) error {
	s, err := box.Relace()
	if err != nil {
		return errors.New("spojení s přijímačem se přerušilo")
	}
	defer s.Close()
	s.Stdin = bytes.NewReader(data)
	o, err := s.CombinedOutput(`f="` + f + `"; if [ -f "$f" ] && [ ! -f "$f.pred-canalplus" ]; then cp -p "$f" "$f.pred-canalplus"; fi; cat > "$f.novy" && mv "$f.novy" "$f"`)
	if err != nil {
		return errors.New("soubor " + path.Base(f) + " se nepodařilo uložit: " + box.Zkrat(string(o)))
	}
	return nil
}

func Nahraj(dir string, srvid2 bool, p *prubeh.Prubeh) error {
	f, err := souborSrvid(dir)
	if err != nil {
		return err
	}
	p.Krok("Stahuji jména kanálů pro OSCam…", 96)
	u := picony.PodepsanyOdkaz(srvidSoubor)
	if u == "" {
		return errors.New("jména kanálů z ladan.cz jdou stáhnout jen oficiální verzí programu z ladan.cz")
	}
	q, _ := http.NewRequest("GET", u, nil)
	q.Header.Set("User-Agent", box.UA)
	r, err := (&http.Client{Timeout: 60 * time.Second}).Do(q)
	if err != nil {
		return errors.New("soubor srvid se nepodařilo stáhnout, zkontroluj internet")
	}
	defer r.Body.Close()
	if r.StatusCode == 403 {
		return errors.New("ladan.cz stažení jmen kanálů odmítl – zkontroluj čas v počítači a aktualizuj program")
	}
	if r.StatusCode == 429 {
		return errors.New("z této adresy se dnes stahovalo moc souborů, zkus to zítra")
	}
	data, err := io.ReadAll(io.LimitReader(r.Body, 8*1048576))
	if err != nil || r.StatusCode != 200 || bytes.Count(data, []byte("\n")) < 500 || !bytes.Contains(data, []byte("|Canal+|")) {
		return errors.New("stažený soubor srvid nevypadá správně, přijímač jsem nezměnil")
	}
	if err := ulozSrvid(f, data); err != nil {
		return err
	}
	// kdo používá srvid2 (má přednost před srvid), dostane nová jména i tam; .pred-canalplus = verze 0.1.4 ho jen odsunula.
	// SRVID2_NOVY_V1 (30. 11. 2026, uživatel: „a co když nemá srvid2 a chce ho používat“): volba srvid2 ho vytvoří;
	// značka .novy-e2studio = soubor předtím nebyl → Vrátit zpět ho smaže.
	s2 := f + "2"
	o, _ := box.Prikaz(`[ -f "` + s2 + `" ] || [ -f "` + s2 + `.pred-canalplus" ] && echo ANO`)
	if bylo := strings.Contains(o, "ANO"); bylo || srvid2 {
		if !bylo {
			box.Prikaz(`: > "` + s2 + `.novy-e2studio"`)
		}
		if err := ulozSrvid(s2, naSrvid2(data)); err != nil {
			return err
		}
		if bylo {
			p.Zapis("Nová jména jsou uložená i v " + s2 + ".")
		} else {
			p.Zapis("Vytvořen " + s2 + " – OSCam teď bere jména jen z něj (oscam.srvid zůstává jako záloha).")
		}
	}
	p.Zapis("Jména kanálů jsou uložená v " + f + "." + restartSoftcam(p))
	return nil
}

func Vrat(dir string, p *prubeh.Prubeh) (string, error) {
	f, err := souborSrvid(dir)
	if err != nil {
		return "", err
	}
	o, _ := box.Prikaz(`f="` + f + `"; if [ -f "$f.pred-canalplus" ]; then cp -p "$f.pred-canalplus" "$f" && echo HOTOVO; else echo ZADNA; fi; s2="${f}2"; if [ -f "$s2.pred-canalplus" ]; then cp -p "$s2.pred-canalplus" "$s2"; elif [ -f "$s2.novy-e2studio" ]; then rm -f "$s2" "$s2.novy-e2studio"; fi`)
	if !strings.Contains(o, "HOTOVO") {
		return "", errors.New("záloha souboru srvid v této složce není")
	}
	return "Původní soubor srvid je vrácený." + restartSoftcam(p), nil
}
