package editor

import "testing"

func ps(soubor, text string) prehledS {
	n, p := prehledPolozky(text, map[string]string{"1_2_3_4|1": "ČT1", "5_2_3_4|1": "Nova", "9_2_3_4|1": "Prima"})
	return prehledS{Soubor: soubor, Nazev: n, Text: text, Pol: p}
}

func TestPorovnej(t *testing.T) {
	ct, nova, prima := "#SERVICE 1:0:1:1:2:3:4:0:0:0:\n", "#SERVICE 1:0:1:5:2:3:4:0:0:0:\n", "#SERVICE 1:0:1:9:2:3:4:0:0:0:\n"
	a := []prehledS{
		ps("userbouquet.cz.tv", "#NAME CZ\n"+ct+nova),
		ps("userbouquet.a.tv", "#NAME Oblíbené\n"+ct+prima),
		ps("userbouquet.jen.tv", "#NAME Jen tady\n"+ct),
		ps("userbouquet.por.tv", "#NAME Pořadí\n"+ct+nova+"#DESCRIPTION NOVA HD\n"),
	}
	b := []prehledS{
		ps("userbouquet.cz.tv", "#NAME CZ\r\n"+ct+nova),
		ps("userbouquet.b.tv", "#NAME oblíbené\n"+ct+nova),
		ps("userbouquet.por.tv", "#NAME Pořadí\n"+nova+ct),
		ps("userbouquet.tam.tv", "#NAME Jen tam\n"+prima),
	}
	r := porovnej(a, b)
	if len(r) != 5 {
		t.Fatalf("%d párů: %+v", len(r), r)
	}
	if r[0].Stav != "stejny" {
		t.Errorf("CZ: %+v", r[0])
	}
	if x := r[1]; x.Stav != "lisi" || x.SouborB != "userbouquet.b.tv" || len(x.NavicA) != 1 || x.NavicA[0] != "Prima" || len(x.NavicB) != 1 || x.NavicB[0] != "Nova" || !x.Nazev2 {
		t.Errorf("Oblíbené: %+v", x)
	}
	if r[2].Stav != "jenA" {
		t.Errorf("Jen tady: %+v", r[2])
	}
	if x := r[3]; x.Stav != "lisi" || !x.Poradi || x.Nazvy != 1 || len(x.NavicA)+len(x.NavicB) != 0 {
		t.Errorf("Pořadí: %+v", x)
	}
	if r[4].Stav != "jenB" || r[4].PocetB != 1 {
		t.Errorf("Jen tam: %+v", r[4])
	}
}
