package image

import (
	"archive/zip"
	"os"
	"testing"

	"satelit-nastroj/box"
	"satelit-nastroj/prubeh"
)

// SAT_TEST_IP=… SAT_KLIC=… SAT_ZALOHA_PC=1 HOME=<dočasná> go test -run ZivyZalohaPC ./image – záloha do počítače + flash nanečisto
func TestZivyZalohaPC(t *testing.T) {
	if os.Getenv("SAT_TEST_IP") == "" || os.Getenv("SAT_ZALOHA_PC") == "" {
		t.Skip("bez SAT_TEST_IP/SAT_ZALOHA_PC")
	}
	if err := box.Pripoj(os.Getenv("SAT_TEST_IP"), os.Getenv("SAT_TEST_HESLO")); err != nil {
		t.Fatal(err)
	}
	p := &prubeh.Prubeh{}
	pr, _ := InfoPrijimace()
	slot := 0
	for _, s := range pr.Sloty {
		if s.Aktualni {
			slot = s.Cislo
		}
	}
	if err := zaloha(slot, true, p); err != nil {
		t.Fatal(err, p.Log())
	}
	for _, r := range p.Log() {
		t.Log(r)
	}
	zipCesta, _ := PCZaloha()
	defer SmazPCZalohu()
	z, err := zip.OpenReader(zipCesta)
	if err != nil {
		t.Fatal(err)
	}
	var pol []Soubor
	for _, f := range z.File {
		t.Logf("v ZIPu: %s %d B", f.Name, f.UncompressedSize64)
		pol = append(pol, Soubor{Jmeno: f.Name, Vel: int64(f.UncompressedSize64)})
	}
	z.Close()
	ro, err := rozeber(pol)
	if err != nil {
		t.Fatal(err)
	}
	ro.Zdroj, ro.Zip, ro.Nazev = "pc", zipCesta, "zaloha.zip"
	if _, err := dokonci(ro); err != nil {
		t.Fatal(err)
	}
	t.Logf("rozbor: %s, model sedí %v", ro.ModelText, ro.ModelSedi)
	if os.Getenv("SAT_NANECISTO_SLOT") != "" {
		p2 := &prubeh.Prubeh{}
		if err := flash(ro, Volby{Slot: 2, Nanecisto: true}, p2); err != nil {
			t.Fatal(err, p2.Log())
		}
		for _, r := range p2.Log() {
			t.Log("flash: ", r)
		}
	}
}
