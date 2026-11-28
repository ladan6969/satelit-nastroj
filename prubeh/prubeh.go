// Package prubeh: fronta jedné úpravy s krokem, procenty a logem, jak ji ukazuje okno programu (/stav).
package prubeh

import "sync"

type Prubeh struct {
	mu     sync.Mutex
	krok   string
	pct    int
	bezi   bool
	hotovo bool
	chyba  string
	log    []string
}

func (p *Prubeh) Krok(k string, pct int) { p.mu.Lock(); p.krok, p.pct = k, pct; p.mu.Unlock() }
func (p *Prubeh) Zapis(t string)         { p.mu.Lock(); p.log = append(p.log, t); p.mu.Unlock() }

// Log vrátí kopii zapsaných řádků (pro testy).
func (p *Prubeh) Log() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.log...)
}

// Zacni připraví novou úpravu; false = jiná ještě běží.
func (p *Prubeh) Zacni() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.bezi {
		return false
	}
	p.bezi, p.hotovo, p.chyba, p.pct, p.krok, p.log = true, false, "", 0, "Začínám…", nil
	return true
}

// Konec uzavře úpravu chybou, nebo jako hotovou.
func (p *Prubeh) Konec(err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.bezi = false
	if err != nil {
		p.chyba = err.Error()
	} else {
		p.hotovo, p.pct, p.krok = true, 100, "Hotovo"
	}
}

// Stav pro okno programu.
func (p *Prubeh) Stav() map[string]any {
	p.mu.Lock()
	defer p.mu.Unlock()
	return map[string]any{"krok": p.krok, "pct": p.pct, "bezi": p.bezi, "hotovo": p.hotovo, "chyba": p.chyba, "log": append([]string(nil), p.log...)}
}
