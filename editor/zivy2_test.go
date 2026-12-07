package editor

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"strings"
	"testing"

	"satelit-nastroj/box"
)

// SAT_TEST_IP=… SAT_KLIC=… SAT_ETC=/tmp/e2test go test -run ZivyNastroje ./editor
func TestZivyNastroje(t *testing.T) {
	if os.Getenv("SAT_TEST_IP") == "" || os.Getenv("SAT_ETC") == "" {
		t.Skip("bez SAT_TEST_IP/SAT_ETC")
	}
	if err := box.Pripoj(os.Getenv("SAT_TEST_IP"), os.Getenv("SAT_TEST_HESLO")); err != nil {
		t.Fatal(err)
	}
	k, err := edKontrola("tv")
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("kontrola: %+v", k)
	pr, _ := edPrehledy("tv")
	if len(pr) < 2 {
		t.Skip("málo přehledů")
	}
	d, err := edPrehled(pr[0].Soubor)
	if err != nil {
		t.Fatal(err)
	}
	pol := d["polozky"].([]Polozka)
	var kanal *Polozka
	for i := range pol {
		if pol[i].Druh == "kanal" && !pol[i].Chybi {
			kanal = &pol[i]
			break
		}
	}
	t.Logf("první kanál: %+v", *kanal)
	d1, _ := edPrehled(pr[1].Soubor)
	ma := map[string]bool{}
	for _, x := range d1["polozky"].([]Polozka) {
		ma[klicRef(x.Ref)] = true
	}
	for i := range pol {
		if pol[i].Druh == "kanal" && !ma[klicRef(pol[i].Ref)] {
			kanal = &pol[i]
			break
		}
	}
	pred := len(d1["polozky"].([]Polozka))
	txt, err := edKopiruj(pr[1].Soubor, []Polozka{*kanal, *kanal})
	d1, _ = edPrehled(pr[1].Soubor)
	if po := len(d1["polozky"].([]Polozka)); po != pred+1 {
		t.Fatalf("čekám o 1 položku víc (dvakrát stejný kanál = 1), %d → %d", pred, po)
	}
	t.Log(txt, err)
	txt2, _ := edKopiruj(pr[1].Soubor, []Polozka{*kanal})
	if !strings.Contains(txt2, "už v přehledu") {
		t.Fatal("druhé kopírování mělo nic nepřidat:", txt2)
	}
	img := image.NewNRGBA(image.Rect(0, 0, 400, 100))
	for x := 0; x < 400; x++ {
		for y := 0; y < 100; y++ {
			img.Set(x, y, color.NRGBA{200, 30, 30, 255})
		}
	}
	var b bytes.Buffer
	png.Encode(&b, img)
	puv, _ := CtiPicon(kanal.Ref)
	if txt, err = UlozPicon(kanal.Ref, b.Bytes()); err != nil {
		t.Fatal(err)
	}
	t.Log(txt)
	p, err := CtiPicon(kanal.Ref)
	if err != nil {
		t.Fatal(err)
	}
	c, _ := png.DecodeConfig(bytes.NewReader(p))
	t.Logf("picon %dx%d", c.Width, c.Height)
	d, _ = edPrehled(pr[0].Soubor)
	for _, x := range d["polozky"].([]Polozka) {
		if x.Ref == kanal.Ref && !x.Vlast {
			t.Fatal("chybí příznak vlastního piconu")
		}
	}
	if txt, err = SmazPicon(kanal.Ref); err != nil {
		t.Fatal(err)
	}
	t.Log(txt)
	if po, _ := CtiPicon(kanal.Ref); !bytes.Equal(po, puv) {
		t.Fatal("po odebrání se nevrátil původní picon")
	}
}
