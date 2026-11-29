package picony

import (
	"os"
	"testing"

	"satelit-nastroj/box"
)

// SAT_TEST_IP=… SAT_TEST_HESLO=… SAT_TEST_PICON=<složka> go test -run Zivy ./picony – dočasný záznam o starém vydání
func TestZivyKontrola(t *testing.T) {
	ip, dir := os.Getenv("SAT_TEST_IP"), os.Getenv("SAT_TEST_PICON")
	if ip == "" || dir == "" {
		t.Skip("bez SAT_TEST_IP/SAT_TEST_PICON")
	}
	if err := box.Pripoj(ip, os.Getenv("SAT_TEST_HESLO")); err != nil {
		t.Fatal(err)
	}
	defer box.Prikaz("rm -f " + dir + "/" + stavPiconu)
	zapisStav(Volby{Rozliseni: "220x132-190x102", Styl: "light.on.transparent", Rozsah: "moje", Dir: dir}, "enigma2-plugin-picons-srp-full.220x132-190x102.light.on.transparent_2025-01-01--00-00-00_all.ipk")
	k, err := Kontrola()
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%+v", k)
	if len(k) != 1 || k[0].Nove == "" || k[0].Puvodni != "2025-01-01" {
		t.Fatal("čekám upozornění na novější vydání")
	}
}
