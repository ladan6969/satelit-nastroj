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
