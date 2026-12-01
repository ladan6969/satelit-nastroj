package balicky

// Stav softcamu (28. 11. 2026, uživatel: „nevidím žádné info ze spuštěného oscamu nebo jiného emulátoru, zda běží“):
// běžící emulátory (proces, jak dlouho běží) a u OSCamu/NCamu stav z jeho webového rozhraní (oscamapi.html?part=status):
// verze, doba běhu, čtečky/proxy (připojeno, chyba), klienti, aktuální kanál a čas ECM. Webif se volá z přijímače
// (curl s digest přihlášením z oscam.conf) na jeho adrese v síti – httpallowed často nepovoluje 127.0.0.1.

import (
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"satelit-nastroj/box"
)

type ProcesEmu struct {
	Nazev string `json:"nazev"`
	PID   int    `json:"pid"`
	Bezi  int64  `json:"bezi"` // sekund
}

type Ctecka struct {
	Nazev    string `json:"nazev"`
	Typ      string `json:"typ"` // r čtečka karty, p proxy (síť), c klient
	Protokol string `json:"protokol"`
	Stav     string `json:"stav"`
	IP       string `json:"ip"`
	Kanal    string `json:"kanal"`
	ECM      string `json:"ecm"`
	Online   int64  `json:"online"`
	// EMU_DALSI_V1 (CCcam, mgcamd)
	Karty int    `json:"karty,omitempty"`
	Caid  string `json:"caid,omitempty"`
	Info  string `json:"info,omitempty"`
}

// SdileniCaid: souhrn sdílených karet CCcamu podle CAID
type SdileniCaid struct {
	Caid   string `json:"caid"`
	System string `json:"system"`
	Pocet  int    `json:"pocet"`
	MinHop int    `json:"minhop"`
}

// PoleECM: jeden údaj z /tmp/ecm.info (jen povolené klíče, nikdy řídicí slova)
type PoleECM struct {
	Klic    string `json:"klic"`
	Hodnota string `json:"hodnota"`
}

type StavSoftcamu struct {
	Procesy []ProcesEmu   `json:"procesy"`
	Webif   string        `json:"webif,omitempty"` // proč stav z webif není
	Verze   string        `json:"verze,omitempty"`
	Uptime  int64         `json:"uptime,omitempty"`
	Ctecky  []Ctecka      `json:"ctecky"`
	Klienti []Ctecka      `json:"klienti"`
	Aktivni string        `json:"aktivni,omitempty"` // softcam zvolený v přijímači
	Zdroj   string        `json:"zdroj,omitempty"`   // odkud jsou podrobnosti: oscam, cccam, mgcamd
	Sdileni []SdileniCaid `json:"sdileni,omitempty"` // CCcam: sdílené karty podle CAID
	PocetSd int           `json:"pocetsd,omitempty"`
	ECMInfo []PoleECM     `json:"ecminfo,omitempty"` // poslední ECM (/tmp/ecm.info)
	CI      []CISlot      `json:"ci,omitempty"`      // CI sloty (CI_V1)
	CIPom   string        `json:"cipom,omitempty"`   // proč nejsou podrobnosti modulu (pomocník)
}

// CISlot: slot pro CI modul (CI_V1, 30. 11. 2026, uživatel: „a co čtení pokud má ci slot“)
type CISlot struct {
	Slot   int      `json:"slot"`
	Stav   int      `json:"stav"` // z Enigmy: 0 prázdný, 1 inicializace, 2 připraven; -1 neznámo (bez pomocníka)
	Modul  string   `json:"modul,omitempty"`
	Caid   []string `json:"caid,omitempty"`
	Vice   string   `json:"vice,omitempty"`   // canDescrambleMultipleServices: no/yes/auto
	Pin    bool     `json:"pin,omitempty"`    // je zapnutý pevný PIN (hodnota se nečte)
	Tuner  string   `json:"tuner,omitempty"`  // za kterým tunerem je CI zapojený (/proc/stb/tsmux/ciN_input)
	Kanaly int      `json:"kanaly,omitempty"` // přiřazené kanály/poskytovatelé z /etc/enigma2/ciN.xml
}

type xmlOscam struct {
	Version string `xml:"version,attr"`
	Uptime  int64  `xml:"uptime,attr"`
	Clients []struct {
		Type     string `xml:"type,attr"`
		Name     string `xml:"name,attr"`
		Protocol string `xml:"protocol,attr"`
		Request  struct {
			ECMTime string `xml:"ecmtime,attr"`
			Text    string `xml:",chardata"`
		} `xml:"request"`
		Times struct {
			Online int64 `xml:"online,attr"`
		} `xml:"times"`
		Connection struct {
			IP   string `xml:"ip,attr"`
			Text string `xml:",chardata"`
		} `xml:"connection"`
	} `xml:"status>client"`
}

const stavSkript = `U=$(cut -d' ' -f1 /proc/uptime | cut -d. -f1)
for p in /proc/[0-9]*; do n=$(basename "$(tr '\0' '\n' < $p/cmdline 2>/dev/null | head -n 1)")
 case "$n" in oscam*|ncam*|CCcam*|cccam*|gbox*|mgcamd*|wicardd*|doscam*|newcs*|camd3*) s=$(cut -d' ' -f22 $p/stat 2>/dev/null); echo "P|$n|${p#/proc/}|$((U - ${s:-0} / 100))";; esac
done
readlink /etc/init.d/softcam 2>/dev/null | sed 's/^/A|/'
for c in /dev/ci[0-9]*; do [ -e "$c" ] || continue; n=${c#/dev/ci}; t=$(cat /proc/stb/tsmux/ci${n}_input 2>/dev/null); k=0; [ -f /etc/enigma2/ci$n.xml ] && k=$(grep -ciE '<(service|provider|caid) ' /etc/enigma2/ci$n.xml); echo "CI|$n|$t|$k"; done
[ -f /tmp/ecm.info ] && sed -n '/^[[:space:]]*[cC][wW]/!s/^/E|/p' /tmp/ecm.info
CP=$(pidof $(ls /usr/bin 2>/dev/null | grep -iE '^cccam' | head -n 3) 2>/dev/null | cut -d' ' -f1)
if [ -n "$CP" ]; then
 CF=$(tr '\0' '\n' < /proc/$CP/cmdline | grep -A1 -x -- -C | tail -n 1); case "$CF" in ""|-*) CF="";; esac
 [ -n "$CF" ] || for f in /var/etc/CCcam.cfg /etc/CCcam.cfg /usr/keys/CCcam.cfg; do [ -f "$f" ] && { CF=$f; break; }; done
 cv() { [ -f "$CF" ] && grep -i "^[[:space:]]*$1[[:space:]]*:" "$CF" | tail -n 1 | cut -d: -f2- | sed 's/^[[:space:]]*//;s/[[:space:]]*$//'; }
 WP=$(cv "WEBINFO LISTEN PORT"); WP=${WP:-16001}; WU=$(cv "WEBINFO USERNAME"); WH=$(cv "WEBINFO PASSWORD")
 A=""; [ -n "$WU" ] && A="$WU:$WH@"
 for s in servers shares; do wget -qO- -T 5 "http://${A}127.0.0.1:$WP/$s" 2>/dev/null | sed -n '/<PRE>/,/<\/PRE>/p' | sed 's/<[^>]*>//g' | sed "s/^/C$s|/"; done
 echo "CP|$WP"
fi
if pidof $(ls /usr/bin 2>/dev/null | grep -iE '^mgcamd' | head -n 3) >/dev/null 2>&1; then
 [ -f /tmp/mgstat.info ] && sed 's/^/MS|/' /tmp/mgstat.info; [ -f /tmp/mgshare.info ] && sed 's/^/MH|/' /tmp/mgshare.info
fi
D=$(for p in /proc/[0-9]*; do n=$(tr '\0' '\n' < $p/cmdline 2>/dev/null); case "$(basename "$(echo "$n" | head -n 1)")" in oscam*|ncam*)
 d=$(echo "$n" | grep -A1 -E '^(-c|--config-dir)$' | tail -1); case "$d" in ""|-*) d=$(echo "$n" | sed -n 's/^--config-dir=//p;s/^-c//p' | head -n 1);; esac; echo "$d"; break;; esac; done)
[ -z "$D" ] && exit 0
C="$D/oscam.conf"; [ -f "$C" ] || C="$D/ncam.conf"; [ -f "$C" ] || { echo "W|konfigurace webif nenalezena"; exit 0; }
w() { sed -n '/^\[webif\]/,/^\[/p' "$C" | grep -i "^[[:space:]]*$1[[:space:]]*=" | head -n 1 | cut -d= -f2- | sed 's/^[[:space:]]*//;s/[[:space:]]*$//'; }
P=$(w httpport); [ -z "$P" ] || [ "$P" = 0 ] && { echo "W|webové rozhraní OSCamu je vypnuté (httpport v oscam.conf)"; exit 0; }
S=http; case "$P" in +*) S=https; P=${P#+};; esac
IP=$(ip -4 route get 1.1.1.1 2>/dev/null | grep -o 'src [0-9.]*' | cut -d' ' -f2); [ -n "$IP" ] || IP=127.0.0.1
command -v curl >/dev/null || { echo "W|v přijímači chybí curl"; exit 0; }
for a in oscamapi.html ncamapi.html; do
 X=$(curl -sk --max-time 6 --digest -u "$(w httpuser):$(w httppwd)" "$S://$IP:$P/$a?part=status" 2>/dev/null)
 case "$X" in *"<status"*) echo "X|"; echo "$X"; exit 0;; esac
done
echo "W|webové rozhraní OSCamu neodpovídá (přihlášení nebo httpallowed v oscam.conf)"`

// StavSoftcamu: běžící emulátory a stav OSCamu/NCamu
// curlZkouseno: doinstalovat curl zkusit jen jednou za běh programu (stav se načítá opakovaně)
var curlZkouseno bool

func StavSoftcamuZjisti() (*StavSoftcamu, error) {
	if !curlZkouseno { // NASTROJE_V1: OpenPLi a OpenViX curl nemají – stav OSCamu se čte přes jeho webové rozhraní
		curlZkouseno = true
		box.Zajisti(nil, box.Curl)
	}
	o, err := box.Prikaz(stavSkript)
	if err != nil && o == "" {
		return nil, errors.New("přijímač neodpovídá")
	}
	s := &StavSoftcamu{Procesy: []ProcesEmu{}, Ctecky: []Ctecka{}, Klienti: []Ctecka{}}
	hlava, xmlText, _ := strings.Cut(o, "X|\n")
	vid := map[string]int{}
	var ecm, ccS, ccSh, mgS, mgH []string
	ccam := false
	for _, r := range strings.Split(hlava, "\n") {
		if pfx, zb, ok := strings.Cut(r, "|"); ok {
			switch pfx {
			case "E":
				ecm = append(ecm, zb)
				continue
			case "Cservers":
				ccS = append(ccS, zb)
				continue
			case "Cshares":
				ccSh = append(ccSh, zb)
				continue
			case "CP":
				ccam = true
				continue
			case "MS":
				mgS = append(mgS, zb)
				continue
			case "MH":
				mgH = append(mgH, zb)
				continue
			case "CI":
				f := strings.Split(zb, "|")
				if n, err := strconv.Atoi(f[0]); err == nil {
					c := CISlot{Slot: n, Stav: -1}
					if len(f) > 1 {
						c.Tuner = strings.TrimSpace(f[1])
					}
					if len(f) > 2 {
						c.Kanaly, _ = strconv.Atoi(strings.TrimSpace(f[2]))
					}
					s.CI = append(s.CI, c)
				}
				continue
			}
		}
		f := strings.SplitN(strings.TrimSpace(r), "|", 4)
		switch {
		case len(f) == 4 && f[0] == "P":
			pid, _ := strconv.Atoi(f[2])
			b, _ := strconv.ParseInt(f[3], 10, 64)
			// stejný softcam víckrát = hlídač a vlastní proces (OpenPLi: oscam --restart 2) – ukázat jednou, s delší dobou běhu
			if i, byl := vid[f[1]]; byl {
				if b > s.Procesy[i].Bezi {
					s.Procesy[i].Bezi = b
				}
				continue
			}
			vid[f[1]] = len(s.Procesy)
			s.Procesy = append(s.Procesy, ProcesEmu{f[1], pid, b})
		case len(f) >= 2 && f[0] == "A":
			s.Aktivni = strings.TrimPrefix(strings.TrimPrefix(f[1], "/etc/init.d/"), "softcam.")
		case len(f) >= 2 && f[0] == "W":
			s.Webif = f[1]
		}
	}
	s.ECMInfo = rozeberECM(ecm)
	if len(s.CI) > 0 {
		ciZPomocnika(s)
	}
	if ccam {
		s.Zdroj = "cccam"
		s.Ctecky = append(s.Ctecky, rozeberCCcamServery(ccS)...)
		s.Sdileni, s.PocetSd = rozeberCCcamSdileni(ccSh)
		if len(ccS) == 0 {
			s.Webif = "informační stránka CCcamu neodpovídá (WEBINFO LISTEN PORT v CCcam.cfg)"
		}
	}
	if len(mgS) > 0 || len(mgH) > 0 {
		s.Zdroj = "mgcamd"
		var v string
		var c []Ctecka
		v, c = rozeberMgcamd(mgS, mgH)
		if s.Verze == "" {
			s.Verze = v
		}
		s.Ctecky = append(s.Ctecky, c...)
	}
	if xmlText != "" {
		s.Zdroj = "oscam"
		var x xmlOscam
		if xml.Unmarshal([]byte(xmlText), &x) != nil {
			s.Webif = "stav z webového rozhraní nejde přečíst"
			return s, nil
		}
		s.Verze, s.Uptime = x.Version, x.Uptime
		for _, c := range x.Clients {
			ct := Ctecka{Nazev: c.Name, Typ: c.Type, Protokol: c.Protocol, Stav: strings.TrimSpace(c.Connection.Text), IP: c.Connection.IP,
				Kanal: strings.TrimSpace(c.Request.Text), ECM: c.Request.ECMTime, Online: c.Times.Online}
			switch c.Type {
			case "r", "p":
				s.Ctecky = append(s.Ctecky, ct)
			case "c":
				s.Klienti = append(s.Klienti, ct)
			}
		}
	}
	return s, nil
}

// ── CCcam, mgcamd, ecm.info (EMU_DALSI_V1, 30. 11. 2026; uživatel: „zobrazení podrobností softcamu u readeru cccam a newcamd“) ──

// povolené údaje z /tmp/ecm.info – řídicí slova (cw0/cw1) se nikdy neukazují
var klicECM = map[string]string{"caid": "CAID", "pid": "PID", "prov": "Provider", "provid": "Provider", "provider": "Provider", "chid": "CHID",
	"reader": "Reader", "from": "Odkud", "protocol": "Protokol", "hops": "Hopů", "ecm time": "Čas ECM", "using": "Protokol",
	"address": "Odkud", "source": "Zdroj", "system": "Systém", "decode": "Dekódování", "server": "Server", "response time": "Čas ECM"}

func rozeberECM(r []string) []PoleECM {
	out := []PoleECM{}
	vid := map[string]bool{}
	for _, x := range r {
		k, v, ok := strings.Cut(x, ":")
		if !ok {
			continue
		}
		k = strings.ToLower(strings.TrimSpace(k))
		v = strings.TrimSpace(v)
		n, ok := klicECM[k]
		if !ok || v == "" || vid[n] || strings.HasPrefix(k, "cw") || strings.EqualFold(v, "unknown") {
			continue
		}
		vid[n] = true
		if n == "Čas ECM" {
			if f, err := strconv.ParseFloat(strings.Fields(v)[0], 64); err == nil && f < 60 {
				v = strconv.Itoa(int(f*1000+0.5)) + " ms"
			}
		}
		out = append(out, PoleECM{n, v})
	}
	return out
}

// bunky: řádek ASCII tabulky CCcamu „|a |b |…|“ → buňky bez okrajových mezer
func bunky(r string) []string {
	r = strings.TrimSpace(r)
	if !strings.HasPrefix(r, "|") {
		return nil
	}
	c := strings.Split(strings.Trim(r, "|"), "|")
	for i := range c {
		c[i] = strings.TrimSpace(c[i])
	}
	return c
}

// rozeberCCcamServery: stránka /servers – Host | Connected | Type | Version | NodeID | Cards | CAID/Idents (další idents na řádcích s prázdným Host)
func rozeberCCcamServery(r []string) []Ctecka {
	out := []Ctecka{}
	for _, x := range r {
		c := bunky(x)
		if len(c) < 7 || c[0] == "Host" {
			continue
		}
		cid := ""
		if f := strings.Fields(c[6]); len(f) >= 2 {
			cid = strings.ToUpper(strings.SplitN(f[1], ":", 2)[0])
		}
		if c[0] == "" {
			if len(out) > 0 && cid != "" && !strings.Contains(out[len(out)-1].Caid, cid) {
				out[len(out)-1].Caid += ", " + cid
			}
			continue
		}
		k, _ := strconv.Atoi(c[5])
		ct := Ctecka{Nazev: c[0], Typ: "p", Protokol: c[2], Karty: k, Caid: cid, Stav: "OFFLINE", Info: "nepřipojeno"}
		if c[1] != "" {
			ct.Stav, ct.Info = "CONNECTED", "spojení "+c[1]
			if c[3] != "" {
				ct.Info += " · server CCcam " + c[3]
			}
		}
		out = append(out, ct)
	}
	return out
}

// rozeberCCcamSdileni: stránka /shares – souhrn podle CAID (počet, systém, nejmenší počet hopů)
func rozeberCCcamSdileni(r []string) ([]SdileniCaid, int) {
	m := map[string]*SdileniCaid{}
	var poradi []string
	n := 0
	for _, x := range r {
		c := bunky(x)
		if len(c) < 6 || c[0] == "" || c[0] == "Host" {
			continue
		}
		v, err := strconv.ParseUint(c[2], 16, 32)
		if err != nil {
			continue
		}
		caid := fmt.Sprintf("%04X", v)
		hop := 99
		if f := strings.Fields(c[5]); len(f) > 0 {
			if h, err := strconv.Atoi(f[0]); err == nil {
				hop = h
			}
		}
		n++
		if m[caid] == nil {
			m[caid] = &SdileniCaid{Caid: caid, System: c[3], MinHop: hop}
			poradi = append(poradi, caid)
		}
		m[caid].Pocet++
		if hop < m[caid].MinHop {
			m[caid].MinHop = hop
		}
	}
	out := []SdileniCaid{}
	for _, k := range poradi {
		out = append(out, *m[k])
	}
	return out, n
}

// rozeberMgcamd: /tmp/mgstat.info (verze, servery po protokolech: host:port, reconnecty, ECM, CW, průměr) a
// /tmp/mgshare.info („newcamd route 0D97:uživatel:host:port:cardserver EMM OFF online“)
func rozeberMgcamd(stat, share []string) (string, []Ctecka) {
	verze := ""
	out := []Ctecka{}
	idx := map[string]int{}
	proto := ""
	for i, x := range stat {
		t := strings.TrimSpace(x)
		if i == 0 && strings.HasPrefix(t, "Mgcamd") {
			if f := strings.Fields(t); len(f) > 1 {
				verze = "mgcamd " + strings.TrimPrefix(f[1], "v")
			}
			continue
		}
		if t == "" {
			proto = ""
			continue
		}
		if strings.HasSuffix(t, ":") && !strings.Contains(t, "\t") && !strings.Contains(t, " ") {
			proto = strings.ToLower(strings.TrimSuffix(t, ":"))
			continue
		}
		if proto == "" || strings.HasPrefix(t, "Host") {
			continue
		}
		f := strings.Split(x, "\t")
		hp := strings.ReplaceAll(strings.TrimSpace(f[0]), " ", "")
		if !strings.Contains(hp, ":") {
			continue
		}
		ct := Ctecka{Nazev: hp, Typ: "p", Protokol: proto, Stav: "?"}
		if len(f) >= 6 {
			ct.Info = "reconnectů " + strings.TrimSpace(f[1]) + " · ECM " + strings.TrimSpace(f[3]) + " · CW " + strings.TrimSpace(f[4])
			ct.ECM = strings.TrimSpace(f[5])
			if ct.ECM == "0" {
				ct.ECM = ""
			}
		}
		idx[hp] = len(out)
		out = append(out, ct)
	}
	for _, x := range share {
		f := strings.Fields(x)
		if len(f) < 3 || f[1] != "route" {
			continue
		}
		p := strings.Split(f[2], ":")
		if len(p) < 4 {
			continue
		}
		hp := p[2] + ":" + p[3]
		i, ok := idx[hp]
		if !ok {
			idx[hp] = len(out)
			out = append(out, Ctecka{Nazev: hp, Typ: "p", Protokol: strings.ToLower(f[0])})
			i = len(out) - 1
		}
		c := &out[i]
		if !strings.Contains(c.Caid, strings.ToUpper(p[0])) {
			if c.Caid != "" {
				c.Caid += ", "
			}
			c.Caid += strings.ToUpper(p[0])
		}
		switch strings.ToLower(f[len(f)-1]) {
		case "online":
			c.Stav = "CONNECTED"
		case "offline":
			if c.Stav != "CONNECTED" {
				c.Stav = "OFFLINE"
			}
		}
		if p[1] != "" && !strings.Contains(c.Info, "účet ") {
			if c.Info != "" {
				c.Info += " · "
			}
			c.Info += "účet " + p[1]
		}
	}
	return verze, out
}

// ciZPomocnika: stav modulu, jméno a CAID umí říct jen Enigma za běhu → pomocník E2 Studia (verze 5+, příkaz „ci“)
func ciZPomocnika(s *StavSoftcamu) {
	bezi, v := box.Pomocnik()
	if !bezi {
		s.CIPom = "podrobnosti modulu (název, CAID) ukáže pomocník E2 Studia – nainstaluj ho v sekci Přijímač"
		return
	}
	if n, _ := strconv.Atoi(v); n < 5 {
		s.CIPom = "podrobnosti modulu (název, CAID) ukáže novější pomocník E2 Studia – aktualizuj ho v sekci Přijímač"
		return
	}
	odp, ok := box.PomocnikPrikaz("ci", 4*time.Second)
	if !ok || !strings.HasPrefix(odp, "ok ") {
		s.CIPom = "pomocník E2 Studia stav CI neřekl"
		return
	}
	var sl []CISlot
	if json.Unmarshal([]byte(strings.TrimPrefix(odp, "ok ")), &sl) != nil {
		s.CIPom = "stav CI od pomocníka nejde přečíst"
		return
	}
	s.CI = slucCI(s.CI, sl)
}

// slucCI: k údajům ze souborů (tuner, přiřazení) doplní údaje z Enigmy podle čísla slotu
func slucCI(soubory, enigma []CISlot) []CISlot {
	for _, e := range enigma {
		nasel := false
		for i := range soubory {
			if soubory[i].Slot == e.Slot {
				t, k := soubory[i].Tuner, soubory[i].Kanaly
				soubory[i] = e
				soubory[i].Tuner, soubory[i].Kanaly = t, k
				nasel = true
			}
		}
		if !nasel {
			soubory = append(soubory, e)
		}
	}
	return soubory
}
