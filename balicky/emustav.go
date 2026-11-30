package balicky

// Stav softcamu (28. 11. 2026, uživatel: „nevidím žádné info ze spuštěného oscamu nebo jiného emulátoru, zda běží“):
// běžící emulátory (proces, jak dlouho běží) a u OSCamu/NCamu stav z jeho webového rozhraní (oscamapi.html?part=status):
// verze, doba běhu, čtečky/proxy (připojeno, chyba), klienti, aktuální kanál a čas ECM. Webif se volá z přijímače
// (curl s digest přihlášením z oscam.conf) na jeho adrese v síti – httpallowed často nepovoluje 127.0.0.1.

import (
	"encoding/xml"
	"errors"
	"strconv"
	"strings"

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
}

type StavSoftcamu struct {
	Procesy []ProcesEmu `json:"procesy"`
	Webif   string      `json:"webif,omitempty"` // proč stav z webif není
	Verze   string      `json:"verze,omitempty"`
	Uptime  int64       `json:"uptime,omitempty"`
	Ctecky  []Ctecka    `json:"ctecky"`
	Klienti []Ctecka    `json:"klienti"`
	Aktivni string      `json:"aktivni,omitempty"` // softcam zvolený v přijímači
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
	for _, r := range strings.Split(hlava, "\n") {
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
	if xmlText != "" {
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
