package editor

import (
	"os"
	"strings"
	"testing"

	"satelit-nastroj/box"
)

// SAT_TEST_IP=… SAT_KLIC=… SAT_ETC=/tmp/e2test SAT_ETC2=/tmp/e2test2 go test -run ZivePorovnani -v ./editor
func TestZivePorovnani(t *testing.T) {
	ip := os.Getenv("SAT_TEST_IP")
	if ip == "" || os.Getenv("SAT_ETC") == "" || os.Getenv("SAT_ETC2") == "" {
		t.Skip("bez SAT_TEST_IP/SAT_ETC/SAT_ETC2")
	}
	if err := box.Pripoj(ip, os.Getenv("SAT_TEST_HESLO")); err != nil {
		t.Fatal(err)
	}
	n, err := DruhyPripoj(ip, os.Getenv("SAT_TEST_HESLO"))
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("druhý: %s", n)
	vypis := func() []Rozdil {
		d, err := Porovnej("tv")
		if err != nil {
			t.Fatal(err)
		}
		r := d["rozdily"].([]Rozdil)
		for _, x := range r {
			if x.Stav != "stejny" {
				t.Logf("%-28s %-6s A=%d B=%d +A%v +B%v poradi=%v nazvy=%d", x.Nazev, x.Stav, x.PocetA, x.PocetB, x.NavicA, x.NavicB, x.Poradi, x.Nazvy)
			}
		}
		return r
	}
	var lisi, jenB *Rozdil
	r := vypis()
	for i := range r {
		switch r[i].Stav {
		case "lisi":
			lisi = &r[i]
		case "jenB":
			jenB = &r[i]
		}
	}
	if lisi == nil || jenB == nil {
		t.Fatal("čekal jsem jeden rozdílný a jeden jen v druhém")
	}
	m, err := Prenes("tam", "tv", lisi.SouborA, lisi.SouborB)
	t.Logf("tam: %s %v", m, err)
	m, err = Prenes("sem", "tv", "", jenB.SouborB)
	t.Logf("sem: %s %v", m, err)
	for _, x := range vypis() {
		if x.Stav != "stejny" {
			t.Errorf("po přenosu se pořád liší: %+v", x)
		}
	}
	o, _ := box.Prikaz("ls -la " + box.Etc() + "/.zaloha-editace-kanalu.tar.gz /tmp/e2test2/.zaloha-editace-kanalu.tar.gz; tail -1 " + box.Etc() + "/bouquets.tv")
	t.Log(o)
	if !strings.Contains(o, "jendruhy") {
		t.Error("přehled se nezařadil")
	}
	DruhyOdpoj()
}
