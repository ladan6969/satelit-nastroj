package editor

// SLEDOVAT_V1 (4. 12. 2026, uživatel: „editor kanálů – možnost kliknout na kanál a zobrazit obrazovku se streamem“):
// náhled kanálu v okně programu. Přijímač kanál vysílá na portu 8001 (MPEG-TS) – ten prohlížeč přímo neumí a satelitní
// zvuk (AC3/MP2) taky ne. Má-li přijímač ffmpeg (openATV ano), převede zvuk na AAC, video jen zkopíruje a zabalí
// do fragmentovaného MP4 – to přehraje obyčejný <video> v Chrome/Edge/Firefoxu (GigaBlue UE 4K: ~12 % CPU, reálný čas;
// ověřeno Firefoxem naživo, Nova HD 1080i). Bez ffmpeg jde TS beze změny přes mpegts.js (web/mpegts.js) – jen
// H.264/H.265 obraz, zvuk podle formátu. Stream teče přes vlastní SSH spojení: dropbear shodí hlavní spojení,
// když na něm teče velký výstup a otevře se další kanál (viz box.soubeh).

import (
	"bytes"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"satelit-nastroj/box"
	"strings"
	"sync"

	"golang.org/x/crypto/ssh"
)

// povolené znaky výsledného odkazu (DVB 1:0:19:… i IPTV 4097:…:http%3a//…) – jde do příkazu shellu v apostrofech,
// proto žádné mezery, apostrofy, $ ani závorky
var reSlDVB = regexp.MustCompile(`^([0-9A-Fa-f]+:){10}$`)
var reSlURL = regexp.MustCompile(`^[A-Za-z0-9%:/._\-~?=&+,@#]+$`)

type nahled struct {
	k   *ssh.Client
	s   *ssh.Session
	chy *bytes.Buffer
}

var slMu sync.Mutex
var slAkt *nahled
var slChyba string // stderr ffmpegu z posledního náhledu (okno ho ukáže, když obraz nenaběhne)

func (n *nahled) zavri() {
	n.s.Signal(ssh.SIGTERM)
	n.s.Close()
	n.k.Close()
}

// slOdkaz: odkaz služby pro port 8001 – u DVB stačí prvních 10 polí, IPTV potřebuje i adresu (11. pole)
func slOdkaz(ref string) (string, error) {
	p := strings.Split(strings.TrimSpace(ref), ":")
	if len(p) < 10 {
		return "", errors.New("Tenhle kanál neumím přehrát (neúplný odkaz služby).")
	}
	dvb := strings.Join(p[:10], ":") + ":"
	if !reSlDVB.MatchString(dvb) {
		return "", errors.New("Tenhle kanál neumím přehrát (neobvyklý odkaz služby).")
	}
	if len(p) > 10 && strings.Contains(p[10], "//") { // IPTV: adresa streamu, bez názvu za ní
		if !reSlURL.MatchString(p[10]) {
			return "", errors.New("Tenhle kanál neumím přehrát (neobvyklá adresa streamu).")
		}
		return dvb + p[10], nil
	}
	return dvb, nil
}

// slMaFfmpeg: má přijímač ffmpeg (podle toho okno vybere přehrávač)
func slMaFfmpeg() bool {
	o, _ := box.Prikaz("command -v ffmpeg >/dev/null 2>&1 && echo ano")
	return strings.TrimSpace(o) == "ano"
}

// slPrikaz: příkaz na přijímači, který pošle stream na stdout (s ffmpeg fragmentované MP4, jinak surový TS).
// IPTV (4097:…:http%3a//…) port 8001 nepřeposílá (200 OK bez dat, GigaBlue 4. 12.) → ffmpeg/wget čte adresu přímo,
// User-Agent z odkazu (#User-Agent=…) se předá dál.
func slPrikaz(ref, heslo string, ffmpeg bool) (string, error) {
	u, ua := "http://127.0.0.1:8001/"+ref, ""
	if pole := strings.SplitN(ref, ":", 11); len(pole) == 11 && strings.Contains(pole[10], "//") {
		dek, err := url.PathUnescape(pole[10])
		if err != nil {
			return "", errors.New("Adresa IPTV kanálu je poškozená.")
		}
		u = dek
		if j := strings.Index(dek, "#"); j >= 0 {
			u = dek[:j]
			for _, v := range strings.Split(dek[j+1:], "&") {
				if strings.HasPrefix(v, "User-Agent=") {
					ua = strings.TrimPrefix(v, "User-Agent=")
				}
			}
		}
		if !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") || strings.ContainsAny(u+ua, "'\n\r") {
			return "", errors.New("Tenhle IPTV kanál neumím přehrát (adresa není http).")
		}
	} else if heslo != "" && !strings.ContainsAny(heslo, "'") { // OpenWebif může chtít přihlášení i pro stream
		u = "http://root:" + url.PathEscape(heslo) + "@127.0.0.1:8001/" + ref
	}
	if !ffmpeg {
		if ua != "" {
			return "exec wget -qO- -U '" + ua + "' '" + u + "'", nil
		}
		return "exec wget -qO- '" + u + "'", nil
	}
	uaPar := ""
	if ua != "" {
		uaPar = "-user_agent '" + ua + "' "
	}
	return "exec ffmpeg -hide_banner -nostdin -loglevel error -probesize 2000000 -analyzeduration 2000000 " + uaPar + "-i '" + u +
		"' -map 0:v:0? -map 0:a:0? -c:v copy -c:a aac -ac 2 -b:a 128k -f mp4 -movflags frag_keyframe+empty_moov+default_base_moof -frag_duration 500000 -", nil
}

func slStream(w http.ResponseWriter, r *http.Request) {
	ref, err := slOdkaz(r.URL.Query().Get("ref"))
	if err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	ip, heslo, pripojeno := box.Udaje()
	if !pripojeno {
		http.Error(w, "Program není připojený k přijímači.", 409)
		return
	}
	ff := slMaFfmpeg()

	slMu.Lock() // najednou jen jeden náhled (každý zabírá tuner)
	if slAkt != nil {
		slAkt.zavri()
		slAkt = nil
	}
	slChyba = ""
	slMu.Unlock()

	k, err := box.Vytoc(ip, heslo)
	if err != nil {
		http.Error(w, "Druhé spojení s přijímačem se nepovedlo: "+err.Error(), 502)
		return
	}
	s, err := k.NewSession()
	if err != nil {
		k.Close()
		http.Error(w, "Druhé spojení s přijímačem se nepovedlo: "+err.Error(), 502)
		return
	}
	n := &nahled{k: k, s: s, chy: &bytes.Buffer{}}
	s.Stderr = &omezeny{b: n.chy, max: 4000}
	out, err := s.StdoutPipe()
	var prikaz string
	if err == nil {
		prikaz, err = slPrikaz(ref, heslo, ff)
	}
	if err == nil {
		err = s.Start(prikaz)
	}
	if err != nil {
		n.zavri()
		http.Error(w, "Stream se nespustil: "+err.Error(), 502)
		return
	}
	slMu.Lock()
	slAkt = n
	slMu.Unlock()
	defer func() {
		n.zavri()
		slMu.Lock()
		if slAkt == n {
			slAkt = nil
		}
		slChyba = strings.TrimSpace(n.chy.String())
		slMu.Unlock()
	}()
	go func() { <-r.Context().Done(); n.zavri() }() // okno zavřeno → ffmpeg v přijímači skončí

	if ff {
		w.Header().Set("Content-Type", "video/mp4")
	} else {
		w.Header().Set("Content-Type", "video/mp2t")
	}
	w.Header().Set("Cache-Control", "no-store")
	fl, _ := w.(http.Flusher)
	buf := make([]byte, 64<<10)
	for {
		m, e := out.Read(buf)
		if m > 0 {
			if _, we := w.Write(buf[:m]); we != nil {
				return
			}
			if fl != nil {
				fl.Flush()
			}
		}
		if e != nil { // konec streamu (io.EOF) i chyba spojení
			return
		}
	}
}

// omezeny: zapisovač, který si nechá jen začátek (stderr ffmpegu může při chybách růst donekonečna)
type omezeny struct {
	mu  sync.Mutex
	b   *bytes.Buffer
	max int
}

func (o *omezeny) Write(p []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if z := o.max - o.b.Len(); z > 0 {
		if len(p) > z {
			o.b.Write(p[:z])
		} else {
			o.b.Write(p)
		}
	}
	return len(p), nil
}

// slZastav: okno náhledu zavřené – uvolnit tuner hned, ne až po vypršení spojení
func slZastav() {
	slMu.Lock()
	defer slMu.Unlock()
	if slAkt != nil {
		slAkt.zavri()
		slAkt = nil
	}
}

func slStav() string {
	slMu.Lock()
	t := slChyba
	if slAkt != nil {
		t = slAkt.chy.String()
	}
	slMu.Unlock()
	return slBezSumu(t)
}

// slBezSumu: bez běžných varování dekodéru na začátku streamu (obraz začne až od klíčového snímku – nejsou to chyby)
var reSum = regexp.MustCompile(`^\[(h264|hevc|mpeg2video|aac|ac3|mp2) @ |Last message repeated`)

func slBezSumu(t string) string {
	var o []string
	for _, r := range strings.Split(t, "\n") {
		if r = strings.TrimSpace(r); r != "" && !reSum.MatchString(r) {
			o = append(o, r)
		}
	}
	return strings.Join(o, "\n")
}

// slPrepni přepne přijímač (televizi) na kanál přes OpenWebif
func slPrepni(ref string) (string, error) {
	r, err := slOdkaz(ref)
	if err != nil {
		return "", err
	}
	if !box.MaWebif() {
		return "", errors.New("Přijímač nemá spuštěné webové rozhraní OpenWebif – přepnout kanál odsud nejde.")
	}
	o := box.API("/api/zap?sRef=" + url.QueryEscape(r))
	if !strings.Contains(o, `"result": true`) && !strings.Contains(o, `"result":true`) {
		return "", errors.New("Přijímač kanál nepřepnul.")
	}
	return "Přijímač je přepnutý na kanál.", nil
}
