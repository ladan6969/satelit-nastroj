// Package kanaly: čtení seznamů kanálů Enigma2 – lamedb (v4/v5), přehledy userbouquet.* a pomocné funkce pro názvy.
// Sdílí ho picony, editor kanálů i Fast Scan.
package kanaly

import (
	"regexp"
	"strconv"
	"strings"
)

// ReSoubor: platný název souboru přehledu (i TéléSAT z Fast Scanu)
var ReSoubor = regexp.MustCompile(`^[\p{L}\p{N}_.+\-]+\.(tv|radio)$`)

// ReSluzba: služba v přehledu (#SERVICE typ:0:druh:SID:TSID:ONID:NS:)
var ReSluzba = regexp.MustCompile(`(?m)^#SERVICE [0-9]+:0:[0-9A-Fa-f]+:([0-9A-Fa-f]+):([0-9A-Fa-f]+):([0-9A-Fa-f]+):([0-9A-Fa-f]+):`)

// ReLamedb5: služba v lamedb5 (s:SID:NS:TSID:ONID:typ:…)
var ReLamedb5 = regexp.MustCompile(`(?m)^s:([0-9a-fA-F]+):([0-9a-fA-F]+):([0-9a-fA-F]+):([0-9a-fA-F]+):`)

type Kanal struct{ Klic, Nazev, Typ string } // typ = typ služby desítkově (jako v lamedb)

var reBqSluzba = regexp.MustCompile(`^#SERVICE 1:0:([0-9A-Fa-f]+):([0-9A-Fa-f]+):([0-9A-Fa-f]+):([0-9A-Fa-f]+):([0-9A-Fa-f]+):`)

// Prehledu: klíče SID_TSID_ONID_NS (velká písmena) z přehledů a název z #DESCRIPTION, pokud ho přehled má
func Prehledu(text string) []Kanal {
	var out []Kanal
	radky := strings.Split(text, "\n")
	for i, r := range radky {
		m := reBqSluzba.FindStringSubmatch(strings.TrimSpace(r))
		if m == nil || m[2] == "0" {
			continue
		}
		k := Kanal{Klic: strings.ToUpper(m[2] + "_" + m[3] + "_" + m[4] + "_" + m[5])}
		if t, e := strconv.ParseUint(m[1], 16, 32); e == nil {
			k.Typ = strconv.FormatUint(t, 10)
		}
		if i+1 < len(radky) && strings.HasPrefix(radky[i+1], "#DESCRIPTION ") {
			k.Nazev = strings.TrimSpace(strings.TrimPrefix(radky[i+1], "#DESCRIPTION "))
		}
		out = append(out, k)
	}
	return out
}

func HexKlic(s string) string {
	n, err := strconv.ParseUint(strings.TrimSpace(s), 16, 64)
	if err != nil {
		return ""
	}
	return strings.ToUpper(strconv.FormatUint(n, 16))
}

// NazvyLamedb: klíč → název kanálu z lamedb (verze 4: řádek služby, název, poskytovatel). Navíc klíč|typ → název:
// stejný identifikátor bývá v lamedb vícekrát s různým typem (CANAL+ Drama typ 25 i starý Comedy Central typ 22).
func NazvyLamedb(text string) map[string]string {
	out := map[string]string{}
	r := strings.Split(text, "\n")
	i := 0
	for i < len(r) && strings.TrimSpace(r[i]) != "services" {
		i++
	}
	for i++; i+1 < len(r); i++ {
		f := strings.Split(strings.TrimSpace(r[i]), ":")
		if len(f) < 4 {
			if strings.TrimSpace(r[i]) == "end" {
				break
			}
			continue
		}
		sid, ns, tsid, onid := HexKlic(f[0]), HexKlic(f[1]), HexKlic(f[2]), HexKlic(f[3])
		if sid == "" || ns == "" || tsid == "" || onid == "" {
			continue
		}
		out[sid+"_"+tsid+"_"+onid+"_"+ns] = strings.TrimSpace(r[i+1])
		if len(f) >= 5 {
			if t, e := strconv.ParseUint(strings.TrimSpace(f[4]), 10, 32); e == nil {
				out[sid+"_"+tsid+"_"+onid+"_"+ns+"|"+strconv.FormatUint(t, 10)] = strings.TrimSpace(r[i+1])
			}
		}
		i += 2
	}
	return out
}

var BezDiakritiky = strings.NewReplacer("á", "a", "č", "c", "ď", "d", "é", "e", "ě", "e", "í", "i", "ň", "n", "ó", "o", "ř", "r", "š", "s",
	"ť", "t", "ú", "u", "ů", "u", "ý", "y", "ž", "z", "ä", "a", "ö", "o", "ü", "u", "ľ", "l", "ĺ", "l", "ŕ", "r", "ô", "o", "ß", "ss",
	"ą", "a", "ć", "c", "ę", "e", "ł", "l", "ń", "n", "ś", "s", "ź", "z", "ż", "z")

func BezDia(s string) string { return strings.ToLower(BezDiakritiky.Replace(strings.ToLower(s))) }
