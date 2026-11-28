package main

import (
	"os"
	"strings"
	"testing"
)

func TestKanalyALamedb(t *testing.T) {
	bq := "#NAME Test\n#SERVICE 1:0:19:334C:C93:3:EB0000:0:0:0:\n#SERVICE 1:0:1:AB:1:1:C00000:0:0:0:\n#DESCRIPTION Můj Kanál HD\n#SERVICE 1:64:0:0:0:0:0:0:0:0:\n"
	k := kanalyPrehledu(bq)
	if len(k) != 2 || k[0].klic != "334C_C93_3_EB0000" || k[1].nazev != "Můj Kanál HD" {
		t.Fatalf("%+v", k)
	}
	ld := "eDVB services /4/\ntransponders\n00eb0000:0c93:0003\n\ts 1:2\n/\nend\nservices\n0000334c:00eb0000:0c93:0003:25:0\nCANAL+ Testovací\np:CANAL+,c:0000\nend\n"
	n := nazvyLamedb(ld)
	if n["334C_C93_3_EB0000"] != "CANAL+ Testovací" {
		t.Fatalf("%v", n)
	}
}

func TestPlanNazvu(t *testing.T) {
	kan := []kanal{{klic: "A_1_1_C00000"}, {klic: "B_1_1_C00000"}, {klic: "C_1_1_C00000"}, {klic: "D_1_1_C00000"}, {klic: "E_1_1_C00000"}, {klic: "F_1_1_C00000"}}
	nazvy := map[string]string{"A_1_1_C00000": "Bez loga", "B_1_1_C00000": "Má SRP", "C_1_1_C00000": "Nova TV", "D_1_1_C00000": "Z minula", "E_1_1_C00000": "Vyšel v balíku", "F_1_1_C00000": ""}
	ls := "1_0_19_B_1_1_C00000_0_0_0.png\nnovatv.png\n1_0_1_D_1_1_C00000_0_0_0.png\n1_0_1_E_1_1_C00000_0_0_0.png\n"
	vyr, sez := planNazvu(kan, nazvy, ls, map[string]bool{"D_1_1_C00000": true, "E_1_1_C00000": true}, map[string]bool{"E_1_1_C00000": true}, nil)
	var v []string
	for _, x := range vyr {
		v = append(v, x.klic)
	}
	if strings.Join(v, ",") != "A_1_1_C00000,D_1_1_C00000" || strings.Join(sez, ",") != "A_1_1_C00000,D_1_1_C00000" {
		t.Fatalf("vyrobit %v seznam %v", v, sez)
	}
}

func TestVykresli(t *testing.T) {
	d := os.Getenv("PICON_NAHLED")
	for _, c := range [][3]string{{"CANAL+ Sport 2 HD", "220x132-190x102", "light.on.transparent"}, {"ČT :D / ČT art", "100x60-99x46", "dark.on.transparent"},
		{"Prima KRIMI", "400x240-370x210", "light.on.transparent"}, {"Discovery Science Česko a Slovensko", "220x132-190x102", "light.on.transparent"}} {
		b, err := vykresliNazev(c[0], c[1], c[2])
		if err != nil || len(b) < 100 {
			t.Fatal(c, err)
		}
		if d != "" {
			os.WriteFile(d+"/"+snp(c[0])+"-"+strings.SplitN(c[1], "-", 2)[0]+".png", b, 0o644)
		}
	}
	if snp("ČT :D / ČT art") != "ctdctart" || snp("CANAL+ Sport") != "canalplussport" {
		t.Fatal(snp("ČT :D / ČT art"), snp("CANAL+ Sport"))
	}
}

// CANAL+ se starým identifikátorem: Drama má v přijímači picon Comedy Central (typ 19 i 1), balík pro něj nic nemá
func TestCanalStaryPicon(t *testing.T) {
	bq := "#SERVICE 1:0:19:3CFA:C95:3:EB0000:0:0:0:\n#SERVICE 1:0:19:13B8:C95:3:EB0000:0:0:0:\n#SERVICE 1:0:19:4E95:C9C:3:EB0000:0:0:0:\n" +
		"#SERVICE 1:0:19:3736:C8E:3:EB0000:0:0:0:\n#SERVICE 1:0:19:AAAA:C95:3:EB0000:0:0:0:\n"
	ld := "eDVB services /4/\nservices\n00003cfa:00eb0000:0c95:0003:22:0\nComedy Central Hungary\np:x\n00003cfa:00eb0000:0c95:0003:25:0\nCANAL+ Drama\np:x\n" +
		"000013b8:00eb0000:0c95:0003:25:0\nCANAL+ Česko\np:x\n00004e95:00eb0000:0c9c:0003:25:0\nCANAL+ Info\np:x\n" +
		"00003736:00eb0000:0c8e:0003:25:0\nCANAL+ Action\np:x\n0000aaaa:00eb0000:0c95:0003:25:0\nNějaká stanice\np:x\nend\n"
	kan := kanalyPrehledu(bq)
	nazvy := nazvyLamedb(ld)
	if kan[0].typ != "25" || nazvy["3CFA_C95_3_EB0000|25"] != "CANAL+ Drama" {
		t.Fatalf("typ %q, název %q", kan[0].typ, nazvy["3CFA_C95_3_EB0000|25"])
	}
	ls := "1_0_19_3CFA_C95_3_EB0000_0_0_0.png\n1_0_1_3CFA_C95_3_EB0000_0_0_0.png\n1_0_19_13B8_C95_3_EB0000_0_0_0.png\n" +
		"1_0_1_4E95_C9C_3_EB0000_0_0_0.png\n1_0_1_3736_C8E_3_EB0000_0_0_0.png\n1_0_19_AAAA_C95_3_EB0000_0_0_0.png\n"
	klice := map[string]bool{"4E95_C9C_3_EB0000": true, "3736_C8E_3_EB0000": true}
	logo := map[string]string{"4E95_C9C_3_EB0000": "logos/tlc.png", "3736_C8E_3_EB0000": "logos/canalplusaction.png"}
	vyr, _ := planNazvu(kan, nazvy, ls, nil, klice, logo)
	var v []string
	for _, x := range vyr {
		v = append(v, x.klic+"="+x.nazev)
	}
	// Drama a Česko (starý cizí picon, balík nic) + Info (balík dal TLC) ano; Action (balík CANAL+) a jiná stanice s piconem ne
	want := "3CFA_C95_3_EB0000=CANAL+ Drama,13B8_C95_3_EB0000=CANAL+ Česko,4E95_C9C_3_EB0000=CANAL+ Info"
	if strings.Join(v, ",") != want {
		t.Fatalf("\n%s\n%s", strings.Join(v, ","), want)
	}
	// vestavěné logo (klíč v klice bez loga z balíku) má přednost před názvem
	vyr, _ = planNazvu(kan, nazvy, ls, nil, map[string]bool{"3CFA_C95_3_EB0000": true}, nil)
	for _, x := range vyr {
		if x.klic == "3CFA_C95_3_EB0000" {
			t.Fatal("Drama má vestavěné logo, picon s názvem nemá vzniknout")
		}
	}
}
