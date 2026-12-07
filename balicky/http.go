package balicky

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"

	"satelit-nastroj/web"
)

// Pridej zaregistruje obsluhu pluginů a softcamů v okně programu.
func Pridej(m *http.ServeMux, h web.H) {
	post := func(w http.ResponseWriter, r *http.Request, v any, limit int64) bool {
		if !h.Smi(w, r) || r.Method != "POST" {
			return false
		}
		if json.NewDecoder(io.LimitReader(r.Body, limit)).Decode(v) != nil {
			w.WriteHeader(400)
			return false
		}
		return true
	}
	vysl := func(w http.ResponseWriter, zprava string, err error) {
		if err != nil {
			h.Chyba(w, err)
			return
		}
		h.JSN(w, map[string]any{"zprava": zprava})
	}
	m.HandleFunc("/bal/stav", func(w http.ResponseWriter, r *http.Request) {
		if !h.Smi(w, r) {
			return
		}
		s, err := Stav()
		if err != nil {
			h.Chyba(w, err)
			return
		}
		s["uloha"] = Uloha.Stav()
		h.JSN(w, s)
	})
	m.HandleFunc("/bal/uloha", func(w http.ResponseWriter, r *http.Request) {
		if h.Smi(w, r) {
			h.JSN(w, Uloha.Stav())
		}
	})
	m.HandleFunc("/bal/hledat", func(w http.ResponseWriter, r *http.Request) {
		if !h.Smi(w, r) {
			return
		}
		b, n, k, err := HledejKat(r.URL.Query().Get("q"), r.URL.Query().Get("druh"), r.URL.Query().Get("kat")) // KATEGORIE_V1
		if err != nil {
			h.Chyba(w, err)
			return
		}
		h.JSN(w, map[string]any{"baliky": b, "celkem": n, "kategorie": k})
	})
	m.HandleFunc("/bal/akce", func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			Co     string
			Baliky []string
			Cam    string
		}
		if !post(w, r, &q, 65536) {
			return
		}
		var err error
		switch q.Co {
		case "update":
			err = AktualizujFeed()
		case "instalovat":
			err = Instaluj(q.Baliky)
		case "odinstalovat":
			err = Odinstaluj(q.Baliky)
		case "gui":
			err = RestartGUI()
		case "feed":
			err = SoftcamFeed()
		case "aktivovat":
			err = AktivujSoftcam(q.Cam)
		case "restart":
			err = RestartSoftcam()
		default:
			w.WriteHeader(400)
			return
		}
		vysl(w, "", err)
	})
	m.HandleFunc("/bal/nahrat", func(w http.ResponseWriter, r *http.Request) {
		if !h.Smi(w, r) || r.Method != "POST" {
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 120<<20)
		f, hl, err := r.FormFile("soubor")
		if err != nil {
			h.JSN(w, map[string]any{"chyba": "Soubor se nenahrál (max. 100 MB)."})
			return
		}
		defer f.Close()
		data, err := io.ReadAll(f)
		if err != nil {
			h.JSN(w, map[string]any{"chyba": "Soubor se nenahrál."})
			return
		}
		t, err := Nahraj(hl.Filename, data)
		vysl(w, t, err)
	})
	m.HandleFunc("/bal/smazat", func(w http.ResponseWriter, r *http.Request) {
		var q struct{ Jmeno string }
		if post(w, r, &q, 4096) {
			t, err := SmazNahrany(q.Jmeno)
			vysl(w, t, err)
		}
	})
	m.HandleFunc("/bal/archiv", func(w http.ResponseWriter, r *http.Request) {
		if !h.Smi(w, r) {
			return
		}
		if r.Method != "POST" {
			s, err := ArchivStav()
			if err != nil {
				h.Chyba(w, err)
				return
			}
			h.JSN(w, s)
			return
		}
		var v VolbyArchiv
		if h.Cti(r, &v) != nil {
			w.WriteHeader(400)
			return
		}
		vysl(w, "", InstalujArchiv(v))
	})
	m.HandleFunc("/emu/stav", func(w http.ResponseWriter, r *http.Request) {
		if !h.Smi(w, r) {
			return
		}
		s, err := StavSoftcamuZjisti()
		if err != nil {
			h.Chyba(w, err)
			return
		}
		h.JSN(w, s)
	})
	m.HandleFunc("/emu/seznam", func(w http.ResponseWriter, r *http.Request) {
		if !h.Smi(w, r) {
			return
		}
		s, err := Konfigurace()
		if err != nil {
			h.Chyba(w, err)
			return
		}
		h.JSN(w, s)
	})
	m.HandleFunc("/emu/cti", func(w http.ResponseWriter, r *http.Request) {
		if !h.Smi(w, r) {
			return
		}
		t, err := CtiKonf(r.URL.Query().Get("cesta"))
		if err != nil {
			h.Chyba(w, err)
			return
		}
		h.JSN(w, map[string]any{"text": t})
	})
	m.HandleFunc("/emu/ulozit", func(w http.ResponseWriter, r *http.Request) {
		var q struct{ Cesta, Obsah string }
		if post(w, r, &q, 4<<20) {
			vysl(w, "Uloženo. Původní soubor je v záloze "+q.Cesta+".pred-e2studio. Změny se projeví po restartu softcamu.", UlozKonf(q.Cesta, q.Obsah))
		}
	})
	m.HandleFunc("/emu/vratit", func(w http.ResponseWriter, r *http.Request) {
		var q struct{ Cesta string }
		if post(w, r, &q, 4096) {
			vysl(w, "Soubor je vrácený do stavu před první změnou.", VratKonf(q.Cesta))
		}
	})
	m.HandleFunc("/emu/zaloha", func(w http.ResponseWriter, r *http.Request) {
		if !h.Smi(w, r) {
			return
		}
		data, jm, err := ZalohaEmu()
		if err != nil {
			http.Error(w, err.Error(), 404)
			return
		}
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", `attachment; filename="`+jm+`"`)
		w.Header().Set("Content-Length", strconv.Itoa(len(data)))
		w.Write(data)
	})
	m.HandleFunc("/emu/obnovit", func(w http.ResponseWriter, r *http.Request) {
		if !h.Smi(w, r) || r.Method != "POST" {
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, maxZipEmu+(1<<20))
		f, _, err := r.FormFile("soubor")
		if err != nil {
			h.JSN(w, map[string]any{"chyba": "Soubor se nenahrál (max. 40 MB)."})
			return
		}
		defer f.Close()
		data, err := io.ReadAll(f)
		if err != nil {
			h.JSN(w, map[string]any{"chyba": "Soubor se nenahrál."})
			return
		}
		t, err := ObnovEmu(data, r.URL.Query().Get("cil"))
		vysl(w, t, err)
	})
	// ZALOHA_ARCHIVY_V1: záloha ZIP/RAR/TAR/TAR.GZ z počítače nebo z disku přijímače → náhled → obnova vybraného
	m.HandleFunc("/emu/zaloha/nacti", func(w http.ResponseWriter, r *http.Request) {
		if !h.Smi(w, r) || r.Method != "POST" {
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, maxArchivEmu+(1<<20))
		f, hl, err := r.FormFile("soubor") // velký soubor (záloha image) si net/http odloží do dočasného souboru
		if err != nil {
			h.JSN(w, map[string]any{"chyba": "Soubor se nenahrál (max. 2 GB)."})
			return
		}
		defer f.Close()
		if r.MultipartForm != nil {
			defer r.MultipartForm.RemoveAll()
		}
		o, err := NactiZalohu(f, hl.Size, hl.Filename)
		if err != nil {
			h.Chyba(w, err)
			return
		}
		h.JSN(w, o)
	})
	m.HandleFunc("/emu/zaloha/seznam", func(w http.ResponseWriter, r *http.Request) {
		if !h.Smi(w, r) {
			return
		}
		z, err := ZalohyVPrijimaci()
		if err != nil {
			h.Chyba(w, err)
			return
		}
		h.JSN(w, z)
	})
	m.HandleFunc("/emu/zaloha/prijimac", func(w http.ResponseWriter, r *http.Request) {
		var q struct{ Cesta string }
		if !post(w, r, &q, 4096) {
			return
		}
		o, err := NactiZalohuZPrijimace(q.Cesta)
		if err != nil {
			h.Chyba(w, err)
			return
		}
		h.JSN(w, o)
	})
	m.HandleFunc("/emu/zaloha/obnovit", func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			Id, Cil string
			Vyber   []int
		}
		if !post(w, r, &q, 64<<10) {
			return
		}
		t, err := ObnovZalohu(q.Id, q.Cil, q.Vyber)
		vysl(w, t, err)
	})
	m.HandleFunc("/emu/prevod", func(w http.ResponseWriter, r *http.Request) {
		var q PrevodDotaz
		if !post(w, r, &q, 4<<20) {
			return
		}
		v, err := Preved(q)
		if err != nil {
			h.Chyba(w, err)
			return
		}
		h.JSN(w, v)
	})
	m.HandleFunc("/emu/smazat", func(w http.ResponseWriter, r *http.Request) {
		var q struct{ Cesta string }
		if post(w, r, &q, 4096) {
			vysl(w, "Smazáno. Obsah zůstal v "+q.Cesta+".pred-e2studio – tlačítko Vrátit původní ho vrátí.", SmazKonf(q.Cesta))
		}
	})
	m.HandleFunc("/emu/log", func(w http.ResponseWriter, r *http.Request) {
		if !h.Smi(w, r) {
			return
		}
		t, err := Log(r.URL.Query().Get("cesta"))
		if err != nil {
			h.Chyba(w, err)
			return
		}
		h.JSN(w, map[string]any{"text": t})
	})
}
