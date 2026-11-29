package presun

import (
	"os"
	"testing"

	"satelit-nastroj/box"
)

// SAT_TEST_IP=… SAT_KLIC=… go test -run Zivy ./presun – jen výpis nabídky (nic nepřesouvá)
func TestZivyStav(t *testing.T) {
	if os.Getenv("SAT_TEST_IP") == "" {
		t.Skip("bez SAT_TEST_IP")
	}
	if err := box.Pripoj(os.Getenv("SAT_TEST_IP"), os.Getenv("SAT_TEST_HESLO")); err != nil {
		t.Fatal(err)
	}
	s, err := Zjisti()
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("flash %d/%d MB, disky %+v", s.ObsazKB/1024, s.FlashKB/1024, s.Disky)
	for _, p := range s.Polozky {
		if p.Nazev == "MyMetrixLite" || p.Nazev == "AutoTimer" || p.Nazev == "OpenWebif" {
			t.Fatal("nabízí se plugin, který používá systém/skin:", p.Nazev)
		}
		t.Logf("%-20s %-7s %6d MB %s", p.Nazev, p.Druh, p.KB/1024, p.Kam)
	}
}
