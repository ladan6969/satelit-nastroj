package image

import (
	"os"
	"strings"
	"testing"
	"time"

	"satelit-nastroj/box"
)

// SAT_TEST_IP=… SAT_TEST_HESLO=… SAT_ONLINE=1 go test -run ZivyOnline ./image – stažení na flashku + flash nanečisto, 2×
func TestZivyOnline(t *testing.T) {
	if os.Getenv("SAT_TEST_IP") == "" || os.Getenv("SAT_ONLINE") == "" {
		t.Skip()
	}
	if err := box.Pripoj(os.Getenv("SAT_TEST_IP"), os.Getenv("SAT_TEST_HESLO")); err != nil {
		t.Fatal(err)
	}
	pr, _ := InfoPrijimace()
	if _, err := SeznamDistribuci(pr.Model); err != nil {
		t.Fatal(err)
	}
	v, err := SeznamImage("openATV")
	if err != nil || len(v) == 0 {
		t.Fatal(err)
	}
	f := v[0].Soubory[0]
	t.Logf("image %s (%d MB)", f.Nazev, f.Vel>>20)
	for kolo := 1; kolo <= 2; kolo++ {
		t0 := time.Now()
		if err := FlashOnline(f.Odkaz, Volby{Nanecisto: true}); err != nil {
			t.Fatal(err)
		}
		for Uloha.Stav()["bezi"].(bool) {
			time.Sleep(2 * time.Second)
		}
		st := Uloha.Stav()
		log := st["log"].([]string)
		var dul []string
		for _, r := range log {
			if strings.Contains(r, "ZIP") || strings.Contains(r, "Staženo") || strings.Contains(r, "nestahuji") || strings.Contains(r, "Nanečisto") {
				dul = append(dul, r)
			}
		}
		t.Logf("kolo %d (%.0f s), chyba %q: %v", kolo, time.Since(t0).Seconds(), st["chyba"], dul)
	}
}
