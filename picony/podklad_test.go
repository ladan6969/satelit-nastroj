package picony

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func pngZ(img image.Image) []byte {
	var b bytes.Buffer
	png.Encode(&b, img)
	return b.Bytes()
}

func bod(t *testing.T, data []byte, x, y int) color.RGBA {
	t.Helper()
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	r, g, b, a := img.At(x, y).RGBA()
	return color.RGBA{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8), uint8(a >> 8)}
}

func TestNaBilou(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 10, 6)) // průhledné, uprostřed tmavý bod, vedle poloprůhledný
	src.Set(5, 3, color.NRGBA{20, 20, 20, 255})
	src.Set(6, 3, color.NRGBA{0, 0, 0, 128})
	out, err := naBilou(pngZ(src))
	if err != nil {
		t.Fatal(err)
	}
	if c := bod(t, out, 0, 0); c != (color.RGBA{255, 255, 255, 255}) {
		t.Fatalf("roh má být bílý, je %v", c)
	}
	if c := bod(t, out, 5, 3); c != (color.RGBA{20, 20, 20, 255}) {
		t.Fatalf("logo se nesmí změnit, je %v", c)
	}
	if c := bod(t, out, 6, 3); c.A != 255 || c.R < 120 || c.R > 135 {
		t.Fatalf("poloprůhledné má být šedé na bílé, je %v", c)
	}
	if neni := []byte("ne-png"); string(must(naBilou(neni))) != "ne-png" {
		t.Fatal("soubor, který není PNG, se nemá měnit")
	}
}

func must(b []byte, _ error) []byte { return b }

func TestPodlozJenBila(t *testing.T) {
	src := pngZ(image.NewNRGBA(image.Rect(0, 0, 4, 4)))
	if o, _ := podloz("dark.on.transparent", "a.png", src); !bytes.Equal(o, src) {
		t.Fatal("průhledný styl se nemá podkládat")
	}
	if o, _ := podloz(stylBila, "a.txt", src); !bytes.Equal(o, src) {
		t.Fatal("jen PNG")
	}
	if o, _ := podloz(stylBila, "a.png", src); bod(t, o, 1, 1) != (color.RGBA{255, 255, 255, 255}) {
		t.Fatal("bílý styl má podložit")
	}
}

func TestNabidkaBila(t *testing.T) {
	sty := map[string]bool{"dark.on.transparent": true, "light.on.transparent": true}
	v := map[string]map[string]bool{"220x132-190x102": {"dark.on.transparent": true, "light.on.transparent": true},
		"400x170-360x154": {"light.on.transparent": true}}
	pridejBilou(sty, v)
	if !sty[stylBila] || !v["220x132-190x102"][stylBila] || v["400x170-360x154"][stylBila] {
		t.Fatalf("bílá jen u velikostí s tmavými logy: %v %v", sty, v)
	}
	if zdrojStylu(stylBila) != "dark.on.transparent" || zdrojStylu("light.on.transparent") != "light.on.transparent" {
		t.Fatal("zdroj stylu")
	}
}

func TestBilaVestavenaLogaANazev(t *testing.T) {
	o := logaKDoplneni(Volby{Rozliseni: "220x132-190x102", Styl: stylBila}, nil, nil)
	if len(o) == 0 {
		t.Fatal("vestavěná loga pro bílý styl chybí")
	}
	for jm, b := range o {
		if c := bod(t, b, 0, 0); c != (color.RGBA{255, 255, 255, 255}) {
			t.Fatalf("%s: roh má být bílý, je %v", jm, c)
		}
	}
	b, err := vykresliNazev("Nový kanál", "220x132-190x102", stylBila)
	if err != nil {
		t.Fatal(err)
	}
	if c := bod(t, b, 0, 0); c != (color.RGBA{255, 255, 255, 255}) {
		t.Fatalf("picon s názvem: roh má být bílý, je %v", c)
	}
	if c := bod(t, b, 0, 0); c.A != 255 {
		t.Fatal("neprůhledný")
	}
}
