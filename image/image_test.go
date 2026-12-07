package image

import "testing"

func TestRozborAModel(t *testing.T) {
	pol := []Soubor{{"gigablue/ue4k/bolt_20181120.bin", 1}, {"gigablue/ue4k/imageversion", 23}, {"gigablue/ue4k/kernel.bin", 4832688},
		{"gigablue/ue4k/rescue.bin", 5}, {"gigablue/ue4k/rootfs.tar.bz2", 121125449}, {"gigablue/ue4k/splash.bin", 6}}
	r, err := rozeber(pol)
	if err != nil || r.Slozka != "gigablue/ue4k" || r.Kernel != "kernel.bin" || r.Rootfs != "rootfs.tar.bz2" || r.Velikost != 4832688+121125449 || len(r.soubory) != 3 {
		t.Fatalf("%+v %v", r, err)
	}
	gb := &Prijimac{Model: "gbue4k", Znacka: "gigablue"}
	r.Nazev = "openatv-7.5.1-gbue4k-20250914_usb.zip"
	if ok, _ := modelSedi(r, gb); !ok {
		t.Fatal("podle názvu")
	}
	r.Nazev = "zaloha.zip"
	if ok, _ := modelSedi(r, gb); !ok {
		t.Fatal("podle složky gigablue/ue4k")
	}
	if ok, _ := modelSedi(r, &Prijimac{Model: "gbquad4k", Znacka: "gigablue"}); ok {
		t.Fatal("jiný model nesmí projít")
	}
	r.Nazev = "openatv-7.5.1-gbue4kplus-20250914_usb.zip"
	r.Slozka = "gigablue/ue4kplus"
	if ok, _ := modelSedi(r, gb); ok {
		t.Fatal("ue4kplus není ue4k")
	}
	if _, err := rozeber([]Soubor{{"a/readme.txt", 1}}); err == nil {
		t.Fatal("ZIP bez image")
	}
	// multiboot zip zgemma: více souborů ve stejné složce
	r, err = rozeber([]Soubor{{"h7/kernel.bin", 1}, {"h7/rootfs.tar.bz2", 2}, {"h7/imageversion", 1}})
	if err != nil || r.Slozka != "h7" {
		t.Fatal(r, err)
	}
}
