package image

import (
	"errors"
	"io"
	"net/http"
	"os"
	"strconv"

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
	m.HandleFunc("/img/misto", func(w http.ResponseWriter, r *http.Request) {
		if !h.Smi(w, r) {
			return
		}
		ro, err := ZnovuMisto()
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
	m.HandleFunc("/img/disk", func(w http.ResponseWriter, r *http.Request) {
		var q struct{ Co, Dev string }
		if !h.Smi(w, r) || r.Method != "POST" || h.Cti(r, &q) != nil {
			return
		}
		pripoj := PripojDisk
		if q.Co == "opravit" {
			pripoj = OpravDisk
		}
		t, err := pripoj(q.Dev)
		if err != nil {
			h.Chyba(w, err)
			return
		}
		h.JSN(w, map[string]any{"zprava": t})
	})
	m.HandleFunc("/img/slot/vyprazdnit", func(w http.ResponseWriter, r *http.Request) {
		var q struct{ Slot int }
		if !h.Smi(w, r) || r.Method != "POST" || h.Cti(r, &q) != nil {
			return
		}
		if err := VyprazdniSlot(q.Slot); err != nil {
			h.Chyba(w, err)
			return
		}
		h.JSN(w, map[string]any{})
	})
	m.HandleFunc("/img/online/distribuce", func(w http.ResponseWriter, r *http.Request) {
		if !h.Smi(w, r) {
			return
		}
		p, err := InfoPrijimace()
		if err != nil {
			h.Chyba(w, err)
			return
		}
		d, err := SeznamDistribuci(p.Model)
		if err != nil {
			h.Chyba(w, err)
			return
		}
		h.JSN(w, map[string]any{"model": p.Model, "distribuce": d})
	})
	m.HandleFunc("/img/online/seznam", func(w http.ResponseWriter, r *http.Request) {
		if !h.Smi(w, r) {
			return
		}
		v, err := SeznamImage(r.URL.Query().Get("dist"))
		if err != nil {
			h.Chyba(w, err)
			return
		}
		h.JSN(w, map[string]any{"verze": v})
	})
	m.HandleFunc("/img/online/misto", func(w http.ResponseWriter, r *http.Request) {
		if !h.Smi(w, r) {
			return
		}
		vel, _ := strconv.ParseInt(r.URL.Query().Get("vel"), 10, 64)
		slot, _ := strconv.Atoi(r.URL.Query().Get("slot"))
		potreba, disk, disky, ram, err := Misto(vel, slot)
		if err != nil {
			h.Chyba(w, err)
			return
		}
		h.JSN(w, map[string]any{"potrebaMB": potreba, "disk": disk, "disky": disky, "ramMB": ram, "pamet": disk == Pamet, "primo": disk == "primo"})
	})
	m.HandleFunc("/img/online/recovery", func(w http.ResponseWriter, r *http.Request) { // RECOVERY_V1
		if !h.Smi(w, r) {
			return
		}
		d, err := RecoveryInfo(r.URL.Query().Get("odkaz"))
		if err != nil {
			h.Chyba(w, err)
			return
		}
		h.JSN(w, d)
	})
	m.HandleFunc("/img/online/recovery/priprav", func(w http.ResponseWriter, r *http.Request) {
		var q struct{ Odkaz, Disk string }
		if !h.Smi(w, r) || r.Method != "POST" || h.Cti(r, &q) != nil {
			return
		}
		if err := PripravRecovery(q.Odkaz, q.Disk); err != nil {
			h.Chyba(w, err)
			return
		}
		h.JSN(w, map[string]any{})
	})
	m.HandleFunc("/img/online/flash", func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			Odkaz string
			Volby
		}
		if !h.Smi(w, r) || r.Method != "POST" || h.Cti(r, &q) != nil {
			return
		}
		if err := FlashOnline(q.Odkaz, q.Volby); err != nil {
			h.Chyba(w, err)
			return
		}
		h.JSN(w, map[string]any{})
	})
	m.HandleFunc("/img/zaloha", func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			Slot int
			NaPC bool
		}
		if !h.Smi(w, r) || r.Method != "POST" || h.Cti(r, &q) != nil {
			return
		}
		if err := ZalohaStart(q.Slot, q.NaPC); err != nil {
			h.Chyba(w, err)
			return
		}
		h.JSN(w, map[string]any{})
	})
	m.HandleFunc("/img/pczaloha", func(w http.ResponseWriter, r *http.Request) {
		if !h.Smi(w, r) {
			return
		}
		if r.Method == "POST" { // uloženo – dočasnou kopii smazat
			SmazPCZalohu()
			h.JSN(w, map[string]any{})
			return
		}
		c, jm := PCZaloha()
		f, err := os.Open(c)
		if c == "" || err != nil {
			http.Error(w, "záloha už není", 404)
			return
		}
		defer f.Close()
		if st, err := f.Stat(); err == nil {
			w.Header().Set("Content-Length", strconv.FormatInt(st.Size(), 10))
		}
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", `attachment; filename="`+jm+`"`)
		io.Copy(w, f)
	})
	m.HandleFunc("/img/zip/stahnout", func(w http.ResponseWriter, r *http.Request) {
		if !h.Smi(w, r) {
			return
		}
		if err := StahniZip(w, r.URL.Query().Get("cesta")); err != nil {
			http.Error(w, err.Error(), 404)
		}
	})
	m.HandleFunc("/img/zip/smazat", func(w http.ResponseWriter, r *http.Request) {
		var q struct{ Cesta string }
		if !h.Smi(w, r) || r.Method != "POST" || h.Cti(r, &q) != nil {
			return
		}
		if err := SmazZip(q.Cesta); err != nil {
			h.Chyba(w, err)
			return
		}
		h.JSN(w, map[string]any{})
	})
	m.HandleFunc("/img/nast/seznam", func(w http.ResponseWriter, r *http.Request) {
		if !h.Smi(w, r) {
			return
		}
		z, err := SeznamNastaveni()
		if err != nil {
			h.Chyba(w, err)
			return
		}
		h.JSN(w, map[string]any{"zalohy": z})
	})
	m.HandleFunc("/img/nast/zaloha", func(w http.ResponseWriter, r *http.Request) {
		var q struct{ NaPC bool }
		if !h.Smi(w, r) || r.Method != "POST" || h.Cti(r, &q) != nil {
			return
		}
		if err := NastaveniZaloha(q.NaPC); err != nil {
			h.Chyba(w, err)
			return
		}
		h.JSN(w, map[string]any{})
	})
	m.HandleFunc("/img/nast/obnovit", func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			Cesta   string
			Pluginy bool
		}
		if !h.Smi(w, r) || r.Method != "POST" || h.Cti(r, &q) != nil {
			return
		}
		if err := ObnovNastaveni(q.Cesta, q.Pluginy); err != nil {
			h.Chyba(w, err)
			return
		}
		h.JSN(w, map[string]any{})
	})
	m.HandleFunc("/img/nast/smazat", func(w http.ResponseWriter, r *http.Request) {
		var q struct{ Cesta string }
		if !h.Smi(w, r) || r.Method != "POST" || h.Cti(r, &q) != nil {
			return
		}
		if err := SmazNastaveni(q.Cesta); err != nil {
			h.Chyba(w, err)
			return
		}
		h.JSN(w, map[string]any{})
	})
	m.HandleFunc("/img/nast/obnovitpc", func(w http.ResponseWriter, r *http.Request) {
		if !h.Smi(w, r) || r.Method != "POST" {
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 210<<20)
		f, _, err := r.FormFile("soubor")
		if err != nil {
			h.Chyba(w, errors.New("soubor se nenahrál"))
			return
		}
		defer f.Close()
		if err := ObnovZPC(f, r.FormValue("pluginy") == "1"); err != nil {
			h.Chyba(w, err)
			return
		}
		h.JSN(w, map[string]any{})
	})
	m.HandleFunc("/img/nast/nahrat", func(w http.ResponseWriter, r *http.Request) {
		if !h.Smi(w, r) || r.Method != "POST" {
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 210<<20)
		mr, err := r.MultipartReader()
		if err != nil {
			h.Chyba(w, errors.New("soubor se nenahrál"))
			return
		}
		for {
			part, err := mr.NextPart()
			if err != nil {
				h.Chyba(w, errors.New("v požadavku chybí soubor"))
				return
			}
			if part.FormName() == "soubor" {
				t, err := NahrajNastaveni(part)
				if err != nil {
					h.Chyba(w, err)
					return
				}
				h.JSN(w, map[string]any{"zprava": t})
				return
			}
		}
	})
	m.HandleFunc("/img/uloha", func(w http.ResponseWriter, r *http.Request) {
		if h.Smi(w, r) {
			h.JSN(w, Uloha.Stav())
		}
	})
}
