package presun

import (
	"net/http"

	"satelit-nastroj/web"
)

func Pridej(m *http.ServeMux, h web.H) {
	m.HandleFunc("/pm/stav", func(w http.ResponseWriter, r *http.Request) {
		if !h.Smi(w, r) {
			return
		}
		s, err := Zjisti()
		if err != nil {
			h.Chyba(w, err)
			return
		}
		h.JSN(w, s)
	})
	m.HandleFunc("/pm/uloha", func(w http.ResponseWriter, r *http.Request) {
		if h.Smi(w, r) {
			h.JSN(w, Uloha.Stav())
		}
	})
	m.HandleFunc("/pm/akce", func(w http.ResponseWriter, r *http.Request) {
		var q struct{ Co, Cesta, Disk string }
		if !h.Smi(w, r) || r.Method != "POST" || h.Cti(r, &q) != nil {
			return
		}
		var err error
		if q.Co == "vratit" {
			err = Vrat(q.Cesta)
		} else {
			err = Presun(q.Cesta, q.Disk)
		}
		if err != nil {
			h.Chyba(w, err)
			return
		}
		h.JSN(w, map[string]any{})
	})
}
