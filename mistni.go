//go:build !e2p

package main

import "net/http"

// Běžné sestavení: program běží jen na tomto počítači (127.0.0.1), jiné režimy nejsou.
const vPrijimaci = false

type bezRelace struct{}

var relace bezRelace

func (bezRelace) nacti()                    {}
func (bezRelace) platna(*http.Request) bool { return false }
func hostPovolen(string) bool               { return false }
func pripravMistniKlic() error              { return nil }
func portPrijimace() string                 { return "" }
func obsluhaPrihlaseni(*http.ServeMux)      {}
