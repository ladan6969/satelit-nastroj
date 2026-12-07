package disky

import (
	"errors"
	"net/http"
	"strings"

	"satelit-nastroj/box"
	"satelit-nastroj/web"
)

func Pridej(m *http.ServeMux, h web.H) {
	m.HandleFunc("/disky/stav", func(w http.ResponseWriter, r *http.Request) {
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
	m.HandleFunc("/disky/uloha", func(w http.ResponseWriter, r *http.Request) {
		if h.Smi(w, r) {
			st := Uloha.Stav()
			if c, _ := st["chyba"].(string); c != "" && jePouziva(c) {
				st["pouziva"] = true
			}
			h.JSN(w, st)
		}
	})
	m.HandleFunc("/disky/akce", func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			Co, Dev, Kam, FS, Stitek string
			Natrvalo, SGUI, Presto   bool
		}
		if !h.Smi(w, r) || r.Method != "POST" || h.Cti(r, &q) != nil {
			return
		}
		// nahrávání by se přerušilo – zeptat se
		if (q.Co == "odpojit" || q.Co == "formatovat" || q.Co == "kontrola") && !q.Presto && box.Nahrava() {
			h.JSN(w, map[string]any{"nahrava": true})
			return
		}
		var t string
		var err error
		switch q.Co {
		case "pripojit":
			t, err = Pripoj(q.Dev, q.Kam, q.Natrvalo)
		case "odpojit":
			t, err = Odpoj(q.Dev, q.SGUI)
		case "zrusit-trvale":
			t, err = ZrusTrvale(q.Dev)
		case "formatovat":
			err = Formatuj(Format{Cil: q.Dev, FS: q.FS, Stitek: q.Stitek, Kam: q.Kam, Natrvalo: q.Natrvalo, SGUI: q.SGUI})
			t = "uloha"
		case "kontrola":
			err = Kontroluj(q.Dev, q.SGUI)
			t = "uloha"
		case "smart":
			v, e := Smart(q.Dev)
			if e != nil {
				h.Chyba(w, e)
				return
			}
			h.JSN(w, map[string]any{"smart": v})
			return
		default:
			err = errors.New("neznámá akce")
		}
		var p *ErrPouziva
		if errors.As(err, &p) {
			h.JSN(w, map[string]any{"chyba": err.Error(), "pouziva": true})
			return
		}
		if err != nil {
			h.Chyba(w, err)
			return
		}
		if t == "uloha" {
			h.JSN(w, map[string]any{"uloha": true})
			return
		}
		h.JSN(w, map[string]any{"zprava": t})
	})
}

func jePouziva(c string) bool { return strings.Contains(c, "se právě používá") }
