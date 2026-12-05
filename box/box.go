// Package box: spojení s přijímačem Enigma2 – SSH (root), příkazy, zápis souborů, SFTP, OpenWebif API a hledání v síti.
// Všechny moduly programu mluví s přijímačem jen přes tento balíček (Fáze 0 E2 Studia, 28. 11. 2026).
package box

import (
	"bytes"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

// UA: User-Agent všech stahování programu (nastaví main podle verze).
var UA = "e2studio"

var (
	mu    sync.Mutex
	sat   *ssh.Client
	ip    string
	heslo string // pro samostatná spojení (terminál)
	ftp   *sftp.Client
)

var ErrNepripojeno = errors.New("přijímač není připojený")

// ErrHeslo: přijímač heslo odmítl; ErrBezSSH: SSH neodpovídá (čerstvý image bez hesla mívá jen telnet)
var (
	ErrHeslo   = errors.New("Přijímač odmítl heslo. Zadej heslo uživatele root, u mnoha přijímačů je prázdné.")
	ErrBezSSH  = errors.New("K přijímači se nejde připojit. Zkontroluj IP adresu a že je zapnutý a ve stejné síti.")
	ErrSSHVisi = errors.New("Přijímač na SSH odpověděl, ale přihlášení nedokončil ani za 25 s. Restartuj přijímač (nebo jen síťové služby) a zkus to znovu.")
)

// Etc: složka nastavení Enigma2; SAT_ETC jen pro zkoušky.
func Etc() string {
	if e := os.Getenv("SAT_ETC"); e != "" {
		return e
	}
	return "/etc/enigma2"
}

// Zkouska: běh proti zkušební složce (SAT_ETC) – nesahat na cron, softcam apod.
func Zkouska() bool { return os.Getenv("SAT_ETC") != "" }

func klient() *ssh.Client {
	mu.Lock()
	defer mu.Unlock()
	return sat
}

// soubeh: příkazy na hlavním spojení jeden po druhém. Dropbear (GigaBlue, openATV 7.5) shodí celé spojení, když se
// otevře nový kanál, zatímco jiným teče velký výstup (opkg list, 2 MB) – zjištěno 28. 11. 2026.
var soubeh = make(chan struct{}, 1)

// Prikaz spustí příkaz shellu na přijímači a vrátí stdout+stderr. Proměnná kvůli testům.
var Prikaz = func(c string) (string, error) {
	soubeh <- struct{}{}
	defer func() { <-soubeh }()
	s, err := Relace()
	if err != nil {
		return "", err
	}
	o, err := s.CombinedOutput(c)
	s.Close()
	return string(o), err
}

// Relace: nová SSH relace na hlavním spojení (pro příkazy se vstupem nebo proudem dat).
func Relace() (*ssh.Session, error) {
	k := klient()
	if k == nil {
		return nil, ErrNepripojeno
	}
	var err error
	for i := 0; i < 25; i++ { // kanál odmítnutý kvůli souběhu – chvíli zkoušet
		var s *ssh.Session
		if s, err = k.NewSession(); err == nil {
			return s, nil
		}
		if errors.Is(err, io.EOF) || strings.Contains(err.Error(), "closed") {
			// spojení spadlo (přijímač, síť) – znovu se připojit se stejnými údaji
			if k = obnov(k); k == nil {
				break
			}
			continue
		}
		time.Sleep(200 * time.Millisecond)
	}
	return nil, errors.New("spojení s přijímačem se přerušilo, připoj se znovu")
}

// obnov: nové hlavní spojení místo spadlého (jen jednou za pád – kdo přijde pozdě, dostane už nové)
func obnov(stare *ssh.Client) *ssh.Client {
	obnovMu.Lock()
	defer obnovMu.Unlock()
	mu.Lock()
	akt, a, h := sat, ip, heslo
	mu.Unlock()
	if akt != stare { // mezitím obnovil někdo jiný
		return akt
	}
	if akt == nil || a == "" {
		return nil
	}
	k, err := Vytoc(a, h)
	if err != nil {
		return nil
	}
	mu.Lock()
	if sat != stare { // mezitím nové připojení z okna
		mu.Unlock()
		k.Close()
		return klient()
	}
	stare.Close()
	sat = k
	mu.Unlock()
	return k
}

var obnovMu sync.Mutex

// PrikazVstup spustí příkaz se vstupem na stdin.
func PrikazVstup(c string, vstup io.Reader) (string, error) {
	soubeh <- struct{}{}
	defer func() { <-soubeh }()
	s, err := Relace()
	if err != nil {
		return "", err
	}
	defer s.Close()
	s.Stdin = vstup
	o, err := s.CombinedOutput(c)
	return string(o), err
}

// KROKY_PRIPOJENI_V1 (1. 12. 2026, uživatel: „proč to nezkusí ssh a nedá hlášku ssh ok“): průběh připojení
// po krocích, okno ho čte přes /pripojit-stav, dokud čeká na odpověď
var stavMu sync.Mutex
var stavPripojeni string

func Krok(s string)         { stavMu.Lock(); stavPripojeni = s; stavMu.Unlock() }
func KrokPripojeni() string { stavMu.Lock(); defer stavMu.Unlock(); return stavPripojeni }

var portyPripojeni string

// Porty: které služby přijímač nabízí (naráz, nejvýš 2 s) – „SSH ✓ · telnet ✓ · FTP ✗ · web ✓“
func Porty(adresa string) string {
	sl := []struct{ jm, port string }{{"SSH", "22"}, {"telnet", "23"}, {"FTP", "21"}, {"web", "80"}}
	v := make([]string, len(sl))
	var wg sync.WaitGroup
	for i, x := range sl {
		wg.Add(1)
		go func() {
			defer wg.Done()
			z := "✗"
			if c, err := net.DialTimeout("tcp", net.JoinHostPort(adresa, x.port), 2*time.Second); err == nil {
				c.Close()
				z = "✓"
			}
			v[i] = x.jm + " " + z
		}()
	}
	wg.Wait()
	r := strings.Join(v, " · ")
	stavMu.Lock()
	portyPripojeni = r
	stavMu.Unlock()
	return r
}

func PortyPripojeni() string { stavMu.Lock(); defer stavMu.Unlock(); return portyPripojeni }

// Pripoj otevře hlavní spojení (staré zavře).
func Pripoj(adresa, h string) error {
	Krok("Zkouším SSH (port 22)…")
	k, err := vytoc(adresa, h, false, true)
	if err != nil {
		return err
	}
	mu.Lock()
	if ftp != nil {
		ftp.Close()
		ftp = nil
	}
	if ftpKlient != nil {
		ftpKlient.Close()
		ftpKlient = nil
	}
	if sat != nil {
		sat.Close()
	}
	sat, ip, heslo = k, adresa, h
	mu.Unlock()
	webifMu.Lock()
	webifAdr = ""
	webifMu.Unlock()
	pomReset()
	return nil
}

// Odpoj zavře hlavní spojení i SFTP (ODPOJIT_V1, 30. 11. 2026, uživatel: „chybí mi tu tlačítko odpojit“).
func Odpoj() {
	mu.Lock()
	if ftp != nil {
		ftp.Close()
		ftp = nil
	}
	if ftpKlient != nil {
		ftpKlient.Close()
		ftpKlient = nil
	}
	if sat != nil {
		sat.Close()
		sat = nil
	}
	ip, heslo = "", ""
	mu.Unlock()
	webifMu.Lock()
	webifAdr = ""
	webifMu.Unlock()
	pomReset()
}

// Udaje pro samostatné spojení (terminál má vlastní – dropbear zavírá kanály při souběhu).
func Udaje() (string, string, bool) {
	mu.Lock()
	defer mu.Unlock()
	return ip, heslo, sat != nil
}

// algoritmy včetně starých image
var kexStare = []string{"curve25519-sha256", "curve25519-sha256@libssh.org", "ecdh-sha2-nistp256", "ecdh-sha2-nistp384", "ecdh-sha2-nistp521", "diffie-hellman-group14-sha256", "diffie-hellman-group14-sha1", "diffie-hellman-group1-sha1"}
var hostStare = []string{ssh.KeyAlgoED25519, ssh.KeyAlgoRSASHA512, ssh.KeyAlgoRSASHA256, ssh.KeyAlgoECDSA256, ssh.KeyAlgoECDSA384, ssh.KeyAlgoECDSA521, ssh.KeyAlgoRSA, ssh.KeyAlgoDSA}

// Vytoc: nové SSH spojení jako root (klíč programu KLIC_V1, heslo, klávesnice, SAT_KLIC jen pro zkoušky; i staré
// algoritmy starých image).
func Vytoc(adresa, h string) (*ssh.Client, error) { return vytoc(adresa, h, false, false) }

// vytoc: jenKlic = zkusit jen klíč programu (ověření po uložení klíče)
func vytoc(adresa, h string, jenKlic, kroky bool) (*ssh.Client, error) {
	var auth []ssh.AuthMethod
	var klice []ssh.Signer                    // v jedné metodě – knihovna každou metodu (publickey) zkusí jen jednou
	if sg, err := klicPC(false); err == nil { // klíč uložený do přijímače z tohoto počítače – heslo pak není potřeba
		klice = append(klice, sg)
	} else if jenKlic {
		return nil, ErrHeslo
	}
	if f := os.Getenv("SAT_KLIC"); f != "" && !jenKlic { // jen pro zkoušky
		b, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		sg, err := ssh.ParsePrivateKey(b)
		if err != nil {
			return nil, err
		}
		klice = append(klice, sg)
	}
	if len(klice) > 0 {
		auth = append(auth, ssh.PublicKeys(klice...))
	}
	if !jenKlic {
		auth = append(auth, ssh.Password(h), ssh.KeyboardInteractive(func(_, _ string, q []string, _ []bool) ([]string, error) {
			a := make([]string, len(q))
			for i := range a {
				a[i] = h
			}
			return a, nil
		}))
	}
	cfg := &ssh.ClientConfig{User: "root", Auth: auth, Timeout: 12 * time.Second, HostKeyCallback: ssh.InsecureIgnoreHostKey()} // přijímač v domácí síti, klíč se mění s každou instalací image
	cfg.KeyExchanges, cfg.HostKeyAlgorithms = kexStare, hostStare
	cil := net.JoinHostPort(adresa, "22")
	if v := os.Getenv("SAT_SSH_CIL"); v != "" { // jen pro zkoušky: přijímač za tunelem (např. 127.0.0.1:2241)
		cil = v
	}
	// PRIPOJ_LIMIT_V1 (1. 12. 2026, Zgemma H9 TWIN ATV 7.5.1 visela na „Připojuji…“): cfg.Timeout hlídá jen TCP,
	// přihlášení (handshake) mohlo čekat donekonečna → celé přihlášení nejvýš 25 s
	c, err := net.DialTimeout("tcp", cil, cfg.Timeout)
	if err != nil {
		Ladeni("ssh %s: %v", cil, err)
		return nil, ErrBezSSH
	}
	c.SetDeadline(time.Now().Add(25 * time.Second))
	if kroky {
		Krok("SSH port 22 odpovídá, přihlašuji se jako root…")
	}
	sc, kan, poz, err := ssh.NewClientConn(c, cil, cfg)
	if err != nil {
		c.Close()
		Ladeni("ssh %s: %v", cil, err)
		if strings.Contains(err.Error(), "unable to authenticate") {
			return nil, ErrHeslo
		}
		var ne net.Error
		if errors.As(err, &ne) && ne.Timeout() {
			return nil, ErrSSHVisi
		}
		return nil, ErrBezSSH
	}
	c.SetDeadline(time.Time{})
	if kroky {
		Krok("SSH OK – přihlášení se povedlo. Zjišťuji údaje o přijímači…")
	}
	return ssh.NewClient(sc, kan, poz), nil
}

// SFTP: vlastní SSH spojení jen pro soubory (jako terminál). Na hlavním spojení dropbear při otevření kanálu
// během jiného provozu shodí celé spojení (28. 11. 2026: „přijímač nemá SFTP“ hned po připojení).
func SFTP() (*sftp.Client, error) {
	ftpMu.Lock()
	defer ftpMu.Unlock()
	mu.Lock()
	c, a, h, pripojeno := ftp, ip, heslo, sat != nil
	mu.Unlock()
	if !pripojeno {
		return nil, ErrNepripojeno
	}
	if c != nil {
		if _, err := c.Getwd(); err == nil {
			return c, nil
		}
		c.Close() // spadlé – vytočit znovu
	}
	k, err := Vytoc(a, h)
	if err != nil {
		return nil, err
	}
	c, err = sftp.NewClient(k, sftp.UseConcurrentWrites(true))
	if err != nil {
		k.Close()
		return nil, errors.New("přijímač nemá SFTP (chybí sftp-server, např. balík openssh-sftp-server)")
	}
	mu.Lock()
	if ftp != nil && ftp != c {
		ftp.Close()
	}
	ftp, ftpKlient = c, k
	mu.Unlock()
	return c, nil
}

var (
	ftpMu     sync.Mutex
	ftpKlient *ssh.Client
)

// ZapisSoubor uloží spustitelný soubor (skript) – přes cat, funguje i bez SFTP.
func ZapisSoubor(cesta, obsah string) error {
	_, err := PrikazVstup("mkdir -p "+path.Dir(cesta)+" && cat > "+cesta+" && chmod 755 "+cesta, strings.NewReader(obsah))
	return err
}

// API: dotaz na OpenWebif přímo z přijímače (127.0.0.1, bez hesla webu).
// Zaheslovaný OpenWebif (Ověřování v nastavení webového rozhraní) vrací prázdnou odpověď – pak znovu s root a heslem
// přijímače (uživatel 28. 11.: „volby Fast Scanu se nepodařilo nastavit (přijímač nemá webové rozhraní OpenWebif)“).
//
// Port a HTTPS podle nastavení OpenWebif v přijímači (config.OpenWebif.port / https_*) – dřív jen :80, takže webif na
// jiném portu „nefungoval“ (uživatel 28. 11.: „přes web to nefunguje“).
func API(c string) string {
	z := webif()
	if z == "" {
		return ""
	}
	o, _ := Prikaz(`wget -q -T 15 --no-check-certificate -O - "` + z + c + `" 2>/dev/null || wget -q -T 15 -O - "` + z + c + `"`)
	if strings.TrimSpace(o) != "" {
		return o
	}
	mu.Lock()
	h := heslo
	mu.Unlock()
	u := strings.Replace(z, "://", "://$U@", 1)
	o, _ = PrikazVstup(`read -r U; wget -q -T 15 --no-check-certificate -O - "`+u+c+`" 2>/dev/null || wget -q -T 15 -O - "`+u+c+`"`, strings.NewReader("root:"+url.QueryEscape(h)+"\n"))
	return o
}

var (
	webifMu  sync.Mutex
	webifAdr string // "" = ještě nezjištěno, "-" = vypnutý
)

// webif: adresa OpenWebif v přijímači podle jeho nastavení (zjistí se jednou za připojení)
func webif() string {
	webifMu.Lock()
	defer webifMu.Unlock()
	if webifAdr != "" {
		if webifAdr == "-" {
			return ""
		}
		return webifAdr
	}
	o, _ := Prikaz(`S=/etc/enigma2/settings; g() { grep "^config.OpenWebif.$1=" $S 2>/dev/null | head -n 1 | cut -d= -f2; }
echo "en=$(g enabled)"; echo "p=$(g port)"; echo "he=$(g https_enabled)"; echo "hp=$(g https_port)"`)
	v := map[string]string{}
	for _, r := range strings.Split(o, "\n") {
		if k, x, ok := strings.Cut(strings.TrimSpace(r), "="); ok {
			v[k] = x
		}
	}
	if v["en"] == "False" {
		webifAdr = "-"
		return ""
	}
	port := v["p"]
	if port == "" {
		port = "80"
	}
	webifAdr = "http://127.0.0.1:" + port
	if v["he"] == "True" { // HTTPS zapnuté: HTTP zůstává, jen když odpovídá; jinak HTTPS
		if t, _ := Prikaz(`wget -q -T 5 -O /dev/null "` + webifAdr + `/web/about" 2>&1 && echo ANO`); !strings.Contains(t, "ANO") {
			hp := v["hp"]
			if hp == "" {
				hp = "443"
			}
			webifAdr = "https://127.0.0.1:" + hp
		}
	}
	return webifAdr
}

// WebifVypnuty: OpenWebif je v nastavení přijímače vypnutý
func WebifVypnuty() bool { webif(); webifMu.Lock(); defer webifMu.Unlock(); return webifAdr == "-" }

// ZastavGUI: část skriptu – zastaví Enigmu a POČKÁ, až skončí. Enigma při vypnutí ukládá settings; úprava souboru
// dřív (dřív „init 4; sleep 3“) se přepsala nebo naopak přepsala čerstvé nastavení – na čistém image pak naběhl úvodní
// průvodce (uživatel 28. 11.: „na TV se objevují hlášky z nastavení jako nastavit vertikální menu“). Když Enigma do
// minuty neskončí, skript GUI zase spustí, vypíše E2S_GUI_BEZI a skončí bez úprav.
const ZastavGUI = `init 4; i=0; while pidof enigma2 >/dev/null 2>&1 && [ $i -lt 60 ]; do sleep 1; i=$((i+1)); done
if pidof enigma2 >/dev/null 2>&1; then echo E2S_GUI_BEZI; init 3; exit 1; fi; sync; sleep 1`

// APIPost: POST na OpenWebif s přihlášením root (zaheslované webové rozhraní)
func APIPost(c, data string) string {
	mu.Lock()
	h := heslo
	mu.Unlock()
	z := webif()
	if z == "" {
		return ""
	}
	u := strings.Replace(z, "://", "://$U@", 1)
	o, _ := PrikazVstup(`read -r U; read -r D; wget -q -T 10 --no-check-certificate -O - --post-data="$D" "`+u+c+`" 2>/dev/null || wget -q -T 10 -O - --post-data="$D" "`+u+c+`"`, strings.NewReader("root:"+url.QueryEscape(h)+"\n"+data+"\n"))
	return o
}

// MaWebif: odpovídá OpenWebif (i se zaheslováním)? false = nenainstalovaný nebo vypnutý
func MaWebif() bool { return strings.Contains(API("/web/about"), "e2about") }

var reDir = regexp.MustCompile(`^/[A-Za-z0-9_./-]+$`)

// PlatnaSlozka: absolutní cesta bez mezer, uvozovek a „..“ (vkládá se do příkazů shellu).
func PlatnaSlozka(d string) bool { return reDir.MatchString(d) && !strings.Contains(d, "..") }

// Zkrat: konec dlouhého výstupu do chybové hlášky.
func Zkrat(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 300 {
		s = s[len(s)-300:]
	}
	return s
}

// ── hledání přijímače v síti ─────────────────────────────────────────────
func mojeIP() string {
	c, err := net.Dial("udp", "8.8.8.8:53") // nic neposílá, jen zjistí místní adresu
	if err != nil {
		return ""
	}
	defer c.Close()
	return c.LocalAddr().(*net.UDPAddr).IP.String()
}

// Najdi: přijímače v místní síti /24 (otevřený port 22 a webové rozhraní OpenWebif/Enigma).
// Nalez: přijímač nalezený v síti; Nazev = model z titulku OpenWebif („AMIKO VIPER4K51“), jinak jméno v síti z mDNS
// („viper4k51“) – NAJDI_NAZEV_V1 (30. 11. 2026, uživatel: „přijímač před načtením neposílá typ, že by se zobrazil vedle IP?“)
type Nalez struct {
	IP    string `json:"ip"`
	Nazev string `json:"nazev,omitempty"`
}

var reTitulek = regexp.MustCompile(`(?is)<title>\s*([^<]*?)\s*(?:-\s*OpenWebif)?\s*</title>`)

// NAJDI_SITE_V1 (1. 12. 2026, uživatel: „přes putty box najde i přes webinterface ale e2studio ne“):
// dřív jen /24 podle cesty k internetu (VPN, virtuální adaptér nebo PC bez internetu = špatná nebo žádná síť),
// jen s otevřeným portem 22 a odpovědí webu do 1,5 s. Teď všechny místní sítě, stačí port 22 nebo 80,
// web 4 s, zkusí i /web/about (API OpenWebif) a přesměrování na https.
func mojeSite() [][]byte {
	site := [][]byte{}
	pridej := func(ip net.IP) {
		v := ip.To4()
		if v == nil || v.IsLoopback() || v.IsLinkLocalUnicast() || !v.IsPrivate() {
			return
		}
		for _, x := range site {
			if x[0] == v[0] && x[1] == v[1] && x[2] == v[2] {
				return
			}
		}
		site = append(site, []byte{v[0], v[1], v[2], v[3]})
	}
	pridej(net.ParseIP(mojeIP()))
	if rozhr, err := net.Interfaces(); err == nil {
		for _, ri := range rozhr {
			if ri.Flags&net.FlagUp == 0 || ri.Flags&net.FlagLoopback != 0 || ri.Flags&net.FlagPointToPoint != 0 { // VPN tunely ne
				continue
			}
			adr, _ := ri.Addrs()
			for _, a := range adr {
				if n, ok := a.(*net.IPNet); ok {
					if j, _ := n.Mask.Size(); j < 16 || j > 30 { // /32 tunel, obří sítě
						continue
					}
					pridej(n.IP)
				}
			}
		}
	}
	if len(site) > 6 {
		site = site[:6]
	}
	return site
}

var znackyWebu = [][]byte{[]byte("OpenWebif"), []byte("Enigma"), []byte("enigma2"), []byte("e2about"), []byte("Dreambox"), []byte("dreambox")}

// jeWeb: odpovídá na adrese webové rozhraní přijímače? Vrátí i titulek stránky (model), je-li.
func jeWeb(h *http.Client, a string) (bool, string) {
	for _, u := range []string{"http://" + a + "/", "http://" + a + "/web/about"} {
		r, err := h.Get(u)
		if err != nil {
			continue
		}
		b, _ := io.ReadAll(io.LimitReader(r.Body, 30000))
		r.Body.Close()
		if l := r.Header.Get("Location"); r.StatusCode/100 == 3 && strings.HasPrefix(l, "https://") { // web jen přes https
			if r2, err := h.Get(l); err == nil {
				b, _ = io.ReadAll(io.LimitReader(r2.Body, 30000))
				r2.Body.Close()
				r = r2
			}
		}
		ok := strings.Contains(r.Header.Get("WWW-Authenticate"), "OpenWebif") || strings.Contains(r.Header.Get("WWW-Authenticate"), "Enigma")
		for _, z := range znackyWebu {
			ok = ok || bytes.Contains(b, z)
		}
		if !ok {
			continue
		}
		if m := reTitulek.FindSubmatch(b); m != nil && r.StatusCode == 200 && !bytes.EqualFold(bytes.TrimSpace(m[1]), []byte("OpenWebif")) {
			return true, string(m[1])
		}
		return true, ""
	}
	return false, ""
}

func otevreny(a, port string) bool {
	c, err := net.DialTimeout("tcp", a+":"+port, 800*time.Millisecond)
	if err != nil {
		return false
	}
	c.Close()
	return true
}

func Najdi() []Nalez {
	var mu sync.Mutex
	var wg sync.WaitGroup
	nalez := []Nalez{}
	lim := make(chan struct{}, 200)
	h := &http.Client{Timeout: 4 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, DisableKeepAlives: true}}
	for _, ip := range mojeSite() {
		for i := 1; i < 255; i++ {
			a := fmt.Sprintf("%d.%d.%d.%d", ip[0], ip[1], ip[2], i)
			if i == int(ip[3]) {
				continue
			}
			wg.Add(1)
			lim <- struct{}{}
			go func() {
				defer wg.Done()
				defer func() { <-lim }()
				p := make(chan bool, 2) // 22 a 80 naráz
				go func() { p <- otevreny(a, "22") }()
				go func() { p <- otevreny(a, "80") }()
				if !<-p && !<-p {
					return
				}
				ok, titul := jeWeb(h, a)
				if !ok {
					return
				}
				n := Nalez{IP: a, Nazev: titul}
				if n.Nazev == "" {
					sit := mdnsJmeno(a)
					if n.Nazev = znamyNazev(a, sit); n.Nazev == "" {
						n.Nazev = sit
					}
				}
				mu.Lock()
				nalez = append(nalez, n)
				mu.Unlock()
			}()
		}
	}
	wg.Wait()
	sort.Slice(nalez, func(i, j int) bool {
		x, y := net.ParseIP(nalez[i].IP).To4(), net.ParseIP(nalez[j].IP).To4()
		for k := 0; k < 4; k++ {
			if x[k] != y[k] {
				return x[k] < y[k]
			}
		}
		return false
	})
	return nalez
}

// mdnsJmeno: jméno přijímače v síti přes avahi (dotaz PTR na <ip>:5353 – „legacy unicast“, avahi odpoví jen v místní síti)
func mdnsJmeno(a string) string {
	p := strings.Split(a, ".")
	if len(p) != 4 {
		return ""
	}
	q := []byte{0x45, 0x32, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0}
	for _, l := range []string{p[3], p[2], p[1], p[0], "in-addr", "arpa"} {
		q = append(append(q, byte(len(l))), l...)
	}
	q = append(q, 0, 0, 12, 0, 1)
	c, err := net.Dial("udp", a+":5353")
	if err != nil {
		return ""
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(800 * time.Millisecond))
	if _, err := c.Write(q); err != nil {
		return ""
	}
	b := make([]byte, 1500)
	n, err := c.Read(b)
	if err != nil || n < 12 || b[0] != 0x45 || b[1] != 0x32 {
		return ""
	}
	b = b[:n]
	if int(b[6])<<8|int(b[7]) == 0 { // žádná odpověď
		return ""
	}
	// přeskočit otázky
	o := 12
	for qd := int(b[4])<<8 | int(b[5]); qd > 0; qd-- {
		_, o = dnsJmeno(b, o)
		o += 4
	}
	// první odpověď: jméno, typ, třída, TTL, délka, data (PTR = jméno)
	_, o = dnsJmeno(b, o)
	if o+10 > len(b) || b[o] != 0 || b[o+1] != 12 {
		return ""
	}
	jm, _ := dnsJmeno(b, o+10)
	return strings.TrimSuffix(strings.TrimSuffix(jm, "."), ".local")
}

// dnsJmeno přečte jméno z DNS zprávy (i se zkratkami 0xC0) a vrátí pozici za ním
func dnsJmeno(b []byte, o int) (string, int) {
	var c []string
	konec, skoku := -1, 0
	for o < len(b) && skoku < 20 {
		l := int(b[o])
		if l == 0 {
			o++
			break
		}
		if l&0xC0 == 0xC0 {
			if o+1 >= len(b) {
				break
			}
			if konec < 0 {
				konec = o + 2
			}
			o, skoku = (l&0x3F)<<8|int(b[o+1]), skoku+1
			continue
		}
		if o+1+l > len(b) {
			break
		}
		c = append(c, string(b[o+1:o+1+l]))
		o += 1 + l
	}
	if konec < 0 {
		konec = o
	}
	return strings.Join(c, "."), konec
}

// Ladeni: ladicí výpis do konzole programu (jen když je nastavené SAT_LADENI)
func Ladeni(f string, a ...any) {
	if os.Getenv("SAT_LADENI") != "" {
		fmt.Fprintf(os.Stderr, f+"\n", a...)
	}
}
