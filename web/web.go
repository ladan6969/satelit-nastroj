// Package web: soubory okna programu (vložené do .exe) a společné pomocníky pro HTTP obsluhu modulů.
package web

import (
	"embed"
	"encoding/json"
	"io"
	"net/http"
)

//go:embed *.html *.js *.css *.txt *.json
var Soubory embed.FS

// H: pomocníci, které modul dostane při registraci (Pridej).
type H struct {
	Smi func(http.ResponseWriter, *http.Request) bool // jiné weby v prohlížeči nesmí program ovládat
	JSN func(http.ResponseWriter, any)
	Cti func(*http.Request, any) error
}

func NoveH(smi func(http.ResponseWriter, *http.Request) bool) H {
	return H{
		Smi: smi,
		JSN: func(w http.ResponseWriter, v any) {
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(v)
		},
		Cti: func(r *http.Request, v any) error { return json.NewDecoder(io.LimitReader(r.Body, 8192)).Decode(v) },
	}
}

// Chyba odpoví {"chyba": …}.
func (h H) Chyba(w http.ResponseWriter, err error) { h.JSN(w, map[string]any{"chyba": err.Error()}) }
