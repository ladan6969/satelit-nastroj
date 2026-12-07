package aktualizace

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNovejsi(t *testing.T) {
	for _, c := range []struct {
		a, b string
		ok   bool
	}{{"0.4.0", "0.3.3", true}, {"0.3.10", "0.3.9", true}, {"0.4.0", "0.4.0", false}, {"0.3.3", "0.4.0", false}, {"1.0", "0.9.9", true}, {"0.4.0.1", "0.4.0", true}} {
		if Novejsi(c.a, c.b) != c.ok {
			t.Errorf("%s > %s má být %v", c.a, c.b, c.ok)
		}
	}
}

func TestZjistiAStahni(t *testing.T) {
	data := []byte("nový program")
	s := sha256.Sum256(data)
	soucet := hex.EncodeToString(s[:])
	var srv *httptest.Server
	vratSoucet := soucet
	srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/version.json" {
			fmt.Fprintf(w, `{"verze":"0.4.1","url":"%s/e2studio.exe","sha256":"%s"}`, srv.URL, vratSoucet)
			return
		}
		w.Write(data)
	}))
	defer srv.Close()
	puv, puvK, puvZ := URL, http.DefaultTransport, Zaloha
	defer func() { URL, http.DefaultTransport, Zaloha = puv, puvK, puvZ; nalezeno = nil }()
	Zaloha = ""
	http.DefaultTransport = srv.Client().Transport
	URL = srv.URL + "/version.json"

	if i, err := Zjisti("0.4.1", "test"); err != nil || i != nil {
		t.Fatal("stejná verze se nemá nabízet", i, err)
	}
	i, err := Zjisti("0.4.0", "test")
	if err != nil || i == nil || i.Verze != "0.4.1" {
		t.Fatal(i, err)
	}
	cil := filepath.Join(t.TempDir(), "e2studio.exe.nova")
	if err := Stahni(i, cil, "test"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(cil); string(b) != string(data) {
		t.Fatal("obsah")
	}
	// špatný součet: soubor se nesmí nechat
	i.SHA256 = "0000000000000000000000000000000000000000000000000000000000000000"
	if err := Stahni(i, cil, "test"); err == nil {
		t.Fatal("špatný součet má selhat")
	}
	if _, err := os.Stat(cil); !os.IsNotExist(err) {
		t.Fatal("po chybném součtu má soubor zmizet")
	}
	// nabídka bez https nebo s neplatným součtem se ignoruje
	vratSoucet = "xyz"
	if i, _ := Zjisti("0.4.0", "test"); i != nil {
		t.Fatal("neplatný součet se nemá nabízet")
	}
}

// Mezi zjištěním a kliknutím vyšla další verze: stahniAktualni si nabídku načte znovu a stažení projde.
func TestStahniAktualni(t *testing.T) {
	stary, novy := []byte("verze 1"), []byte("verze 2 – novější")
	sum := func(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }
	data, verze := stary, "0.10.1"
	var srv *httptest.Server
	srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/version.json" {
			fmt.Fprintf(w, `{"verze":"%s","url":"%s/e2studio.exe","sha256":"%s"}`, verze, srv.URL, sum(data))
			return
		}
		w.Write(data)
	}))
	defer srv.Close()
	puv, puvK, puvZ := URL, http.DefaultTransport, Zaloha
	defer func() { URL, http.DefaultTransport, Zaloha = puv, puvK, puvZ; nalezeno = nil }()
	Zaloha = ""
	http.DefaultTransport = srv.Client().Transport
	URL = srv.URL + "/version.json"
	i, err := Zjisti("0.10.0", "test")
	if err != nil || i == nil {
		t.Fatal(i, err)
	}
	data, verze = novy, "0.10.2" // na webu mezitím nová verze
	cil := filepath.Join(t.TempDir(), "e2studio.exe.nova")
	if err := Stahni(i, cil, "test"); err == nil {
		t.Fatal("se starou nabídkou mělo stažení selhat (tak to bylo dřív)")
	}
	if err := stahniAktualni(i, cil, "test"); err != nil {
		t.Fatal("s novým načtením nabídky má projít:", err)
	}
	if b, _ := os.ReadFile(cil); string(b) != string(novy) {
		t.Fatal("stažena špatná verze")
	}
}

// AKT_GITHUB_V1: GitHub neodpovídá nebo nejde stáhnout → nabídka i program z ladan.cz
func TestZaloha(t *testing.T) {
	data := []byte("nový program ze zálohy")
	s := sha256.Sum256(data)
	soucet := hex.EncodeToString(s[:])
	var srv *httptest.Server
	srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/gh/version.json":
			fmt.Fprintf(w, `{"verze":"0.5.0","url":"%s/gh/e2studio.exe","sha256":"%s"}`, srv.URL, soucet)
		case "/ladan/version.json":
			fmt.Fprintf(w, `{"verze":"0.5.0","url":"%s/ladan/e2studio.exe","sha256":"%s"}`, srv.URL, soucet)
		case "/ladan/e2studio.exe":
			w.Write(data)
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	puv, puvK, puvZ := URL, http.DefaultTransport, Zaloha
	defer func() { URL, http.DefaultTransport, Zaloha = puv, puvK, puvZ; nalezeno = nil }()
	http.DefaultTransport = srv.Client().Transport
	// nabídka na GitHubu chybí → ladan.cz
	URL, Zaloha = srv.URL+"/nic/version.json", srv.URL+"/ladan/version.json"
	if i, err := Zjisti("0.4.0", "test"); err != nil || i == nil || !strings.Contains(i.URL, "/ladan/") {
		t.Fatal(i, err)
	}
	// nabídka z GitHubu, ale program tam nejde stáhnout → stáhne se z ladan.cz
	URL = srv.URL + "/gh/version.json"
	i, err := Zjisti("0.4.0", "test")
	if err != nil || i == nil || !strings.Contains(i.URL, "/gh/") {
		t.Fatal(i, err)
	}
	cil := filepath.Join(t.TempDir(), "e2studio.exe.nova")
	if err := stahniAktualni(i, cil, "test"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(cil); string(b) != string(data) {
		t.Fatal("obsah")
	}
}

// AKT_OBE_V1: GitHub ještě dává starou nabídku (mezipaměť), ladan.cz už novou → nabídnout novou
func TestObaZdroje(t *testing.T) {
	soucet := strings.Repeat("a", 64)
	var srv *httptest.Server
	srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/gh/version.json":
			fmt.Fprintf(w, `{"verze":"0.15.28","url":"%s/gh/e.exe","sha256":"%s"}`, srv.URL, soucet)
		case "/ladan/version.json":
			fmt.Fprintf(w, `{"verze":"0.15.29","url":"%s/ladan/e.exe","sha256":"%s"}`, srv.URL, soucet)
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	puv, puvK, puvZ := URL, http.DefaultTransport, Zaloha
	defer func() { URL, http.DefaultTransport, Zaloha = puv, puvK, puvZ; nalezeno = nil }()
	http.DefaultTransport = srv.Client().Transport
	URL, Zaloha = srv.URL+"/gh/version.json", srv.URL+"/ladan/version.json"
	if i, err := Zjisti("0.15.28", "test"); err != nil || i == nil || i.Verze != "0.15.29" || !strings.Contains(i.URL, "/ladan/") {
		t.Fatal(i, err)
	}
	if i, err := Zjisti("0.15.29", "test"); err != nil || i != nil {
		t.Fatal("stejná verze", i, err)
	}
	URL, Zaloha = srv.URL+"/nic/version.json", srv.URL+"/nic2/version.json"
	if _, err := Zjisti("0.15.28", "test"); err == nil {
		t.Fatal("obě nejdou – má být chyba")
	}
}
