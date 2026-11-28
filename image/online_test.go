package image

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestOnlineSeznam(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/fi/gbue4k.json":
			fmt.Fprintf(w, `[["OpenPLi","%s/pli/gbue4k"],["spatny","ftp://x"]]`, srv.URL)
		case "/atv/gbue4k":
			fmt.Fprint(w, `{"7.4 EOL":{"a.zip":{"link":"https://x/openatv-7.4-gbue4k-1_usb.zip","name":"openatv-7.4-gbue4k-1_usb.zip","size":100,"date":10}},
			"8.0 release":{"b.zip":{"link":"https://x/openatv-8.0-gbue4k-1_usb.zip","name":"openatv-8.0-gbue4k-1_usb.zip","size":"200","date":20},
			               "c.zip":{"link":"https://x/openatv-8.0-gbue4k-2_usb.zip","name":"openatv-8.0-gbue4k-2_usb.zip","size":201,"date":30},
			               "zly":{"link":"javascript:alert(1)","name":"x"}},
			"8.1 BETA":{"d.zip":{"link":"https://x/d_usb.zip","name":"d_usb.zip","size":1,"date":40}}}`)
		case "/pli/gbue4k":
			fmt.Fprint(w, `{"OpenPLi 9.2":{"p.zip":{"link":"https://x/openpli-9.2-gbue4k_usb.zip","name":"openpli-9.2-gbue4k_usb.zip","size":5,"date":1}}}`)
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	pa, pf := OpenATVJSON, FlashImageURL
	defer func() { OpenATVJSON, FlashImageURL = pa, pf }()
	OpenATVJSON, FlashImageURL = srv.URL+"/atv/", srv.URL+"/fi/"

	d, err := SeznamDistribuci("gbue4k")
	if err != nil || len(d) != 2 || d[0] != "openATV" || d[1] != "OpenPLi" {
		t.Fatal(d, err)
	}
	v, err := SeznamImage("openATV")
	if err != nil || len(v) != 3 {
		t.Fatal(v, err)
	}
	if v[0].Verze != "8.0 release" || v[1].Verze != "8.1 BETA" || v[2].Verze != "7.4 EOL" {
		t.Fatalf("pořadí verzí: %s, %s, %s", v[0].Verze, v[1].Verze, v[2].Verze)
	}
	if len(v[0].Soubory) != 2 || v[0].Soubory[0].Datum != 30 || v[0].Soubory[1].Vel != 200 {
		t.Fatalf("%+v", v[0].Soubory)
	}
	if _, ok := povolene["javascript:alert(1)"]; ok {
		t.Fatal("podvržený odkaz nesmí projít")
	}
	if p, _ := SeznamImage("OpenPLi"); len(p) != 1 {
		t.Fatal("OpenPLi", p)
	}
	if err := FlashOnline("https://jinde/x_usb.zip", Volby{}); err == nil {
		t.Fatal("odkaz mimo seznam se nesmí stáhnout")
	}
	if _, err := SeznamDistribuci("../x"); err == nil {
		t.Fatal("neplatný model")
	}
}
