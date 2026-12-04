package box

// NAJDI_NAZEV_V1 (30. 11. 2026, uživatel: „jak zjistit zaheslovaný“): přijímač s heslem k OpenWebif nic o modelu bez
// přihlášení neřekne (vše 401), jen jméno v síti z avahi (gbue4k). Celý název (displaybrand + displaymodel z
// /usr/lib/enigma.info) si proto program zapamatuje při připojení a při dalším hledání ho ukáže – podle IP, a když se IP
// změní, podle jména v síti. Ukládá se v počítači: <UserConfigDir>/E2Studio/prijimace.json.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

type znamy struct {
	Nazev string `json:"nazev"`
	Sit   string `json:"sit,omitempty"` // jméno v síti (/etc/hostname)
}

var znamiMu sync.Mutex

func znamiCesta() string {
	d, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(d, "E2Studio", "prijimace.json")
}

func znamiCti() map[string]znamy {
	m := map[string]znamy{}
	if f := znamiCesta(); f != "" {
		if b, err := os.ReadFile(f); err == nil {
			json.Unmarshal(b, &m)
		}
	}
	return m
}

// ZapamatujNazev: po připojení přečte název modelu a jméno v síti a uloží je k IP
func ZapamatujNazev(adresa string) {
	o, err := Prikaz(`cat /etc/hostname 2>/dev/null; echo "@@"; grep -E "^(displaybrand|displaymodel|machinebrand|machinename)=" /usr/lib/enigma.info 2>/dev/null`)
	if err != nil && o == "" {
		return
	}
	sit, info, _ := strings.Cut(o, "@@")
	v := map[string]string{}
	for _, l := range strings.Split(info, "\n") {
		if k, x, ok := strings.Cut(strings.TrimSpace(l), "="); ok {
			v[k] = strings.Trim(strings.TrimSpace(x), `'"`)
		}
	}
	nazev := strings.TrimSpace(v["displaybrand"] + " " + v["displaymodel"])
	if nazev == "" {
		nazev = strings.TrimSpace(v["machinebrand"] + " " + v["machinename"])
	}
	z := znamy{Nazev: nazev, Sit: strings.TrimSpace(sit)}
	if z.Nazev == "" && z.Sit == "" {
		return
	}
	znamiMu.Lock()
	defer znamiMu.Unlock()
	f := znamiCesta()
	if f == "" {
		return
	}
	m := znamiCti()
	for ip, x := range m { // přijímač dostal jinou IP – starý záznam pryč
		if z.Sit != "" && x.Sit == z.Sit && ip != adresa {
			delete(m, ip)
		}
	}
	m[adresa] = z
	if b, err := json.MarshalIndent(m, "", " "); err == nil {
		os.MkdirAll(filepath.Dir(f), 0o700)
		os.WriteFile(f, b, 0o600)
	}
}

// znamyNazev: zapamatovaný název pro IP (jen když sedí i jméno v síti, pokud ho známe), jinak podle jména v síti
func znamyNazev(ip, sit string) string {
	znamiMu.Lock()
	m := znamiCti()
	znamiMu.Unlock()
	if z, ok := m[ip]; ok && z.Nazev != "" && (sit == "" || z.Sit == "" || z.Sit == sit) {
		return z.Nazev
	}
	if sit != "" {
		for _, z := range m {
			if z.Sit == sit && z.Nazev != "" {
				return z.Nazev
			}
		}
	}
	return ""
}

// Znami: dříve připojené přijímače (IP → název) – POROVNANI_V1, výběr druhého přijímače v editoru kanálů
func Znami() map[string]string {
	znamiMu.Lock()
	m := znamiCti()
	znamiMu.Unlock()
	out := map[string]string{}
	for ip, z := range m {
		n := z.Nazev
		if n == "" {
			n = z.Sit
		}
		out[ip] = n
	}
	return out
}
