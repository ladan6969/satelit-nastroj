package box

import (
	"os"
	"testing"
)

// NAJDI_NAZEV_V1: hledání přijímačů v místní síti (pustit v domácí síti: SAT_NAJDI=1)
func TestZivyNajdi(t *testing.T) {
	if os.Getenv("SAT_NAJDI") == "" {
		t.Skip()
	}
	for _, n := range Najdi() {
		t.Logf("%s  %q  (mDNS %q)", n.IP, n.Nazev, mdnsJmeno(n.IP))
	}
}

// NAJDI_NAZEV_V1: zapamatování názvu po připojení (SAT_TEST_IP; XDG_CONFIG_HOME do dočasné složky)
func TestZivyZapamatuj(t *testing.T) {
	ip := os.Getenv("SAT_TEST_IP")
	if ip == "" {
		t.Skip()
	}
	if err := Pripoj(ip, os.Getenv("SAT_TEST_HESLO")); err != nil {
		t.Fatal(err)
	}
	ZapamatujNazev(ip)
	b, _ := os.ReadFile(znamiCesta())
	t.Logf("%s\npodle IP: %q, podle jména jinde: %q", b, znamyNazev(ip, ""), znamyNazev("10.0.0.99", "gbue4k"))
}
