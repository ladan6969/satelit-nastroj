package balicky

// BLOKUJE_V1 (3. 12. 2026, zákazník VU+ Uno 4K SE / OpenATV 7.3: exteplayer3 ani ServiceApp nejdou nainstalovat –
// „Not selecting exteplayer3 … as installing it would break existing dependencies“). Příčina byl cizí balík ffmpeg 181
// s „Depends: exteplayer3 (= 181)“, který přibil exteplayer3 na jednu verzi. Uživatel: „ano připravit a nasadit“ –
// při téhle chybě program sám najde nainstalovaný balík, který instalaci brání, napíše ho a v Archivu CZSK ho umí odebrat.

import (
	"errors"
	"regexp"
	"sort"
	"strings"

	"satelit-nastroj/box"
	"satelit-nastroj/prubeh"
)

var reNevybrano = regexp.MustCompile(`Not selecting (\S+) \S+ as installing it would break existing dependencies`)

// blokujici: nainstalovaný balík, který nedovolí nainstalovat cil
type blokujici struct {
	Balik, Verze, Proc string
}

// chybaBlokuje: opkg odmítl balík kvůli závislosti jiného nainstalovaného balíku
type chybaBlokuje struct {
	Cil string
	Bl  []blokujici
}

func (c *chybaBlokuje) Error() string {
	return "opkg skončil chybou – instalaci " + c.Cil + " brání " + popisBlokujicich(c.Bl)
}

func popisBlokujicich(bl []blokujici) string {
	var s []string
	for _, b := range bl {
		s = append(s, b.Balik+" "+b.Verze+" ("+b.Proc+")")
	}
	return strings.Join(s, ", ")
}

func jmenaBlokujicich(bl []blokujici) []string {
	var s []string
	for _, b := range bl {
		s = append(s, b.Balik)
	}
	return s
}

// najdiBlokujici: z obsahu souboru status vybere nainstalované balíky, které cil vyžadují v pevné / omezené verzi
// (Depends „cil (= x)“, „(<< x)“, „(<= x)“) nebo se s ním vylučují (Conflicts „cil“)
func najdiBlokujici(status, cil string) []blokujici {
	var out []blokujici
	for _, blok := range strings.Split(strings.ReplaceAll(status, "\r", ""), "\n\n") {
		pole := map[string]string{}
		for _, r := range strings.Split(blok, "\n") {
			if k, v, ok := strings.Cut(r, ": "); ok && !strings.HasPrefix(r, " ") {
				pole[k] = strings.TrimSpace(v)
			}
		}
		jm := pole["Package"]
		if jm == "" || jm == cil || !strings.Contains(pole["Status"], " installed") || strings.Contains(pole["Status"], "not-installed") {
			continue
		}
		proc := ""
		for _, k := range []string{"Depends", "Pre-Depends"} {
			for _, d := range strings.Split(pole[k], ",") {
				for _, alt := range strings.Split(d, "|") {
					alt = strings.TrimSpace(alt)
					n, ver, _ := strings.Cut(alt, " ")
					if n != cil || ver == "" {
						continue
					}
					ver = strings.Trim(strings.TrimSpace(ver), "()")
					if strings.HasPrefix(ver, "=") || strings.HasPrefix(ver, "<") {
						proc = "vyžaduje " + cil + " " + strings.Join(strings.Fields(ver), " ")
					}
				}
			}
		}
		for _, c := range strings.Split(pole["Conflicts"], ",") {
			if n, _, _ := strings.Cut(strings.TrimSpace(c), " "); n == cil && proc == "" {
				proc = "vylučuje se s " + cil
			}
		}
		if proc != "" {
			out = append(out, blokujici{Balik: jm, Verze: pole["Version"], Proc: proc})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Balik < out[j].Balik })
	return out
}

// rozborBlokovani: po chybě opkg s „would break existing dependencies“ najde v přijímači, co instalaci brání (nil = nic)
func rozborBlokovani(o string) *chybaBlokuje {
	m := reNevybrano.FindStringSubmatch(o)
	if m == nil {
		return nil
	}
	st, err := box.Prikaz(`for f in /var/lib/opkg/status /usr/lib/opkg/status; do [ -f $f ] && cat $f && break; done; true`)
	if err != nil && st == "" {
		return nil
	}
	if bl := najdiBlokujici(st, m[1]); len(bl) > 0 {
		return &chybaBlokuje{Cil: m[1], Bl: bl}
	}
	return nil
}

// opkgOdblokuj: opkg příkaz; když ho blokuje jiný nainstalovaný balík a odblokovat je zapnuté, ten balík odebere
// (opkg remove --force-depends – jen ten, nic dalšího) a příkaz zopakuje
func opkgOdblokuj(p *prubeh.Prubeh, prikaz string, odblokovat bool) error {
	err := opkg(p, prikaz)
	var cb *chybaBlokuje
	if err == nil || !odblokovat || !errors.As(err, &cb) {
		return err
	}
	jm := jmenaBlokujicich(cb.Bl)
	p.Zapis("Odebírám balíky, které instalaci brání: " + strings.Join(jm, ", "))
	if e := opkg(p, "opkg remove --force-depends "+strings.Join(jm, " ")); e != nil {
		return errors.New("blokující balíky nejdou odebrat: " + e.Error())
	}
	p.Zapis("Odebráno: " + strings.Join(jm, ", ") + " – zkouším instalaci znovu.")
	return opkg(p, prikaz)
}
