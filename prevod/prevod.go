// Package prevod: převod nastavení mezi emulátory (PREVOD_EMU_V1, 2. 12. 2026; uživatel: „převody mezi emulátory
// cccam-newcamd-oscam-ncam“, jako základ ukázal cccam2oscam od mapi68 – ten umí jen C:/N: → oscam.server).
//
// Umí oběma směry:
//   - CCcam.cfg: C: (cccam), N: (newcamd, klíč 14 bajtů nebo 28 hex, „# caid:ident“), L: (camd 3.5), R: (radegast), F: (uživatelé)
//   - oscam.server / ncam.server: [reader] s protokolem cccam, newcamd, cs357x/cs378x (camd 3.5), radegast
//   - oscam.user / ncam.user: [account]
//   - newcamd.list (mgcamd): CWS = …
//
// Čisté funkce bez přijímače – zápis do přijímače dělá balicky (UlozKonf se zálohou .pred-e2studio).
package prevod

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Ctecka: jedno spojení na server (reader)
type Ctecka struct {
	Proto   string // cccam, newcamd, camd35, camd35tcp, radegast
	Host    string
	Port    int
	User    string
	Pass    string
	Klic    string // newcamd: 28 hex znaků
	Caid    string // např. 0D96 nebo 0D96,0624
	Ident   string // OSCam ident, např. 0D96:000004
	Popis   string // label
	Vypnuto bool
	Emu     bool // CCcam „yes“ = chce emu
	Skupina string
	Verze   string // cccversion
	Hops    string
	Zdroj   string // původní řádek / sekce (pro varování)
}

// Ucet: uživatel serveru (F: řádek / [account])
type Ucet struct {
	User    string
	Pass    string
	Hops    string // F: uphops → cccmaxhops
	Skupina string
	Vypnuto bool
	Popis   string
}

// Nastaveni: obsah po rozebrání
type Nastaveni struct {
	Ctecky   []Ctecka
	Ucty     []Ucet
	Varovani []string
	Format   string
}

// Volby výstupu
type Volby struct {
	Skupina    int    // group pro readery (1–64), 0 = 1
	Neaktivita int    // inactivitytimeout v sekundách, 0 = nevypisovat
	Verze      string // cccversion, prázdné = 2.3.2
	Keepalive  bool   // ccckeepalive = 1
}

const VychoziKlic = "0102030405060708091011121314"

var (
	reHex28   = regexp.MustCompile(`^[0-9A-Fa-f]{28}$`)
	reBajt    = regexp.MustCompile(`^[0-9A-Fa-f]{2}$`)
	reCaid    = regexp.MustCompile(`^[0-9A-Fa-f]{4}$`)
	reHexAny  = regexp.MustCompile(`^[0-9A-Fa-f]{1,8}$`)
	reLabel   = regexp.MustCompile(`[^A-Za-z0-9_-]+`)
	reZavorky = regexp.MustCompile(`\{[^}]*\}`)
)

// Formaty: výstupní formáty a jméno souboru
var Formaty = map[string]string{
	"oscam.server": "oscam.server", "ncam.server": "ncam.server",
	"oscam.user": "oscam.user", "ncam.user": "ncam.user",
	"CCcam.cfg": "CCcam.cfg", "newcamd.list": "newcamd.list",
}

// Rozpoznej formát textu
func Rozpoznej(t string) string {
	cc, cws, rd, ac := 0, 0, 0, 0
	for _, r := range strings.Split(t, "\n") {
		r = strings.TrimSpace(strings.TrimPrefix(r, "\ufeff"))
		u := strings.TrimPrefix(strings.ToUpper(r), "#")
		switch {
		case strings.HasPrefix(u, "[READER]"):
			rd++
		case strings.HasPrefix(u, "[ACCOUNT]"):
			ac++
		case strings.HasPrefix(u, "CWS") && strings.Contains(r, "="):
			cws++
		case len(r) > 2 && strings.Contains("CNLRF", u[:1]) && strings.HasPrefix(strings.TrimSpace(u[1:]), ":"):
			cc++
		}
	}
	switch {
	case rd > 0 || ac > 0:
		return "oscam"
	case cws > cc:
		return "newcamd.list"
	case cc > 0:
		return "CCcam.cfg"
	}
	return ""
}

// Rozeber text v jakémkoli podporovaném formátu
func Rozeber(t string) Nastaveni {
	n := Nastaveni{Format: Rozpoznej(t)}
	switch n.Format {
	case "oscam":
		rozeberOscam(t, &n)
	case "newcamd.list":
		rozeberCWS(t, &n)
	case "CCcam.cfg":
		rozeberCCcam(t, &n)
	default:
		n.Varovani = append(n.Varovani, "Nepoznal jsem formát – vlož CCcam.cfg (řádky C:/N:/L:/R:/F:), oscam/ncam.server nebo .user ([reader]/[account]) nebo newcamd.list (CWS =).")
	}
	return n
}

// ── CCcam.cfg ────────────────────────────────────────────────────────────

func rozeberCCcam(t string, n *Nastaveni) {
	for _, r := range strings.Split(t, "\n") {
		r = strings.TrimSpace(strings.TrimPrefix(r, "\ufeff"))
		vyp := false
		if len(r) > 3 && r[0] == '#' && strings.Contains("CNLRFcnlrf", r[1:2]) {
			vyp, r = true, r[1:] // „#C: …“ = vypnuté spojení
		}
		if len(r) < 3 || r[0] == '#' || strings.HasPrefix(r, "//") {
			continue
		}
		typ := strings.ToUpper(r[:1])
		zb := strings.TrimSpace(r[1:])
		if !strings.HasPrefix(zb, ":") || !strings.Contains("CNLRF", typ) {
			continue
		}
		zb = strings.TrimSpace(zb[1:])
		komentar := ""
		if i := strings.Index(zb, "#"); i >= 0 {
			komentar = strings.TrimSpace(zb[i+1:])
			zb = strings.TrimSpace(zb[:i])
		}
		// { … } u F: a C: – vyjmout, ať nepletou pozice
		zb = reZavorky.ReplaceAllString(zb, " ")
		p := strings.Fields(zb)
		if vyp && ukazka(p) {
			continue
		}
		chyba := func(proc string) {
			if !vyp {
				n.Varovani = append(n.Varovani, proc+": "+r)
			}
		}
		switch typ {
		case "C", "N", "L":
			if len(p) < 4 {
				chyba("Neúplný řádek (chybí host, port, jméno nebo heslo)")
				continue
			}
			port, err := strconv.Atoi(p[1])
			if err != nil || port < 1 || port > 65535 {
				chyba("Špatný port")
				continue
			}
			c := Ctecka{Host: p[0], Port: port, User: p[2], Pass: p[3], Zdroj: r, Vypnuto: vyp}
			switch typ {
			case "C":
				c.Proto = "cccam"
				if len(p) > 4 && strings.EqualFold(p[4], "yes") {
					c.Emu = true
				}
			case "N":
				c.Proto = "newcamd"
				zbytek := p[4:]
				switch {
				case len(zbytek) >= 14 && vsechnyBajty(zbytek[:14]):
					c.Klic = strings.ToUpper(strings.Join(zbytek[:14], ""))
					zbytek = zbytek[14:]
				case len(zbytek) >= 1 && reHex28.MatchString(zbytek[0]):
					c.Klic = strings.ToUpper(zbytek[0])
					zbytek = zbytek[1:]
				default:
					c.Klic = VychoziKlic
					if len(zbytek) > 0 {
						chyba("Klíč DES nemá 14 bajtů, použit výchozí 01…14")
					}
				}
				if len(zbytek) > 0 {
					c.Hops = zbytek[0]
				}
				// rozšířený N: řádek: # caid:ident (jako v cccam2oscam)
				if komentar != "" {
					c.Caid, c.Ident = caidIdent(komentar)
				}
			case "L":
				// L: host port user pass caid ident hops
				c.Proto = "camd35"
				if len(p) > 5 && reCaid.MatchString(p[4]) {
					c.Caid = strings.ToUpper(p[4])
					if reHexAny.MatchString(p[5]) && p[5] != "0" {
						c.Ident = c.Caid + ":" + fmt.Sprintf("%06s", strings.ToUpper(p[5]))
					}
				}
			}
			n.Ctecky = append(n.Ctecky, c)
		case "R":
			// R: host port caid provid
			if len(p) < 2 {
				chyba("Neúplný řádek")
				continue
			}
			port, err := strconv.Atoi(p[1])
			if err != nil {
				chyba("Špatný port")
				continue
			}
			c := Ctecka{Proto: "radegast", Host: p[0], Port: port, Zdroj: r, Vypnuto: vyp}
			if len(p) > 2 && reCaid.MatchString(p[2]) {
				c.Caid = strings.ToUpper(p[2])
			}
			n.Ctecky = append(n.Ctecky, c)
		case "F":
			// F: user pass uphops shareemus allowemm { … }
			if len(p) < 2 {
				chyba("Neúplný řádek F:")
				continue
			}
			u := Ucet{User: p[0], Pass: p[1], Vypnuto: vyp}
			if len(p) > 2 {
				u.Hops = p[2]
			}
			n.Ucty = append(n.Ucty, u)
		}
	}
}

// ukazka: zakomentovaný vzorový řádek ze šablony CCcam.cfg (127.0.0.1, dummy, <hostname>) – není to vypnuté spojení
func ukazka(p []string) bool {
	if len(p) == 0 {
		return true
	}
	h := strings.ToLower(p[0])
	if h == "127.0.0.1" || h == "localhost" || strings.ContainsAny(h, "<>") || h == "hostname" || h == "host" || h == "server" {
		return true
	}
	return len(p) > 2 && strings.EqualFold(p[2], "dummy")
}

func vsechnyBajty(p []string) bool {
	for _, x := range p {
		if !reBajt.MatchString(x) {
			return false
		}
	}
	return true
}

// caidIdent: „0D96:000004“ nebo „0D96:4,0624:0“ → caid, ident (OSCam)
func caidIdent(s string) (string, string) {
	caids, idents := []string{}, []string{}
	for _, x := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' || r == ';' }) {
		a, b, _ := strings.Cut(x, ":")
		if !reCaid.MatchString(a) {
			continue
		}
		a = strings.ToUpper(a)
		caids = append(caids, a)
		if reHexAny.MatchString(b) {
			idents = append(idents, a+":"+fmt.Sprintf("%06s", strings.ToUpper(b)))
		}
	}
	return strings.Join(caids, ","), strings.Join(idents, ";")
}

// ── newcamd.list (mgcamd) ────────────────────────────────────────────────

func rozeberCWS(t string, n *Nastaveni) {
	for _, r := range strings.Split(t, "\n") {
		r = strings.TrimSpace(r)
		vyp := false
		if strings.HasPrefix(strings.ToUpper(r), "#CWS") {
			vyp, r = true, r[1:] // „#CWS = …“ = vypnuté spojení
		}
		if r == "" || r[0] == '#' || r[0] == ';' {
			continue
		}
		k, v, ok := strings.Cut(r, "=")
		k = strings.ToUpper(strings.TrimSpace(k))
		if !ok || k != "CWS" {
			continue // CWS_KEEPALIVE, CWS_INCOMING_PORT…
		}
		if i := strings.Index(v, "#"); i >= 0 {
			v = v[:i]
		}
		p := strings.Fields(v)
		if len(p) < 4 {
			if !vyp {
				n.Varovani = append(n.Varovani, "Neúplný řádek: "+r)
			}
			continue
		}
		port, err := strconv.Atoi(p[1])
		if err != nil {
			if !vyp {
				n.Varovani = append(n.Varovani, "Špatný port: "+r)
			}
			continue
		}
		c := Ctecka{Proto: "newcamd", Host: p[0], Port: port, User: p[2], Pass: p[3], Klic: VychoziKlic, Zdroj: r, Vypnuto: vyp}
		if len(p) >= 18 && vsechnyBajty(p[4:18]) {
			c.Klic = strings.ToUpper(strings.Join(p[4:18], ""))
		} else if len(p) >= 5 && reHex28.MatchString(p[4]) {
			c.Klic = strings.ToUpper(p[4])
		}
		n.Ctecky = append(n.Ctecky, c)
	}
}

// ── oscam/ncam .server a .user ───────────────────────────────────────────

func rozeberOscam(t string, n *Nastaveni) {
	typ := ""
	m := map[string]string{}
	hotovo := func() {
		switch typ {
		case "reader":
			ctecka(m, n)
		case "account":
			n.Ucty = append(n.Ucty, Ucet{User: m["user"], Pass: m["pwd"], Hops: m["cccmaxhops"], Skupina: m["group"], Vypnuto: m["enable"] == "0", Popis: m["description"]})
		}
		typ, m = "", map[string]string{}
	}
	for _, r := range strings.Split(t, "\n") {
		r = strings.TrimSpace(strings.TrimPrefix(r, "\ufeff"))
		if r == "" || r[0] == '#' || r[0] == ';' {
			continue
		}
		if strings.HasPrefix(r, "[") {
			hotovo()
			typ = strings.ToLower(strings.Trim(r, "[] "))
			continue
		}
		k, v, ok := strings.Cut(r, "=")
		if ok {
			m[strings.ToLower(strings.TrimSpace(k))] = strings.TrimSpace(v)
		}
	}
	hotovo()
}

func ctecka(m map[string]string, n *Nastaveni) {
	proto := strings.ToLower(m["protocol"])
	c := Ctecka{Popis: m["label"], User: m["user"], Pass: m["password"], Caid: strings.ToUpper(m["caid"]), Ident: strings.ToUpper(m["ident"]),
		Skupina: m["group"], Vypnuto: m["enable"] == "0", Verze: m["cccversion"], Hops: m["cccmaxhops"], Klic: strings.ToUpper(m["key"]),
		Zdroj: "[reader] " + m["label"]}
	switch proto {
	case "cccam", "newcamd", "radegast":
		c.Proto = proto
	case "newcamd525", "newcamd524":
		c.Proto = "newcamd"
	case "cs357x", "camd35":
		c.Proto = "camd35"
	case "cs378x":
		c.Proto = "camd35tcp"
	default:
		if proto != "" {
			n.Varovani = append(n.Varovani, "Reader "+m["label"]+" (protokol "+proto+") je místní čtečka nebo jiný protokol – převádím jen síťová spojení.")
		}
		return
	}
	h, ps, _ := strings.Cut(m["device"], ",")
	port, err := strconv.Atoi(strings.TrimSpace(strings.SplitN(ps, ",", 2)[0]))
	if err != nil || strings.TrimSpace(h) == "" {
		n.Varovani = append(n.Varovani, "Reader "+m["label"]+": chybí device = host,port")
		return
	}
	c.Host, c.Port = strings.TrimSpace(h), port
	if c.Proto == "newcamd" && !reHex28.MatchString(c.Klic) {
		c.Klic = VychoziKlic
	}
	n.Ctecky = append(n.Ctecky, c)
}

// ── výstup ───────────────────────────────────────────────────────────────

// Klic spojení (pro hledání duplicit)
func (c Ctecka) Klic2() string {
	return c.Proto + "|" + strings.ToLower(c.Host) + "|" + strconv.Itoa(c.Port) + "|" + c.User
}

// Vystup: převede nastavení do formátu; puvodni (může být prázdné) = obsah cílového souboru, ke kterému se nové
// položky připojí bez duplicit. Vrací text, počet nových položek a varování.
func Vystup(n Nastaveni, format, puvodni string, v Volby) (string, int, []string) {
	var var2 []string
	if v.Skupina < 1 || v.Skupina > 64 {
		v.Skupina = 1
	}
	if v.Verze == "" {
		v.Verze = "2.3.2"
	}
	stare := Rozeber(puvodni)
	if strings.TrimSpace(puvodni) == "" {
		stare = Nastaveni{}
	}
	byl := map[string]bool{}
	labely := map[string]bool{}
	for _, c := range stare.Ctecky {
		byl[c.Klic2()] = true
		labely[strings.ToLower(c.Popis)] = true
	}
	for _, u := range stare.Ucty {
		byl["u|"+u.User] = true
	}
	var b strings.Builder
	nove := 0
	pridejCtecku := func(c Ctecka) bool {
		if byl[c.Klic2()] {
			return false
		}
		byl[c.Klic2()] = true
		nove++
		return true
	}
	pridejUcet := func(u Ucet) bool {
		if u.User == "" || byl["u|"+u.User] {
			return false
		}
		byl["u|"+u.User] = true
		nove++
		return true
	}
	switch format {
	case "oscam.server", "ncam.server":
		for _, c := range n.Ctecky {
			if !pridejCtecku(c) {
				continue
			}
			b.WriteString(readerText(c, v, labely))
		}
		if len(n.Ucty) > 0 {
			var2 = append(var2, fmt.Sprintf("%d uživatelů (F: / [account]) patří do %s.user – vyber jako cíl ten.", len(n.Ucty), strings.SplitN(format, ".", 2)[0]))
		}
	case "oscam.user", "ncam.user":
		for _, u := range n.Ucty {
			if !pridejUcet(u) {
				continue
			}
			b.WriteString("[account]\n")
			radek(&b, "user", u.User)
			radek(&b, "pwd", u.Pass)
			if u.Popis != "" {
				radek(&b, "description", u.Popis)
			}
			if u.Vypnuto {
				radek(&b, "enable", "0")
			}
			g := u.Skupina
			if g == "" {
				g = strconv.Itoa(v.Skupina)
			}
			radek(&b, "group", g)
			if u.Hops != "" {
				radek(&b, "cccmaxhops", u.Hops)
			}
			b.WriteString("\n")
		}
		if len(n.Ctecky) > 0 {
			var2 = append(var2, fmt.Sprintf("%d spojení na servery patří do %s.server – vyber jako cíl ten.", len(n.Ctecky), strings.SplitN(format, ".", 2)[0]))
		}
	case "CCcam.cfg":
		tcp := 0
		for _, c := range n.Ctecky {
			if !pridejCtecku(c) {
				continue
			}
			pre := ""
			if c.Vypnuto {
				pre = "#"
			}
			switch c.Proto {
			case "cccam":
				fmt.Fprintf(&b, "%sC: %s %d %s %s%s\n", pre, c.Host, c.Port, c.User, c.Pass, map[bool]string{true: " yes"}[c.Emu])
			case "newcamd":
				fmt.Fprintf(&b, "%sN: %s %d %s %s %s%s\n", pre, c.Host, c.Port, c.User, c.Pass, mezery(c.Klic), komentarCaid(c))
			case "camd35", "camd35tcp":
				caid, id := "0", "0"
				if c.Caid != "" {
					caid = strings.SplitN(c.Caid, ",", 2)[0]
				}
				if _, i, ok := strings.Cut(strings.SplitN(c.Ident, ";", 2)[0], ":"); ok {
					id = strings.SplitN(i, ",", 2)[0]
				}
				if c.Proto == "camd35tcp" {
					tcp++
				}
				fmt.Fprintf(&b, "%sL: %s %d %s %s %s %s\n", pre, c.Host, c.Port, c.User, c.Pass, caid, id)
			case "radegast":
				caid := "0"
				if c.Caid != "" {
					caid = strings.SplitN(c.Caid, ",", 2)[0]
				}
				fmt.Fprintf(&b, "%sR: %s %d %s 0\n", pre, c.Host, c.Port, caid)
			}
		}
		for _, u := range n.Ucty {
			if !pridejUcet(u) {
				continue
			}
			h := u.Hops
			if h == "" {
				h = "1"
			}
			pre := ""
			if u.Vypnuto {
				pre = "#"
			}
			fmt.Fprintf(&b, "%sF: %s %s %s\n", pre, u.User, u.Pass, h)
		}
		if tcp > 0 {
			var2 = append(var2, fmt.Sprintf("%d spojení bylo camd 3.5 přes TCP (cs378x) – CCcam umí jen UDP (L:), zkontroluj porty.", tcp))
		}
	case "newcamd.list":
		jine := 0
		for _, c := range n.Ctecky {
			if c.Proto != "newcamd" {
				jine++
				continue
			}
			if !pridejCtecku(c) {
				continue
			}
			pre := ""
			if c.Vypnuto {
				pre = "#"
			}
			fmt.Fprintf(&b, "%sCWS = %s %d %s %s %s\n", pre, c.Host, c.Port, c.User, c.Pass, mezery(c.Klic))
		}
		if jine > 0 {
			var2 = append(var2, fmt.Sprintf("%d spojení není newcamd (CCcam, camd 3.5, radegast) – mgcamd přes newcamd.list umí jen newcamd, ta jsem vynechal.", jine))
		}
		if len(n.Ucty) > 0 {
			var2 = append(var2, "Uživatelé (F: / [account]) do newcamd.list nepatří – vynechal jsem je.")
		}
	default:
		return "", 0, []string{"Neznámý cílový formát " + format}
	}
	novy := b.String()
	if nove == 0 {
		if len(n.Ctecky)+len(n.Ucty) > 0 && strings.TrimSpace(puvodni) != "" {
			var2 = append(var2, "Všechno už v cílovém souboru je – nic nového nepřidávám.")
		}
		return puvodni, 0, var2
	}
	if strings.TrimSpace(puvodni) == "" {
		return hlavicka(format) + novy, nove, var2
	}
	s := strings.TrimRight(puvodni, "\n\r \t")
	sep := "\n"
	if strings.HasSuffix(format, ".server") || strings.HasSuffix(format, ".user") {
		sep = "\n\n"
	}
	return s + sep + "# ── přidáno programem E2 Studio ──\n" + novy, nove, var2
}

func hlavicka(format string) string {
	return "# " + format + " – převedeno programem E2 Studio\n\n"
}

func radek(b *strings.Builder, k, v string) {
	fmt.Fprintf(b, "%-22s= %s\n", k, v)
}

func readerText(c Ctecka, v Volby, labely map[string]bool) string {
	var b strings.Builder
	b.WriteString("[reader]\n")
	l := c.Popis
	if l == "" {
		l = reLabel.ReplaceAllString(strings.SplitN(c.Host, ".", 2)[0], "_")
		if c.User != "" {
			l += "_" + reLabel.ReplaceAllString(c.User, "_")
		}
		if len(l) > 40 {
			l = l[:40]
		}
	}
	z := l
	for i := 2; labely[strings.ToLower(l)]; i++ {
		l = z + "_" + strconv.Itoa(i)
	}
	labely[strings.ToLower(l)] = true
	radek(&b, "label", l)
	if c.Vypnuto {
		radek(&b, "enable", "0")
	}
	p := c.Proto
	switch p {
	case "camd35":
		p = "cs357x"
	case "camd35tcp":
		p = "cs378x"
	}
	radek(&b, "protocol", p)
	radek(&b, "device", c.Host+","+strconv.Itoa(c.Port))
	if c.User != "" || p != "radegast" {
		radek(&b, "user", c.User)
		radek(&b, "password", c.Pass)
	}
	if c.Proto == "newcamd" {
		k := c.Klic
		if k == "" {
			k = VychoziKlic
		}
		radek(&b, "key", k)
	}
	if c.Caid != "" {
		radek(&b, "caid", c.Caid)
	}
	if c.Ident != "" {
		radek(&b, "ident", c.Ident)
	}
	if c.Proto == "cccam" {
		ver := c.Verze
		if ver == "" {
			ver = v.Verze
		}
		radek(&b, "cccversion", ver)
		if c.Hops != "" {
			radek(&b, "cccmaxhops", c.Hops)
		}
		if v.Keepalive {
			radek(&b, "ccckeepalive", "1")
		}
	}
	if v.Neaktivita > 0 {
		radek(&b, "inactivitytimeout", strconv.Itoa(v.Neaktivita))
	}
	if p != "radegast" {
		radek(&b, "reconnecttimeout", "30")
	}
	g := c.Skupina
	if g == "" {
		g = strconv.Itoa(v.Skupina)
	}
	radek(&b, "group", g)
	b.WriteString("\n")
	return b.String()
}

func mezery(k string) string {
	if !reHex28.MatchString(k) {
		k = VychoziKlic
	}
	p := make([]string, 0, 14)
	for i := 0; i < 28; i += 2 {
		p = append(p, k[i:i+2])
	}
	return strings.Join(p, " ")
}

func komentarCaid(c Ctecka) string {
	if c.Ident == "" {
		return ""
	}
	out := []string{}
	for _, x := range strings.Split(c.Ident, ";") {
		a, ids, _ := strings.Cut(x, ":")
		for _, i := range strings.Split(ids, ",") {
			out = append(out, a+":"+i)
		}
	}
	sort.Strings(out)
	return " # " + strings.Join(out, ",")
}

// ── kontrola portů (PREVOD_PORTY_V1, 2. 12. 2026; uživatel: „měl by zkontrolovat porty a upozornit“) ──

var reListen = regexp.MustCompile(`(?im)^[ \t]*SERVER[ \t]+LISTEN[ \t]+PORT[ \t]*:[ \t]*([0-9]+)`)

// PortCCcam: SERVER LISTEN PORT z CCcam.cfg; 0 = není uvedený
func PortCCcam(t string) int {
	if m := reListen.FindStringSubmatch(t); m != nil {
		p, _ := strconv.Atoi(m[1])
		return p
	}
	return 0
}

// SekcePort: hodnota „port“ v sekci [sekce] oscam.conf/ncam.conf; ok = sekce existuje
func SekcePort(conf, sekce string) (string, bool) {
	v, ok := "", false
	in := false
	for _, r := range strings.Split(conf, "\n") {
		r = strings.TrimSpace(r)
		if r == "" || r[0] == '#' || r[0] == ';' {
			continue
		}
		if strings.HasPrefix(r, "[") {
			in = strings.EqualFold(strings.Trim(r, "[] "), sekce)
			ok = ok || in
			continue
		}
		if k, h, j := strings.Cut(r, "="); in && j && strings.EqualFold(strings.TrimSpace(k), "port") {
			v = strings.TrimSpace(strings.SplitN(h, "#", 2)[0])
		}
	}
	return v, ok
}

// Porty: „12000,12001“ → čísla (OSCam u [cccam] bere až 4 porty)
func Porty(v string) []int {
	out := []int{}
	for _, x := range strings.FieldsFunc(v, func(r rune) bool { return r == ',' || r == ' ' || r == ';' }) {
		x, _, _ = strings.Cut(x, "@")
		if p, err := strconv.Atoi(strings.TrimSpace(x)); err == nil && p > 0 && p < 65536 {
			out = append(out, p)
		}
	}
	return out
}

// Naslouchajici: z výpisu `netstat -tlnp` port → program (bez PID)
func Naslouchajici(netstat string) map[int]string {
	out := map[int]string{}
	for _, r := range strings.Split(netstat, "\n") {
		f := strings.Fields(r)
		if len(f) < 6 || !strings.HasPrefix(f[0], "tcp") || !strings.EqualFold(f[5], "LISTEN") {
			continue
		}
		a := f[3]
		p, err := strconv.Atoi(a[strings.LastIndex(a, ":")+1:])
		if err != nil {
			continue
		}
		prog := "-"
		if len(f) > 6 {
			_, prog, _ = strings.Cut(f[6], "/")
			if prog == "" {
				prog = f[6]
			}
		}
		if _, byl := out[p]; !byl || out[p] == "-" {
			out[p] = prog
		}
	}
	return out
}

// KontrolaPortu: upozornění pro uživatele (F: / [account]) převáděné do OSCamu/NCamu.
// conf = obsah oscam.conf/ncam.conf ("" = soubor není), ccPort = SERVER LISTEN PORT ze zdroje (0 = neznámý),
// nasl = naslouchající porty v přijímači (nil = nezjištěno), emu = „OSCam“ / „NCam“, jmConf = oscam.conf / ncam.conf.
func KontrolaPortu(conf string, confExistuje bool, ccPort int, nasl map[int]string, emu, jmConf string) []string {
	var v []string
	chtene := ccPort
	if chtene == 0 {
		chtene = 12000
	}
	if !confExistuje {
		return []string{fmt.Sprintf("V cílové složce není %s – port pro kamarády nemůžu zkontrolovat. %s musí mít v %s sekci [cccam] s port = %d.", jmConf, emu, jmConf, chtene)}
	}
	hod, ok := SekcePort(conf, "cccam")
	porty := Porty(hod)
	if !ok || len(porty) == 0 {
		return []string{fmt.Sprintf("%s nemá zapnutý CCcam server – kamarádi se nepřipojí. Doplň do %s:\n[cccam]\nport = %d", emu, jmConf, chtene)}
	}
	ps := []string{}
	sedi := false
	for _, p := range porty {
		ps = append(ps, strconv.Itoa(p))
		sedi = sedi || p == ccPort
	}
	if ccPort > 0 && !sedi {
		v = append(v, fmt.Sprintf("%s poslouchá pro CCcam na portu %s, ale CCcam měl port %d – kamarádi by si museli port změnit. Jinak nastav v %s v sekci [cccam] port = %d.", emu, strings.Join(ps, ","), ccPort, jmConf, ccPort))
	}
	if nasl != nil {
		for _, p := range porty {
			prog, ok := nasl[p]
			l := strings.ToLower(prog)
			switch {
			case !ok:
				v = append(v, fmt.Sprintf("Na portu %d teď v přijímači nic neposlouchá – po restartu softcamu by měl %s; když ani pak ne, zkontroluj, že běží.", p, emu))
			case prog != "-" && !strings.Contains(l, "oscam") && !strings.Contains(l, "ncam"):
				v = append(v, fmt.Sprintf("Port %d v přijímači drží %s – dokud poběží, %s ho nedostane. Vypni ho (Pluginy a softcamy) nebo zvol jiný port.", p, prog, emu))
			}
		}
	}
	if len(v) == 0 {
		v = append(v, fmt.Sprintf("✓ Port pro kamarády je v pořádku: %s přijímá CCcam na portu %s.", emu, strings.Join(ps, ",")))
	}
	return v
}
