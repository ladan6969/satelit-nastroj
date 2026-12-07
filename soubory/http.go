package soubory

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"satelit-nastroj/web"
)

// Pridej zaregistruje obsluhu správce souborů v okně programu.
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
	vysl := func(w http.ResponseWriter, err error) {
		if err != nil {
			h.Chyba(w, err)
			return
		}
		h.JSN(w, map[string]any{})
	}
	m.HandleFunc("/fs/seznam", func(w http.ResponseWriter, r *http.Request) {
		if !h.Smi(w, r) {
			return
		}
		v, err := Seznam(r.URL.Query().Get("strana"), r.URL.Query().Get("cesta"))
		if err != nil {
			h.Chyba(w, err)
			return
		}
		h.JSN(w, v)
	})
	m.HandleFunc("/fs/kopiruj", func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			Z, Na   string
			Cesty   []string
			Cil     string
			Prepsat bool
		}
		if post(w, r, &q, 1<<20) {
			err := Kopiruj(q.Z, q.Na, q.Cesty, q.Cil, q.Prepsat)
			if JeExistuje(err) {
				h.JSN(w, map[string]any{"chyba": err.Error(), "prepsat": true})
				return
			}
			vysl(w, err)
		}
	})
	m.HandleFunc("/fs/stav", func(w http.ResponseWriter, r *http.Request) {
		if h.Smi(w, r) {
			h.JSN(w, uloha.Stav())
		}
	})
	m.HandleFunc("/fs/zrusit", func(w http.ResponseWriter, r *http.Request) {
		if h.Smi(w, r) && r.Method == "POST" {
			Zrus()
			h.JSN(w, map[string]any{})
		}
	})
	m.HandleFunc("/fs/smazat", func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			Strana string
			Cesty  []string
		}
		if post(w, r, &q, 1<<20) {
			vysl(w, Smaz(q.Strana, q.Cesty))
		}
	})
	m.HandleFunc("/fs/prejmenovat", func(w http.ResponseWriter, r *http.Request) {
		var q struct{ Strana, Cesta, Jmeno string }
		if post(w, r, &q, 65536) {
			vysl(w, Prejmenuj(q.Strana, q.Cesta, q.Jmeno))
		}
	})
	m.HandleFunc("/fs/slozka", func(w http.ResponseWriter, r *http.Request) {
		var q struct{ Strana, Kde, Jmeno string }
		if post(w, r, &q, 65536) {
			vysl(w, NovaSlozka(q.Strana, q.Kde, q.Jmeno))
		}
	})
	m.HandleFunc("/fs/cti", func(w http.ResponseWriter, r *http.Request) {
		if !h.Smi(w, r) {
			return
		}
		t, err := CtiText(r.URL.Query().Get("strana"), r.URL.Query().Get("cesta"))
		if err != nil {
			h.Chyba(w, err)
			return
		}
		h.JSN(w, map[string]any{"text": t})
	})
	m.HandleFunc("/fs/obrazek", func(w http.ResponseWriter, r *http.Request) { // NAHLED_OBR_V1
		if !h.Smi(w, r) {
			return
		}
		b, typ, err := CtiObrazek(r.URL.Query().Get("strana"), r.URL.Query().Get("cesta"))
		if err != nil {
			h.Chyba(w, err)
			return
		}
		w.Header().Set("Content-Type", typ)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-store")
		w.Write(b)
	})
	m.HandleFunc("/fs/ulozit", func(w http.ResponseWriter, r *http.Request) {
		var q struct{ Strana, Cesta, Obsah string }
		if post(w, r, &q, maxText*2) {
			vysl(w, UlozText(q.Strana, q.Cesta, q.Obsah))
		}
	})
}

// JeExistuje: chyba kopírování kvůli souborům, které už v cíli jsou
func JeExistuje(err error) bool {
	var e *ErrExistuje
	return errors.As(err, &e)
}
