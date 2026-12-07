package image

import (
	"archive/zip"
	"os"
	"testing"

	"satelit-nastroj/box"
	"satelit-nastroj/prubeh"
)

// SAT_TEST_IP=… SAT_KLIC=… SAT_PRIMO_ZIP=<zip v počítači> SAT_PRIMO_SLOT=2 [SAT_PRIMO_OSTRE=1] go test -run ZivyPrimo ./image
func TestZivyPrimo(t *testing.T) {
	cesta := os.Getenv("SAT_PRIMO_ZIP")
	if os.Getenv("SAT_TEST_IP") == "" || cesta == "" {
		t.Skip("bez SAT_TEST_IP/SAT_PRIMO_ZIP")
	}
	if err := box.Pripoj(os.Getenv("SAT_TEST_IP"), os.Getenv("SAT_TEST_HESLO")); err != nil {
		t.Fatal(err)
	}
	z, err := zip.OpenReader(cesta)
	if err != nil {
		t.Fatal(err)
	}
	var pol []Soubor
	for _, f := range z.File {
		pol = append(pol, Soubor{Jmeno: f.Name, Vel: int64(f.UncompressedSize64)})
	}
	z.Close()
	ro, err := rozeber(pol)
	if err != nil {
		t.Fatal(err)
	}
	ro.Zdroj, ro.Zip, ro.Nazev = "pc", cesta, "test.zip"
	pr, _ := InfoPrijimace()
	slot := mustAtoi(os.Getenv("SAT_PRIMO_SLOT"))
	if !muzePrimo(ro, pr, slot) {
		t.Fatal("muzePrimo = false")
	}
	p := &prubeh.Prubeh{}
	err = flashPrimo(ro, Volby{Slot: slot, Nanecisto: os.Getenv("SAT_PRIMO_OSTRE") == ""}, p)
	for _, r := range p.Log() {
		t.Log(r)
	}
	if err != nil {
		t.Fatal(err)
	}
	// běžící slot nesmí jít
	for _, s := range pr.Sloty {
		if s.Aktualni {
			if e := flashPrimo(ro, Volby{Slot: s.Cislo, Nanecisto: true}, &prubeh.Prubeh{}); e == nil {
				t.Fatal("běžící slot prošel!")
			} else {
				t.Log("běžící slot odmítnut:", e)
			}
		}
	}
	pr, _ = InfoPrijimace()
	t.Logf("sloty po: %+v", pr.Sloty)
}
