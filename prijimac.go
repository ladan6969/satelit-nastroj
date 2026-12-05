package main

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"satelit-nastroj/box"
	"strings"
	"sync"
	"time"

	qrcode "github.com/skip2/go-qrcode"
)

// PRIJIMAC_V1 (4. 12. 2026, uživatel: „e2 studio jiná cesta – přes doplněk“): E2 Studio běží přímo v přijímači jako
// služba (doplněk Enigma2 + /etc/init.d/e2studio) a otevírá se v prohlížeči na libovolném zařízení v domácí síti
// (iPhone, iPad, Android, Mac, PC): http://<IP přijímače>:47613. Zapíná se SAT_V_PRIJIMACI=1.
//
//   - Přístup: kód z televize (doplněk ho ukáže i s QR, platí 10 min, jednou) nebo heslo root přijímače (ověří se
//     přihlášením SSH na 127.0.0.1). Pak cookie na 90 dní (relace v ~/.config/E2Studio/relace.json).
//     Volání API dál potřebují i token stránky (?t=) – jiné weby v prohlížeči program ovládat nemohou.
//   - Host: jen IP adresa nebo jméno bez tečky (hostname, mDNS bez .local ne) – ochrana proti DNS rebindingu.
//   - Připojení k přijímači: program je root ve stejném přijímači → svůj klíč zapíše do authorized_keys roota
//     a připojuje se SSH na 127.0.0.1 klíčem (zbytek programu se tak nemusel měnit).
var vPrijimaci = os.Getenv("SAT_V_PRIJIMACI") == "1"

const relaceCookie = "e2studio"
const relaceDni = 90

type relaceSklad struct {
	mu     sync.Mutex
	m      map[string]time.Time
	soubor string
	kod    string // jednorázový kód z televize
	kodDo  time.Time
	spatne int // špatné pokusy o kód / heslo za sebou
	stopDo time.Time
}

var relace = &relaceSklad{m: map[string]time.Time{}}

func (s *relaceSklad) nacti() {
	d, err := os.UserConfigDir()
	if err != nil {
		return
	}
	s.soubor = filepath.Join(d, "E2Studio", "relace.json")
	if b, err := os.ReadFile(s.soubor); err == nil {
		_ = json.Unmarshal(b, &s.m)
	}
}

func (s *relaceSklad) uloz() { // volá se se zámkem
	if s.soubor == "" {
		return
	}
	for k, v := range s.m {
		if time.Now().After(v) {
			delete(s.m, k)
		}
	}
	_ = os.MkdirAll(filepath.Dir(s.soubor), 0o700)
	b, _ := json.Marshal(s.m)
	_ = os.WriteFile(s.soubor, b, 0o600)
}

func nahodneHex(n int) string { b := make([]byte, n); rand.Read(b); return hex.EncodeToString(b) }

func (s *relaceSklad) nova(w http.ResponseWriter) {
	t := nahodneHex(24)
	s.mu.Lock()
	s.m[t] = time.Now().Add(relaceDni * 24 * time.Hour)
	s.spatne = 0
	s.uloz()
	s.mu.Unlock()
	http.SetCookie(w, &http.Cookie{Name: relaceCookie, Value: t, Path: "/", MaxAge: relaceDni * 86400, HttpOnly: true, SameSite: http.SameSiteStrictMode})
}

func (s *relaceSklad) platna(r *http.Request) bool {
	c, err := r.Cookie(relaceCookie)
	if err != nil || len(c.Value) != 48 {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	do, ok := s.m[c.Value]
	return ok && time.Now().Before(do)
}

func (s *relaceSklad) zrus(r *http.Request) {
	if c, err := r.Cookie(relaceCookie); err == nil {
		s.mu.Lock()
		delete(s.m, c.Value)
		s.uloz()
		s.mu.Unlock()
	}
}

// kodTV: platný kód pro televizi (nový po použití, po 10 min nebo po 5 špatných pokusech)
func (s *relaceSklad) kodTV() (string, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.kod == "" || time.Now().After(s.kodDo) {
		n, _ := rand.Int(rand.Reader, big.NewInt(1000000))
		s.kod = fmt.Sprintf("%06d", n.Int64())
		s.kodDo = time.Now().Add(10 * time.Minute)
	}
	return s.kod, int(time.Until(s.kodDo).Seconds())
}

// zastaveno: po 5 špatných pokusech minuta pauza (kód má milion možností, heslo ověřuje SSH)
func (s *relaceSklad) zastaveno() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return time.Now().Before(s.stopDo)
}

func (s *relaceSklad) spatny() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.spatne++
	if s.spatne >= 5 {
		s.spatne = 0
		s.stopDo = time.Now().Add(time.Minute)
		s.kod = "" // nový kód na televizi
	}
}

func (s *relaceSklad) overKod(k string) bool {
	k = strings.TrimSpace(k)
	s.mu.Lock()
	ok := s.kod != "" && time.Now().Before(s.kodDo) && len(k) == 6 && subtle.ConstantTimeCompare([]byte(k), []byte(s.kod)) == 1
	if ok {
		s.kod = "" // jednorázový
	}
	s.mu.Unlock()
	return ok
}

// hostPovolen: Host je IP adresa (s portem) nebo jméno bez tečky – cizí doména (DNS rebinding) ne
func hostPovolen(host string) bool {
	h, _, err := net.SplitHostPort(host)
	if err != nil {
		h = host
	}
	h = strings.Trim(h, "[]")
	if net.ParseIP(h) != nil {
		return true
	}
	return h != "" && !strings.Contains(h, ".")
}

// zMistni: požadavek přímo z přijímače (doplněk Enigma2) – pro /tv/kod
func zMistni(r *http.Request) bool {
	h, _, _ := net.SplitHostPort(r.RemoteAddr)
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

// pripravMistniKlic: klíč programu do authorized_keys roota (jsme root ve stejném přijímači) – SSH na 127.0.0.1 bez hesla
func pripravMistniKlic() error {
	radek, err := box.MistniKlic()
	if err != nil {
		return err
	}
	domov := "/home/root"
	if b, err := os.ReadFile("/etc/passwd"); err == nil {
		for _, l := range strings.Split(string(b), "\n") {
			if p := strings.Split(l, ":"); len(p) >= 6 && p[0] == "root" && p[5] != "" {
				domov = p[5]
			}
		}
	}
	soubory := []string{filepath.Join(domov, ".ssh", "authorized_keys")}
	if st, err := os.Stat("/etc/dropbear"); err == nil && st.IsDir() {
		soubory = append(soubory, "/etc/dropbear/authorized_keys")
	}
	telo := strings.Fields(radek)[1]
	for _, f := range soubory {
		_ = os.MkdirAll(filepath.Dir(f), 0o700)
		b, _ := os.ReadFile(f)
		if strings.Contains(string(b), telo) {
			continue
		}
		pre := ""
		if len(b) > 0 && b[len(b)-1] != '\n' {
			pre = "\n"
		}
		fh, err := os.OpenFile(f, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
		if err != nil {
			return err
		}
		_, err = fh.WriteString(pre + radek + " e2studio-mistni\n")
		fh.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

// stranaPrihlaseni: přihlášení z telefonu / počítače (kód z televize nebo heslo root)
func stranaPrihlaseni(w http.ResponseWriter, chyba string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	ch := ""
	if chyba != "" {
		ch = `<p class="err">` + html.EscapeString(chyba) + `</p>`
	}
	fmt.Fprintf(w, `<!DOCTYPE html><html lang="cs"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>%s – přihlášení</title><style>
body{margin:0;font:17px/1.5 -apple-system,Segoe UI,Roboto,Arial,sans-serif;background:#eef2f7;color:#17202e}
.k{max-width:420px;margin:40px auto;background:#fff;border:1px solid #d9e0ea;border-radius:14px;padding:24px}
h1{font-size:1.35rem;margin:0 0 4px}p{margin:8px 0}.s{color:#566377;font-size:.93rem}
input{width:100%%;box-sizing:border-box;font-size:1.25rem;padding:10px 12px;border:1px solid #b9c4d3;border-radius:10px;margin:6px 0 12px}
input.kod{letter-spacing:.35em;text-align:center;font-size:1.6rem}
button{width:100%%;font-size:1.05rem;padding:11px;border:0;border-radius:10px;background:#1565c0;color:#fff}
.err{color:#b3261e;font-weight:600}hr{border:0;border-top:1px solid #e1e6ee;margin:22px 0}
</style></head><body><div class="k"><h1>%s</h1><p class="s">Běží v tomto přijímači. Přihlas se kódem z televize, nebo heslem uživatele root.</p>%s
<form method="post" action="/prihlaseni"><label>Kód z televize<input class="kod" name="kod" inputmode="numeric" autocomplete="one-time-code" maxlength="6" pattern="[0-9]{6}" placeholder="000000"></label>
<button type="submit">Přihlásit kódem</button></form>
<p class="s">Kód ukáže doplněk na televizi: Menu → Pluginy → E2 Studio.</p><hr>
<form method="post" action="/prihlaseni"><label>Heslo root přijímače<input type="password" name="heslo" autocomplete="current-password"></label>
<button type="submit">Přihlásit heslem</button></form></div></body></html>`, nazev, nazev, ch)
}

// obsluhaPrihlaseni: GET/POST /prihlaseni, /odhlasit, /tv/kod (jen z přijímače)
func obsluhaPrihlaseni(m *http.ServeMux) {
	m.HandleFunc("/prihlaseni", func(w http.ResponseWriter, r *http.Request) {
		if !hostPovolen(r.Host) {
			w.WriteHeader(403)
			return
		}
		if r.Method != "POST" {
			if k := r.URL.Query().Get("k"); k != "" { // QR z televize
				if !relace.zastaveno() && relace.overKod(k) {
					relace.nova(w)
					http.Redirect(w, r, "/", http.StatusSeeOther)
					return
				}
				relace.spatny()
				stranaPrihlaseni(w, "Kód z QR už neplatí – na televizi se ukázal nový.")
				return
			}
			stranaPrihlaseni(w, "")
			return
		}
		if relace.zastaveno() {
			stranaPrihlaseni(w, "Moc špatných pokusů – zkus to za minutu.")
			return
		}
		_ = r.ParseForm()
		if k := r.PostForm.Get("kod"); k != "" {
			if relace.overKod(k) {
				relace.nova(w)
				http.Redirect(w, r, "/", http.StatusSeeOther)
				return
			}
			relace.spatny()
			stranaPrihlaseni(w, "Kód nesedí nebo už neplatí. Na televizi je vždy platný ten, který je zrovna vidět.")
			return
		}
		if hs := r.PostForm.Get("heslo"); hs != "" || r.PostForm.Has("heslo") {
			if box.OverHesloMistne(hs) {
				relace.nova(w)
				http.Redirect(w, r, "/", http.StatusSeeOther)
				return
			}
			relace.spatny()
			stranaPrihlaseni(w, "Heslo nesedí (nebo přijímač přihlášení heslem přes SSH nepovoluje – použij kód z televize).")
			return
		}
		stranaPrihlaseni(w, "")
	})
	m.HandleFunc("/odhlasit", func(w http.ResponseWriter, r *http.Request) {
		relace.zrus(r)
		http.SetCookie(w, &http.Cookie{Name: relaceCookie, Value: "", Path: "/", MaxAge: -1})
		http.Redirect(w, r, "/prihlaseni", http.StatusSeeOther)
	})
	m.HandleFunc("/tv/kod", func(w http.ResponseWriter, r *http.Request) { // doplněk na televizi: kód + adresy pro QR
		if !zMistni(r) {
			w.WriteHeader(403)
			return
		}
		k, zbyva := relace.kodTV()
		w.Header().Set("Content-Type", "application/json")
		a := adresyPrijimace()
		json.NewEncoder(w).Encode(map[string]any{"kod": k, "zbyva": zbyva, "port": portPrijimace(), "verze": verze, "adresy": a})
	})
	// QR pro televizi: adresa s kódem – telefon ho naskenuje a je přihlášený (velikost ?px=, výchozí 360)
	m.HandleFunc("/tv/qr.png", func(w http.ResponseWriter, r *http.Request) {
		if !zMistni(r) {
			w.WriteHeader(403)
			return
		}
		a := adresyPrijimace()
		if len(a) == 0 {
			w.WriteHeader(503)
			return
		}
		k, _ := relace.kodTV()
		px := 360
		fmt.Sscan(r.URL.Query().Get("px"), &px)
		if px < 120 || px > 1000 {
			px = 360
		}
		png, err := qrcode.Encode("http://"+net.JoinHostPort(a[0], portPrijimace())+"/prihlaseni?k="+k, qrcode.Medium, px)
		if err != nil {
			w.WriteHeader(500)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "no-store")
		w.Write(png)
	})
}

func portPrijimace() string {
	if p := os.Getenv("SAT_PORT"); p != "" {
		return p
	}
	return pevnyPort
}

// adresyPrijimace: IPv4 adresy přijímače v domácí síti (první = pro QR); VPN tunely a dockery ne
func adresyPrijimace() []string {
	var a []string
	rozhr, _ := net.Interfaces()
	for _, ri := range rozhr {
		if ri.Flags&net.FlagUp == 0 || ri.Flags&net.FlagLoopback != 0 || ri.Flags&net.FlagPointToPoint != 0 ||
			strings.HasPrefix(ri.Name, "docker") || strings.HasPrefix(ri.Name, "wg") || strings.HasPrefix(ri.Name, "tun") {
			continue
		}
		adr, _ := ri.Addrs()
		for _, x := range adr {
			if n, ok := x.(*net.IPNet); ok {
				if v := n.IP.To4(); v != nil && v.IsPrivate() {
					a = append(a, v.String())
				}
			}
		}
	}
	return a
}
