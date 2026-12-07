package balicky

// PREVOD_EMU_V1 (2. 12. 2026): převod nastavení mezi emulátory – logika v balíku prevod, tady jen načtení cílového
// souboru z přijímače, aby se nové položky připojily bez duplicit.

import (
	"errors"
	"strings"

	"satelit-nastroj/box"
	"satelit-nastroj/prevod"
)

type PrevodDotaz struct {
	Text, Do, Cil, Verze string
	Slozka               string // složka emulátoru v přijímači (kontrola portů u uživatelů)
	Skupina, Neaktivita  int
	Keepalive            bool
}

type PrevodVysledek struct {
	Text     string   `json:"text"`
	Zdroj    string   `json:"zdroj"`
	Ctecky   int      `json:"ctecky"`
	Ucty     int      `json:"ucty"`
	Nove     int      `json:"nove"`
	Varovani []string `json:"varovani"`
	Existuje bool     `json:"existuje"`
}

// Preved: Cil = plná cesta souboru v přijímači (nebo prázdné = jen převést)
func Preved(q PrevodDotaz) (PrevodVysledek, error) {
	if _, ok := prevod.Formaty[q.Do]; !ok {
		return PrevodVysledek{}, errors.New("neznámý cílový formát")
	}
	n := prevod.Rozeber(q.Text)
	puv := ""
	ex := false
	if q.Cil != "" {
		if !platnaKonf(q.Cil) {
			return PrevodVysledek{}, errors.New("neplatný cílový soubor")
		}
		o, err := box.Prikaz(`[ -f "` + q.Cil + `" ] && echo ANO || echo NE`)
		switch {
		case err != nil && o == "":
			return PrevodVysledek{}, errors.New("přijímač neodpovídá")
		case strings.Contains(o, "ANO"):
			if puv, err = CtiKonf(q.Cil); err != nil {
				return PrevodVysledek{}, errors.New("cílový soubor nejde přečíst: " + err.Error())
			}
			ex = true
		}
	}
	t, nove, v := prevod.Vystup(n, q.Do, puv, prevod.Volby{Skupina: q.Skupina, Neaktivita: q.Neaktivita, Verze: q.Verze, Keepalive: q.Keepalive})
	if strings.HasSuffix(q.Do, ".user") && len(n.Ucty) > 0 && q.Slozka != "" && box.PlatnaSlozka(q.Slozka) {
		v = append(v, kontrolaPortu(q.Slozka, q.Do, q.Text)...)
	}
	return PrevodVysledek{Text: t, Zdroj: n.Format, Ctecky: len(n.Ctecky), Ucty: len(n.Ucty), Nove: nove,
		Varovani: append(append([]string{}, n.Varovani...), v...), Existuje: ex}, nil
}

// kontrolaPortu (PREVOD_PORTY_V1): [cccam] port v oscam.conf/ncam.conf cílové složky, port z CCcam.cfg a kdo port v přijímači drží
func kontrolaPortu(slozka, format, zdroj string) []string {
	emu, jm := "OSCam", "oscam.conf"
	if strings.HasPrefix(format, "ncam") {
		emu, jm = "NCam", "ncam.conf"
	}
	o, err := box.Prikaz(`f="` + slozka + `/` + jm + `"; if [ -f "$f" ]; then echo ANO; cat "$f"; else echo NE; fi`)
	if err != nil && o == "" {
		return []string{"Port pro kamarády jsem nezkontroloval – přijímač neodpovídá."}
	}
	ex, conf, _ := strings.Cut(o, "\n")
	ccPort := 0
	if prevod.Rozpoznej(zdroj) == "CCcam.cfg" {
		if ccPort = prevod.PortCCcam(zdroj); ccPort == 0 {
			ccPort = 12000 // výchozí port CCcamu
		}
	}
	var nasl map[int]string
	if ns, _ := box.Prikaz(`netstat -tlnp 2>/dev/null`); strings.Contains(ns, "LISTEN") {
		nasl = prevod.Naslouchajici(ns)
	}
	return prevod.KontrolaPortu(conf, strings.TrimSpace(ex) == "ANO", ccPort, nasl, emu, jm)
}
