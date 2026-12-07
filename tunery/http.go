package tunery

import (
	"encoding/json"
	"io"
	"net/http"

	"satelit-nastroj/web"
)

func Pridej(m *http.ServeMux, h web.H) {
	m.HandleFunc("/tun/stav", func(w http.ResponseWriter, r *http.Request) {
		if !h.Smi(w, r) {
			return
		}
		s, _, _, err := Cti()
		if err != nil {
			h.Chyba(w, err)
			return
		}
		h.JSN(w, s)
	})
	m.HandleFunc("/tun/auto", func(w http.ResponseWriter, r *http.Request) { // AUTODISEQC_V1
		if !h.Smi(w, r) || r.Method != "POST" {
			return
		}
		var q struct {
			Cislo  int
			Diseqc string
		}
		if json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&q) != nil {
			w.WriteHeader(400)
			return
		}
		t, err := AutoZjisti(q.Cislo, q.Diseqc)
		if err != nil {
			h.Chyba(w, err)
			return
		}
		h.JSN(w, map[string]any{"zprava": t})
	})
	m.HandleFunc("/hl/info", func(w http.ResponseWriter, r *http.Request) { // HLEDANI_V1
		if !h.Smi(w, r) {
			return
		}
		i, err := HledaniInfo()
		if err != nil {
			h.Chyba(w, err)
			return
		}
		h.JSN(w, i)
	})
	m.HandleFunc("/hl/spust", func(w http.ResponseWriter, r *http.Request) {
		if !h.Smi(w, r) || r.Method != "POST" {
			return
		}
		var q struct {
			Polozky []HlPolozka
			Smazat  string
			Sitove  bool
		}
		if json.NewDecoder(io.LimitReader(r.Body, 65536)).Decode(&q) != nil {
			w.WriteHeader(400)
			return
		}
		if err := HledaniSpust(q.Polozky, q.Smazat, q.Sitove); err != nil {
			h.Chyba(w, err)
			return
		}
		h.JSN(w, map[string]any{"ok": true})
	})
	m.HandleFunc("/hl/stav", func(w http.ResponseWriter, r *http.Request) {
		if !h.Smi(w, r) {
			return
		}
		s, err := HledaniStav()
		if err != nil {
			h.Chyba(w, err)
			return
		}
		h.JSN(w, s)
	})
	m.HandleFunc("/tun/ulozit", func(w http.ResponseWriter, r *http.Request) {
		if !h.Smi(w, r) || r.Method != "POST" {
			return
		}
		var q struct{ Zmeny []Zmena }
		if json.NewDecoder(io.LimitReader(r.Body, 65536)).Decode(&q) != nil {
			w.WriteHeader(400)
			return
		}
		t, err := Uloz(q.Zmeny)
		if err != nil {
			h.Chyba(w, err)
			return
		}
		h.JSN(w, map[string]any{"zprava": t})
	})
}
