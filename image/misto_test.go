package image

import "testing"

func TestKamRozbalit(t *testing.T) {
	p := &Prijimac{RamMB: 400}
	if k := p.KamRozbalit(250, ""); k != Pamet {
		t.Fatalf("bez disku a s RAM čekám %s, je %q", Pamet, k)
	}
	if k := p.KamRozbalit(300, ""); k != "" {
		t.Fatalf("do RAM se nevejde, je %q", k)
	}
	p.Disky = []Disk{{Cesta: "/media/usb", VolnoMB: 100}, {Cesta: "/media/hdd", VolnoMB: 5000}}
	if k := p.KamRozbalit(250, ""); k != "/media/hdd" {
		t.Fatalf("čekám /media/hdd, je %q", k)
	}
}
