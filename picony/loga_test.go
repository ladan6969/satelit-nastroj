package picony

import (
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

const (
	classics = "1_0_1_1F53_CA1_3_EB0000_0_0_0.png"
	crime    = "1_0_1_52B3_C99_3_EB0000_0_0_0.png"
	drama    = "1_0_1_3CFA_C95_3_EB0000_0_0_0.png"
)

func TestLogaKDoplneni(t *testing.T) {
	v := Volby{Rozliseni: "220x132-190x102", Styl: "light.on.transparent"}
	if o := logaKDoplneni(v, nil, nil); len(o[classics]) == 0 || len(o[crime]) == 0 || len(o[drama]) == 0 {
		t.Fatalf("mají se doplnit všechna tři loga, je jich %d", len(o))
	}
	if o := logaKDoplneni(v, map[string]bool{classics: true}, nil); len(o) != 2 || o[crime] == nil || o[classics] != nil {
		t.Fatalf("logo z balíku se nemá přepsat: %d", len(o))
	}
	if o := logaKDoplneni(v, nil, map[string]bool{"52B3_C99_3_EB0000": true}); len(o) != 1 || o[crime] == nil {
		t.Fatalf("„jen moje přehledy“ mají přidat jen kanál v přehledu: %d", len(o))
	}
	if o := logaKDoplneni(Volby{Rozliseni: "400x170-360x154", Styl: "dark.on.reflection"}, nil, nil); len(o) != 0 {
		t.Fatalf("velikost bez vestavěných log: %d", len(o))
	}
	a := logaKDoplneni(Volby{Rozliseni: "100x60-86x46", Styl: "dark.on.reflection"}, nil, nil)
	b := logaKDoplneni(Volby{Rozliseni: "100x60-86x46", Styl: "dark.on.transparent"}, nil, nil)
	if len(a) != 3 || len(b) != 3 || string(a[crime]) == string(b[crime]) {
		t.Fatal("styl s odrazem a průhledný mají být různé soubory")
	}
}

func TestPotrebaKB(t *testing.T) {
	ipk := os.Getenv("SAT_IPK")
	if ipk == "" {
		t.Skip("SAT_IPK není nastaveno")
	}
	a, err := potrebaKB(ipk, false)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := potrebaKB(ipk, true)
	if a <= 0 || b <= a {
		t.Fatalf("po rozbalení odkazů má být víc místa: %d, %d", a, b)
	}
	t.Logf("balík %d MB, rozbalený %d MB", a/1024, b/1024)
}

func TestHostovane(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"vydani":"2026-11-09","assets":[{"name":"enigma2-plugin-picons-srp-full.70x53-62x45.light.on.transparent_2026-11-09--00-41-44_all.ipk","browser_download_url":"https://x/a.ipk","size":5}]}`))
	}))
	defer s.Close()
	puvodni := hostovaneURL
	defer func() { hostovaneURL = puvodni }()
	hostovaneURL = s.URL
	puvID, puvSk := klicID, klicSkryty
	defer func() { klicID, klicSkryty = puvID, puvSk }()
	klicID, klicSkryty = "", ""
	if _, as := hostovane(); as != nil {
		t.Fatal("bez klíče se velikosti z ladan.cz nemají nabízet")
	}
	klicID, klicSkryty = "1", "00112233445566778899aabbccddeeff"
	tag, as := hostovane()
	if len(as) == 1 && !as[0].hostovany {
		t.Fatal("balík z ladan.cz musí mít příznak hostovaný")
	}
	if tag != "2026-11-09" || len(as) != 1 {
		t.Fatalf("%q %d", tag, len(as))
	}
	if m := reAsset.FindStringSubmatch(as[0].Name); m == nil || m[1] != "70x53-62x45" || m[2] != "light.on.transparent" {
		t.Fatalf("název balíku neodpovídá: %v", m)
	}
	hostovaneURL = "http://127.0.0.1:1/nic"
	if _, as := hostovane(); as != nil {
		t.Fatal("výpadek ladan.cz má vrátit prázdnou nabídku")
	}
}
