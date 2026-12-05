package main

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"satelit-nastroj/aktualizace"
	"satelit-nastroj/balicky"
	"satelit-nastroj/box"
	"satelit-nastroj/disky"
	"satelit-nastroj/editor"
	"satelit-nastroj/fastscan"
	"satelit-nastroj/image"
	"satelit-nastroj/picony"
	"satelit-nastroj/presun"
	"satelit-nastroj/prubeh"
	"satelit-nastroj/softcam"
	"satelit-nastroj/soubory"
	"satelit-nastroj/terminal"
	"satelit-nastroj/tunery"
	"satelit-nastroj/web"
	"strings"
	"time"
)

const pevnyPort = "47613"

func otevriProhlizec(u string) {
	var c *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		c = exec.Command("rundll32", "url.dll,FileProtocolHandler", u)
	case "darwin":
		c = exec.Command("open", u)
	default:
		c = exec.Command("xdg-open", u)
	}
	_ = c.Start()
}

// pripojeno: po připojení načte informace o přijímači a pošle je oknu
func pripojeno(w http.ResponseWriter, h web.H) {
	editor.Reset()
	balicky.Reset()
	// PRIPOJ_LIMIT_V1: zjištění údajů nejvýš 60 s (visící disk / síťová složka by jinak nechala okno na „Připojuji…“)
	type vysl struct {
		i   map[string]any
		err error
	}
	ch := make(chan vysl, 1)
	go func() {
		i, err := info()
		if err == nil {
			i["obraz"] = box.ZjistiObraz()   // OBRAZ_V1: profil image hned při připojení
			i["klic"] = box.KlicVPrijimaci() // KLIC_V1: false → okno nabídne uložení klíče
		}
		ch <- vysl{i, err}
	}()
	select {
	case v := <-ch:
		if v.err != nil {
			h.Chyba(w, v.err)
			return
		}
		h.JSN(w, v.i)
	case <-time.After(60 * time.Second):
		box.Odpoj()
		h.Chyba(w, errors.New("Přihlášení se povedlo, ale přijímač neodpověděl na zjištění údajů ani za minutu (často visí disk nebo připojená síťová složka). Restartuj přijímač a zkus to znovu."))
	}
}

func main() {
	box.UA = "e2studio/" + verze
	nastavAndroid() // ANDROID_V1
	if u := os.Getenv("SAT_PICONY"); u != "" { // jen pro zkoušky
		picony.NastavZdroj(u)
	}
	if u, ok := os.LookupEnv("SAT_AKTUALIZACE"); ok { // jen pro zkoušky; prázdná = vypnuto
		aktualizace.URL, aktualizace.Zaloha = u, ""
	}
	aktualizace.Uklid()
	image.UklidStare()
	go aktualizace.Zjisti(verze, box.UA)
	// DVE_OKNA_V1 (3. 12. 2026): pevný port – prohlížeč ukládá nastavení okna (jazyk, řazení, „Teď ne“) zvlášť pro každý
	// port, s náhodným se po každém spuštění ztratilo. Druhé současně spuštěné okno dostane náhradní port.
	var l net.Listener
	var err error
	if vPrijimaci { // PRIJIMAC_V1: v přijímači pro celou domácí síť, pevný port (adresa v doplňku na televizi)
		relace.nacti()
		if e := pripravMistniKlic(); e != nil {
			fmt.Println("klic pro 127.0.0.1:", e)
		}
		l, err = net.Listen("tcp", ":"+portPrijimace())
	} else {
		l, err = net.Listen("tcp", "127.0.0.1:"+pevnyPort)
		if err != nil {
			l, err = net.Listen("tcp", "127.0.0.1:0")
		}
	}
	if err != nil {
		fmt.Println("Program nejde spustit:", err)
		return
	}
	b := make([]byte, 16)
	rand.Read(b)
	token := hex.EncodeToString(b)
	adresa := "http://" + l.Addr().String()
	p := &prubeh.Prubeh{}
	stran, _ := web.Soubory.ReadFile("index.html")
	smi := func(w http.ResponseWriter, r *http.Request) bool { // jiné weby v prohlížeči nesmí program ovládat
		if (vPrijimaci && (!hostPovolen(r.Host) || !relace.platna(r))) || (!vPrijimaci && r.Host != l.Addr().String()) || r.URL.Query().Get("t") != token {
			w.WriteHeader(403)
			return false
		}
		return true
	}
	h := web.NoveH(smi)
	jsn, cti := h.JSN, h.Cti
	m := http.NewServeMux()
	m.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" || (!vPrijimaci && r.Host != l.Addr().String()) || (vPrijimaci && !hostPovolen(r.Host)) {
			w.WriteHeader(404)
			return
		}
		if vPrijimaci && !relace.platna(r) {
			http.Redirect(w, r, "/prihlaseni", http.StatusSeeOther)
			return
		}
		rezim := ""
		if vPrijimaci {
			rezim = "prijimac"
			w.Header().Set("Cache-Control", "no-store")
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write([]byte(strings.NewReplacer("@TOKEN@", token, "@VERZE@", verze, "@NAZEV@", nazev, "@REZIM@", rezim).Replace(string(stran))))
	})
	if vPrijimaci {
		obsluhaPrihlaseni(m)
	}
	m.HandleFunc("/hledat", func(w http.ResponseWriter, r *http.Request) {
		if smi(w, r) {
			jsn(w, box.Najdi())
		}
	})
	m.HandleFunc("/odpojit", func(w http.ResponseWriter, r *http.Request) { // ODPOJIT_V1
		if !smi(w, r) || r.Method != "POST" {
			return
		}
		ulohy := map[string]*prubeh.Prubeh{"úpravy (Fast Scan, picony, jména kanálů)": p, "nahrávání image": image.Uloha, "akce s pluginy": balicky.Uloha, "akce s disky": disky.Uloha, "přesun do vnitřní paměti": presun.Uloha}
		for co, u := range ulohy {
			if b, _ := u.Stav()["bezi"].(bool); b {
				jsn(w, map[string]any{"chyba": "Právě běží " + co + " – odpoj se, až doběhne."})
				return
			}
		}
		if soubory.Bezi() {
			jsn(w, map[string]any{"chyba": "Právě se kopírují soubory – odpoj se, až kopírování doběhne, nebo ho zruš."})
			return
		}
		terminal.Zavri()
		box.Odpoj()
		jsn(w, map[string]any{"ok": true})
	})
	m.HandleFunc("/pripojit", func(w http.ResponseWriter, r *http.Request) {
		if !smi(w, r) || r.Method != "POST" {
			return
		}
		var q struct{ IP, Heslo string }
		if cti(r, &q) != nil {
			w.WriteHeader(400)
			return
		}
		ip := net.ParseIP(strings.TrimSpace(q.IP))
		if vPrijimaci { // PRIJIMAC_V1: vždy tento přijímač, klíčem programu
			ip, q.Heslo = net.ParseIP("127.0.0.1"), ""
		} else if ip == nil || ip.To4() == nil || !ip.IsPrivate() {
			jsn(w, map[string]any{"chyba": "Zadej platnou IP adresu přijímače v domácí síti."})
			return
		}
		terminal.Zavri()
		box.Krok("Zjišťuji, co přijímač nabízí (SSH, telnet, FTP, web)…") // KROKY_PRIPOJENI_V1
		porty := box.Porty(ip.String())
		if err := box.Pripoj(ip.String(), q.Heslo); err != nil {
			if errors.Is(err, box.ErrHeslo) {
				box.Krok("SSH odpovídá, ale heslo nesedí – zkouším telnet…")
			} else {
				box.Krok("SSH nejde – zkouším telnet…")
			}
			// čerstvý image: root nemá heslo a SSH bez hesla nepustí – nabídnout nastavení přes telnet, ale jen když telnet
			// opravdu pustí roota bez hesla (jinak je heslo jen špatně zadané)
			if (errors.Is(err, box.ErrHeslo) || errors.Is(err, box.ErrBezSSH)) && box.TelnetBezHesla(ip.String()) {
				jsn(w, map[string]any{"porty": porty, "chyba": "Root v přijímači zatím nemá heslo (nově nahraný image) a SSH bez hesla nepustí. Nastav heslo níže – program ho nastaví přes telnet a připojí se.", "telnet": true})
				return
			}
			if errors.Is(err, box.ErrHeslo) { // HESLO_NAVOD_V1: s návodem, jak heslo nastavit ovladačem
				jsn(w, map[string]any{"porty": porty, "chyba": "Přijímač odmítl heslo – je zadané špatně. Zadej heslo uživatele root, nebo když ho nikdo nezná, nastav nové ovladačem podle návodu níže.", "heslo": true, "navod": box.Navod(box.ObrazZWebu(ip.String()))})
				return
			}
			jsn(w, map[string]any{"porty": porty, "chyba": err.Error()})
			return
		}
		go box.ZapamatujNazev(ip.String()) // NAJDI_NAZEV_V1: název modelu pro příští hledání
		box.Krok("SSH OK – přihlášení se povedlo. Zjišťuji údaje o přijímači…")
		pripojeno(w, h)
	})
	m.HandleFunc("/pripojit-stav", func(w http.ResponseWriter, r *http.Request) { // KROKY_PRIPOJENI_V1
		if smi(w, r) {
			jsn(w, map[string]any{"krok": box.KrokPripojeni(), "porty": box.PortyPripojeni()})
		}
	})
	m.HandleFunc("/pomocnik", func(w http.ResponseWriter, r *http.Request) {
		if !smi(w, r) {
			return
		}
		if r.Method == "POST" {
			var q struct{ Co string }
			if cti(r, &q) != nil {
				w.WriteHeader(400)
				return
			}
			var err error
			if q.Co == "odebrat" {
				err = box.OdinstalujPomocnika()
			} else {
				err = box.InstalujPomocnika()
			}
			if err != nil {
				h.Chyba(w, err)
				return
			}
		}
		bezi, v := box.Pomocnik()
		jsn(w, map[string]any{"bezi": bezi, "verze": v, "aktualni": box.PomocnikVerze, "nainstalovany": box.PomocnikNainstalovany()})
	})
	m.HandleFunc("/restart", func(w http.ResponseWriter, r *http.Request) { // RESTART_V1: restart GUI / přijímače
		if !smi(w, r) {
			return
		}
		if r.Method == "POST" {
			var q struct {
				Co     string
				Presto bool
			}
			if cti(r, &q) != nil || (q.Co != "gui" && q.Co != "box") {
				w.WriteHeader(400)
				return
			}
			if _, _, ok := box.Udaje(); !ok {
				h.Chyba(w, box.ErrNepripojeno)
				return
			}
			if !q.Presto && box.Nahrava() {
				jsn(w, map[string]any{"nahrava": true})
				return
			}
			if !box.Restartuj(q.Co) {
				h.Chyba(w, errors.New("restart už běží"))
				return
			}
		}
		jsn(w, box.Restart())
	})
	m.HandleFunc("/klic", func(w http.ResponseWriter, r *http.Request) { // KLIC_V1: klíč počítače v přijímači
		if !smi(w, r) {
			return
		}
		if r.Method == "POST" {
			var q struct{ Co string }
			if cti(r, &q) != nil || (q.Co != "ulozit" && q.Co != "odebrat") {
				w.WriteHeader(400)
				return
			}
			var err error
			if q.Co == "ulozit" {
				err = box.UlozKlic()
			} else {
				err = box.OdeberKlic()
			}
			if err != nil {
				h.Chyba(w, err)
				return
			}
		}
		if _, _, ok := box.Udaje(); !ok {
			h.Chyba(w, box.ErrNepripojeno)
			return
		}
		jsn(w, map[string]any{"ulozeny": box.KlicVPrijimaci()})
	})
	m.HandleFunc("/pin", func(w http.ResponseWriter, r *http.Request) { // PIN_V1: rodičovský zámek a PIN nastavení
		if !smi(w, r) {
			return
		}
		if _, _, ok := box.Udaje(); !ok {
			h.Chyba(w, box.ErrNepripojeno)
			return
		}
		if r.Method == "POST" {
			var q struct {
				Co, Pin           string
				Kanaly, Nastaveni bool
				Sekce             map[string]bool
			}
			if cti(r, &q) != nil {
				w.WriteHeader(400)
				return
			}
			var err error
			if q.Co == "nastav" { // PIN_SEKCE_V1: zámky zvlášť + části menu
				err = box.PinNastav(q.Kanaly, q.Nastaveni, q.Sekce, q.Pin)
			} else {
				err = box.PinZmen(q.Co, q.Pin)
			}
			if err != nil {
				h.Chyba(w, err)
				return
			}
		}
		p, err := box.PinZjisti()
		if err != nil {
			h.Chyba(w, err)
			return
		}
		jsn(w, p)
	})
	m.HandleFunc("/heslo/zmena", func(w http.ResponseWriter, r *http.Request) {
		var q struct{ Stare, Nove string }
		if !smi(w, r) || r.Method != "POST" || cti(r, &q) != nil {
			return
		}
		if err := box.ZmenHeslo(q.Stare, q.Nove); err != nil {
			h.Chyba(w, err)
			return
		}
		jsn(w, map[string]any{"zprava": "Heslo root je změněné a ověřené přihlášením. Program už používá nové heslo."})
	})
	m.HandleFunc("/heslo", func(w http.ResponseWriter, r *http.Request) {
		if !smi(w, r) || r.Method != "POST" {
			return
		}
		var q struct{ IP, Stare, Heslo string }
		if cti(r, &q) != nil {
			w.WriteHeader(400)
			return
		}
		ip := net.ParseIP(strings.TrimSpace(q.IP))
		if ip == nil || ip.To4() == nil || !ip.IsPrivate() {
			jsn(w, map[string]any{"chyba": "Zadej platnou IP adresu přijímače v domácí síti."})
			return
		}
		if err := box.NastavHesloTelnet(ip.String(), q.Stare, q.Heslo); err != nil {
			h.Chyba(w, err)
			return
		}
		var err error
		for i := 0; i < 3; i++ { // dropbear/sshd si nové heslo přečte hned, ale pro jistotu chvíli zkoušet
			if err = box.Pripoj(ip.String(), q.Heslo); err == nil {
				break
			}
			time.Sleep(2 * time.Second)
		}
		if err != nil {
			jsn(w, map[string]any{"chyba": "Heslo je nastavené, ale SSH se stejně nepřipojilo: " + err.Error() + " Zkontroluj, jestli image má SSH server (v menu přijímače)."})
			return
		}
		pripojeno(w, h)
	})
	m.HandleFunc("/styly", func(w http.ResponseWriter, r *http.Request) {
		if !smi(w, r) {
			return
		}
		n, err := picony.Nabidka()
		if err != nil {
			h.Chyba(w, err)
			return
		}
		jsn(w, n)
	})
	m.HandleFunc("/picony/kontrola", func(w http.ResponseWriter, r *http.Request) {
		if !smi(w, r) {
			return
		}
		k, err := picony.Kontrola()
		if err != nil {
			h.Chyba(w, err)
			return
		}
		jsn(w, k)
	})
	m.HandleFunc("/stav", func(w http.ResponseWriter, r *http.Request) {
		if smi(w, r) {
			jsn(w, p.Stav())
		}
	})
	m.HandleFunc("/info", func(w http.ResponseWriter, r *http.Request) {
		if smi(w, r) {
			i, err := info()
			if err != nil {
				h.Chyba(w, err)
				return
			}
			jsn(w, i)
		}
	})
	m.HandleFunc("/spustit", func(w http.ResponseWriter, r *http.Request) {
		if !smi(w, r) || r.Method != "POST" {
			return
		}
		var v Volby
		if cti(r, &v) != nil {
			w.WriteHeader(400)
			return
		}
		if !p.Zacni() {
			jsn(w, map[string]any{"chyba": "Úprava už běží."})
			return
		}
		go func() { p.Konec(uprav(v, p)) }()
		jsn(w, map[string]any{})
	})
	m.HandleFunc("/zpet", func(w http.ResponseWriter, r *http.Request) {
		if !smi(w, r) || r.Method != "POST" {
			return
		}
		var q struct{ Co, Dir string }
		if cti(r, &q) != nil {
			w.WriteHeader(400)
			return
		}
		var t string
		var err error
		switch q.Co {
		case "nazvy":
			t, err = fastscan.VratNazvy()
		case "srvid":
			t, err = softcam.Vrat(q.Dir, p)
		default:
			t, err = picony.Vrat(q.Dir)
		}
		if err != nil {
			h.Chyba(w, err)
			return
		}
		jsn(w, map[string]any{"zprava": t})
	})
	m.HandleFunc("/aktualizace", func(w http.ResponseWriter, r *http.Request) {
		if !smi(w, r) {
			return
		}
		if r.Method != "POST" {
			jsn(w, map[string]any{"verze": verze, "nova": aktualizace.Nalezena()})
			return
		}
		if err := aktualizace.Proved(box.UA); err != nil {
			h.Chyba(w, err)
			return
		}
		jsn(w, map[string]any{"zprava": "Nová verze se spouští a otevře se v nové záložce. Tuto záložku můžeš zavřít."})
		go func() { time.Sleep(time.Second); os.Exit(0) }()
	})
	m.HandleFunc("/aktualizace/zjistit", func(w http.ResponseWriter, r *http.Request) {
		if !smi(w, r) {
			return
		}
		if _, err := aktualizace.Zjisti(verze, box.UA); err != nil {
			jsn(w, map[string]any{"verze": verze, "chyba": "Nabídku nové verze se nepodařilo zjistit, zkontroluj internet."})
			return
		}
		jsn(w, map[string]any{"verze": verze, "nova": aktualizace.Nalezena()})
	})
	editor.Pridej(m, h)
	terminal.Pridej(m, h)
	soubory.Pridej(m, h)
	balicky.Pridej(m, h)
	presun.Pridej(m, h)
	disky.Pridej(m, h) // DISKY_V1
	tunery.Pridej(m, h)
	image.Pridej(m, h)
	m.HandleFunc("/web/", func(w http.ResponseWriter, r *http.Request) { // skripty a styly – jen soubory z programu
		jm := strings.TrimPrefix(r.URL.Path, "/web/")
		if (!vPrijimaci && r.Host != l.Addr().String()) || (vPrijimaci && (!hostPovolen(r.Host) || !relace.platna(r))) || strings.Contains(jm, "/") || jm == "index.html" {
			w.WriteHeader(404)
			return
		}
		b, err := web.Soubory.ReadFile(jm)
		if err != nil {
			w.WriteHeader(404)
			return
		}
		if strings.HasSuffix(jm, ".css") {
			w.Header().Set("Content-Type", "text/css; charset=utf-8")
		} else if strings.HasSuffix(jm, ".js") {
			w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		} else {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		}
		w.Write(b)
	})
	fmt.Println(nazev, verze, "bezi. Pokud se okno neotevrelo, otevri v prohlizeci:")
	fmt.Println(adresa)
	fmt.Println("Az budes hotovy, toto okno zavri.")
	if os.Getenv("SAT_BEZ_OKNA") == "" && !vPrijimaci {
		otevriProhlizec(adresa)
	}
	_ = http.Serve(l, m)
}
