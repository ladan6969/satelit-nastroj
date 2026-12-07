package balicky

import (
	"os"
	"strings"
	"testing"

	"satelit-nastroj/box"
)

// SAT_TEST_IP=… go test -run ZivyPrevod ./balicky – jen čte oscam.server v přijímači a připojí k němu (nic neukládá)
func TestZivyPrevod(t *testing.T) {
	ip := os.Getenv("SAT_TEST_IP")
	if ip == "" {
		t.Skip("bez SAT_TEST_IP")
	}
	if err := box.Pripoj(ip, os.Getenv("SAT_TEST_HESLO")); err != nil {
		t.Fatal(err)
	}
	s, err := Konfigurace()
	if err != nil || len(s) == 0 {
		t.Fatal(err, s)
	}
	cil := s[0].Cesta + "/oscam.server"
	puv, _ := CtiKonf(cil)
	v, err := Preved(PrevodDotaz{Text: "C: test.example.com 12000 a b\nN: test2.example.com 15000 c d 01 02 03 04 05 06 07 08 09 10 11 12 13 14\n", Do: "oscam.server", Cil: cil})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%s existuje=%v nove=%d varovani=%v, readerů v přijímači %d", cil, v.Existuje, v.Nove, v.Varovani, strings.Count(puv, "[reader]"))
	if v.Existuje && !strings.HasPrefix(v.Text, strings.TrimRight(puv, "\n\r \t")) || v.Nove != 2 {
		t.Fatal("původní obsah se neponechal")
	}
	t.Log(v.Text[len(strings.TrimRight(puv, "\n\r \t")):])
}

// kontrola portů u uživatelů – jen čte oscam.conf a netstat
func TestZivyPrevodPorty(t *testing.T) {
	ip := os.Getenv("SAT_TEST_IP")
	if ip == "" {
		t.Skip("bez SAT_TEST_IP")
	}
	if err := box.Pripoj(ip, os.Getenv("SAT_TEST_HESLO")); err != nil {
		t.Fatal(err)
	}
	s, _ := Konfigurace()
	for _, txt := range []string{"F: kamarad tajne 2\n", "SERVER LISTEN PORT : 15000\nF: kamarad tajne 2\n"} {
		v, err := Preved(PrevodDotaz{Text: txt, Do: "oscam.user", Slozka: s[0].Cesta})
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("%q → %v", txt, v.Varovani)
	}
	v, _ := Preved(PrevodDotaz{Text: "F: kamarad tajne 2\n", Do: "ncam.user", Slozka: "/etc"})
	t.Logf("ncam do /etc → %v", v.Varovani)
}
