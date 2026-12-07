// Terminál přijímače v okně programu (17. 11. 2026): SSH relace s PTY (xterm-256color), výstup se čte dlouhým dotazem
// (/term/cti?od=N), vstup a změna velikosti obyčejným POST. Bez WebSocketu – stačí knihovna Go a xterm.js v programu.
package terminal

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"satelit-nastroj/box"
	"satelit-nastroj/web"
	"strconv"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
)

type Terminal struct {
	mu       sync.Mutex
	zmena    *sync.Cond
	klient   *ssh.Client
	sezeni   *ssh.Session
	vstup    io.WriteCloser
	buf      []byte // výstup od začátku relace (oříznutý na posledních 2 MB)
	posun    int    // kolik bajtů bylo z buf oříznuto zepředu
	konec    bool
	generace int
}

var term = func() *Terminal { t := &Terminal{}; t.zmena = sync.NewCond(&t.mu); return t }()

const termMax = 2 << 20

func (t *Terminal) start(sloupce, radky int) (int, error) {
	ip, heslo, pripojeno := box.Udaje()
	if !pripojeno {
		return 0, errors.New("přijímač není připojený")
	}
	t.mu.Lock()
	if t.sezeni != nil && !t.konec {
		g := t.generace
		t.mu.Unlock()
		return g, nil // běží – prohlížeč se jen znovu připojí
	}
	t.mu.Unlock()
	// vlastní SSH spojení: dropbear zavírá nové kanály, když jich na jednom spojení běží víc najednou (načítání editoru)
	k, err := box.Vytoc(ip, heslo)
	if err != nil {
		return 0, err
	}
	s, err := k.NewSession()
	if err != nil {
		k.Close()
		return 0, errors.New("spojení s přijímačem se přerušilo, připoj se znovu")
	}
	if sloupce < 20 || sloupce > 500 {
		sloupce = 100
	}
	if radky < 5 || radky > 300 {
		radky = 30
	}
	if err := s.RequestPty("xterm-256color", radky, sloupce, ssh.TerminalModes{ssh.ECHO: 1, ssh.TTY_OP_ISPEED: 115200, ssh.TTY_OP_OSPEED: 115200}); err != nil {
		s.Close()
		k.Close()
		return 0, errors.New("přijímač nepovolil terminál: " + err.Error())
	}
	in, _ := s.StdinPipe()
	out, _ := s.StdoutPipe()
	s.Stderr = nil
	if err := s.Shell(); err != nil {
		s.Close()
		k.Close()
		return 0, errors.New("shell na přijímači se nespustil")
	}
	t.mu.Lock()
	t.klient, t.sezeni, t.vstup, t.buf, t.posun, t.konec = k, s, in, nil, 0, false
	t.generace++
	g := t.generace
	t.mu.Unlock()
	go func() {
		b := make([]byte, 32<<10)
		for {
			n, err := out.Read(b)
			t.mu.Lock()
			if t.generace != g {
				t.mu.Unlock()
				return
			}
			if n > 0 {
				t.buf = append(t.buf, b[:n]...)
				if len(t.buf) > termMax {
					o := len(t.buf) - termMax
					t.buf, t.posun = append([]byte(nil), t.buf[o:]...), t.posun+o
				}
			}
			if err != nil {
				t.konec = true
			}
			t.zmena.Broadcast()
			t.mu.Unlock()
			if err != nil {
				s.Close()
				k.Close()
				return
			}
		}
	}()
	return g, nil
}

// cti: výstup od pozice od (absolutní); čeká až 25 s na nová data
func (t *Terminal) cti(g, od int) ([]byte, int, bool) {
	konecCekani := time.Now().Add(25 * time.Second)
	casovac := time.AfterFunc(25*time.Second, func() { t.mu.Lock(); t.zmena.Broadcast(); t.mu.Unlock() })
	defer casovac.Stop()
	t.mu.Lock()
	defer t.mu.Unlock()
	for t.generace == g && !t.konec && t.posun+len(t.buf) <= od && time.Now().Before(konecCekani) {
		t.zmena.Wait()
	}
	if t.generace != g {
		return nil, od, true
	}
	if od < t.posun {
		od = t.posun
	}
	data := append([]byte(nil), t.buf[od-t.posun:]...)
	return data, od + len(data), t.konec && od+len(data) >= t.posun+len(t.buf)
}

func (t *Terminal) pis(g int, data string) error {
	t.mu.Lock()
	in, ok := t.vstup, t.generace == g && !t.konec
	t.mu.Unlock()
	if !ok || in == nil {
		return errors.New("terminál neběží")
	}
	_, err := in.Write([]byte(data))
	return err
}

func (t *Terminal) rozmer(g, sloupce, radky int) {
	t.mu.Lock()
	s, ok := t.sezeni, t.generace == g && !t.konec
	t.mu.Unlock()
	if ok && sloupce >= 20 && sloupce <= 500 && radky >= 5 && radky <= 300 {
		s.WindowChange(radky, sloupce)
	}
}

func (t *Terminal) zavri() {
	t.mu.Lock()
	if t.sezeni != nil {
		t.sezeni.Close()
	}
	if t.klient != nil {
		t.klient.Close()
	}
	t.konec = true
	t.generace++
	t.zmena.Broadcast()
	t.mu.Unlock()
}

// Pridej zaregistruje obsluhu modulu v okně programu.
func Pridej(m *http.ServeMux, h web.H) {
	smi, jsn, cti := h.Smi, h.JSN, h.Cti
	m.HandleFunc("/term/start", func(w http.ResponseWriter, r *http.Request) {
		if !smi(w, r) || r.Method != "POST" {
			return
		}
		var q struct{ Sloupce, Radky int }
		cti(r, &q)
		g, err := term.start(q.Sloupce, q.Radky)
		if err != nil {
			jsn(w, map[string]any{"chyba": err.Error()})
			return
		}
		jsn(w, map[string]any{"g": g})
	})
	m.HandleFunc("/term/cti", func(w http.ResponseWriter, r *http.Request) {
		if !smi(w, r) {
			return
		}
		g, _ := strconv.Atoi(r.URL.Query().Get("g"))
		od, _ := strconv.Atoi(r.URL.Query().Get("od"))
		data, dal, konec := term.cti(g, od)
		jsn(w, map[string]any{"data": base64.StdEncoding.EncodeToString(data), "od": dal, "konec": konec})
	})
	m.HandleFunc("/term/pis", func(w http.ResponseWriter, r *http.Request) {
		if !smi(w, r) || r.Method != "POST" {
			return
		}
		var q struct {
			G    int
			Data string
		}
		if json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&q) != nil {
			w.WriteHeader(400)
			return
		}
		if err := term.pis(q.G, q.Data); err != nil {
			jsn(w, map[string]any{"chyba": err.Error()})
			return
		}
		jsn(w, map[string]any{})
	})
	m.HandleFunc("/term/rozmer", func(w http.ResponseWriter, r *http.Request) {
		if !smi(w, r) || r.Method != "POST" {
			return
		}
		var q struct{ G, Sloupce, Radky int }
		cti(r, &q)
		term.rozmer(q.G, q.Sloupce, q.Radky)
		jsn(w, map[string]any{})
	})
	m.HandleFunc("/term/zavrit", func(w http.ResponseWriter, r *http.Request) {
		if smi(w, r) && r.Method == "POST" {
			term.zavri()
			jsn(w, map[string]any{})
		}
	})
}

// Zavri ukončí terminál (nové připojení k jinému přijímači).
func Zavri() { term.zavri() }
