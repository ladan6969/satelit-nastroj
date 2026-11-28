package image

import (
	"errors"
	"net/http"

	"satelit-nastroj/web"
)

// Pridej zaregistruje obsluhu nahrání image.
func Pridej(m *http.ServeMux, h web.H) {
	m.HandleFunc("/img/info", func(w http.ResponseWriter, r *http.Request) {
		if !h.Smi(w, r) {
			return
		}
		p, err := InfoPrijimace()
		if err != nil {
			h.Chyba(w, err)
			return
		}
		h.JSN(w, map[string]any{"prijimac": p, "uloha": Uloha.Stav()})
	})
	m.HandleFunc("/img/nahrat", func(w http.ResponseWriter, r *http.Request) { // ZIP z počítače, proudem (image má stovky MB)
		if !h.Smi(w, r) || r.Method != "POST" {
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 4<<30)
		mr, err := r.MultipartReader()
		if err != nil {
			h.Chyba(w, errors.New("soubor se nenahrál"))
			return
		}
		for {
			part, err := mr.NextPart()
			if err != nil {
				h.Chyba(w, errors.New("v požadavku chybí ZIP"))
				return
			}
			if part.FormName() == "soubor" {
				ro, err := UlozZip(part.FileName(), part)
				if err != nil {
					h.Chyba(w, err)
					return
				}
				h.JSN(w, ro)
				return
			}
		}
	})
	m.HandleFunc("/img/zbox", func(w http.ResponseWriter, r *http.Request) {
		var q struct{ Cesta string }
		if !h.Smi(w, r) || r.Method != "POST" || h.Cti(r, &q) != nil {
			return
		}
		ro, err := RozeberBox(q.Cesta)
		if err != nil {
			h.Chyba(w, err)
			return
		}
		h.JSN(w, ro)
	})
	m.HandleFunc("/img/flash", func(w http.ResponseWriter, r *http.Request) {
		var v Volby
		if !h.Smi(w, r) || r.Method != "POST" || h.Cti(r, &v) != nil {
			return
		}
		if err := Flash(v); err != nil {
			h.Chyba(w, err)
			return
		}
		h.JSN(w, map[string]any{})
	})
	m.HandleFunc("/img/slot", func(w http.ResponseWriter, r *http.Request) {
		var q struct{ Slot int }
		if !h.Smi(w, r) || r.Method != "POST" || h.Cti(r, &q) != nil {
			return
		}
		if err := SpustSlot(q.Slot); err != nil {
			h.Chyba(w, err)
			return
		}
		h.JSN(w, map[string]any{"zprava": "Přijímač se restartuje do slotu. Spojení se přeruší – po naběhnutí se připoj znovu (jiný image může mít jiné heslo)."})
	})
	m.HandleFunc("/img/uloha", func(w http.ResponseWriter, r *http.Request) {
		if h.Smi(w, r) {
			h.JSN(w, Uloha.Stav())
		}
	})
}
