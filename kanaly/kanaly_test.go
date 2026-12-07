package kanaly

import "testing"

func TestKanalyALamedb(t *testing.T) {
	bq := "#NAME Test\n#SERVICE 1:0:19:334C:C93:3:EB0000:0:0:0:\n#SERVICE 1:0:1:AB:1:1:C00000:0:0:0:\n#DESCRIPTION Můj Kanál HD\n#SERVICE 1:64:0:0:0:0:0:0:0:0:\n"
	k := Prehledu(bq)
	if len(k) != 2 || k[0].Klic != "334C_C93_3_EB0000" || k[1].Nazev != "Můj Kanál HD" {
		t.Fatalf("%+v", k)
	}
	ld := "eDVB services /4/\ntransponders\n00eb0000:0c93:0003\n\ts 1:2\n/\nend\nservices\n0000334c:00eb0000:0c93:0003:25:0\nCANAL+ Testovací\np:CANAL+,c:0000\nend\n"
	n := NazvyLamedb(ld)
	if n["334C_C93_3_EB0000"] != "CANAL+ Testovací" {
		t.Fatalf("%v", n)
	}
}
