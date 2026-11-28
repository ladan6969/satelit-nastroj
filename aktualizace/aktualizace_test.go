package aktualizace

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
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
	puv, puvK := URL, http.DefaultTransport
	defer func() { URL, http.DefaultTransport = puv, puvK; nalezeno = nil }()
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
