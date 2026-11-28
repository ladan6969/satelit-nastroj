package picony

// Bílé pozadí (10. 11. 2026, uživatel: „chybí bílé pozadí – tzn. že rámeček loga je bílý“). Vydání picons/picons ho
// nemá (jen průhledné a s odleskem), proto ho program skládá sám: tmavá loga na průhledném pozadí se při nahrání
// do přijímače podloží bílým obdélníkem (celá plocha piconu). Stejně i vestavěná loga CANAL+ a picony s názvem.

import (
	"bytes"
	"image"
	"image/draw"
	"image/png"
	"strings"
)

const stylBila = "dark.on.white"
const stylBilaZdroj = "dark.on.transparent"

// zdrojStylu: který balík se pro zvolený styl stahuje
func zdrojStylu(styl string) string {
	if styl == stylBila {
		return stylBilaZdroj
	}
	return styl
}

func bilyPodklad(styl string) bool { return styl == stylBila }

// pridejBilou doplní do nabídky bílé pozadí u každé velikosti, která má tmavá loga na průhledném pozadí
func pridejBilou(sty map[string]bool, var_ map[string]map[string]bool) {
	for _, s := range var_ {
		if s[stylBilaZdroj] {
			s[stylBila] = true
			sty[stylBila] = true
		}
	}
}

// naBilou: PNG podložené bílou (výsledek neprůhledný). Soubor, který není PNG, vrátí beze změny.
func naBilou(data []byte) ([]byte, error) {
	src, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return data, nil
	}
	b := src.Bounds()
	dst := image.NewRGBA(b)
	draw.Draw(dst, b, image.White, image.Point{}, draw.Src)
	draw.Draw(dst, b, src, b.Min, draw.Over)
	var buf bytes.Buffer
	if err := (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(&buf, dst); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// podloz: pro styl s bílým pozadím podloží PNG (podle jména souboru), jinak vrátí data beze změny
func podloz(styl, jm string, data []byte) ([]byte, error) {
	if !bilyPodklad(styl) || !strings.HasSuffix(jm, ".png") {
		return data, nil
	}
	return naBilou(data)
}
