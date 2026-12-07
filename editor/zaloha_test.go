package editor

import (
	"archive/zip"
	"bytes"
	"os"
	"strings"
	"testing"

	"satelit-nastroj/box"
)

func zipK(soubory map[string]string) []byte {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for j, t := range soubory {
		w, _ := z.Create(j)
		w.Write([]byte(t))
	}
	z.Close()
	return b.Bytes()
}

func TestRozeberZalohuKanalu(t *testing.T) {
	s, presk, err := rozeberZalohuKanalu(zipK(map[string]string{"vhannibal/lamedb": "eDVB services /4/\n", "vhannibal/bouquets.tv": "#NAME x\n", "vhannibal/userbouquet.dbe01.tv": "#NAME a\n", "vhannibal/settings": "x", "vhannibal/satellites.xml": "<x/>"}))
	if err != nil || len(s) != 4 || len(presk) != 1 {
		t.Fatal(len(s), presk, err)
	}
	for _, zle := range []map[string]string{
		{"lamedb": "eDVB services /4/\n"},                                             // bez bouquets.tv
		{"bouquets.tv": "#NAME x"},                                                    // bez lamedb
		{"lamedb": "nic", "bouquets.tv": "#NAME x"},                                   // není lamedb
		{"a/lamedb": "eDVB services", "b/lamedb": "eDVB services", "bouquets.tv": ""}, // dvakrát
	} {
		if _, _, err := rozeberZalohuKanalu(zipK(zle)); err == nil {
			t.Fatal("prošlo:", zle)
		}
	}
}

// SAT_TEST_IP=… SAT_KLIC=… SAT_ETC=/tmp/e2test go test -run Zivy ./editor – záloha, obnova cizího ZIPu, vrácení
func TestZivyObnova(t *testing.T) {
	if os.Getenv("SAT_TEST_IP") == "" || os.Getenv("SAT_ETC") == "" {
		t.Skip("bez SAT_TEST_IP/SAT_ETC")
	}
	if err := box.Pripoj(os.Getenv("SAT_TEST_IP"), os.Getenv("SAT_TEST_HESLO")); err != nil {
		t.Fatal(err)
	}
	soucet := func() string {
		o, _ := box.Prikaz("cd " + box.Etc() + " && md5sum lamedb* bouquets.* userbouquet.* satellites.xml 2>/dev/null | sort")
		return o
	}
	pred := soucet()
	data, jm, err := ZalohaKanalu()
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%s %d B", jm, len(data))
	txt, err := ObnovKanaly(zipK(map[string]string{"x/lamedb": "eDVB services /4/\ntransponders\nend\nservices\nend\n", "x/bouquets.tv": "#NAME Jen test\n#SERVICE 1:7:1:0:0:0:0:0:0:0:FROM BOUQUET \"userbouquet.test.tv\" ORDER BY bouquet\n", "x/userbouquet.test.tv": "#NAME Test\n"}))
	if err != nil {
		t.Fatal(err)
	}
	t.Log(txt)
	if o, _ := box.Prikaz("ls " + box.Etc() + " | grep -cE '^userbouquet.*[.](tv|radio)$'"); strings.TrimSpace(o) != "1" {
		t.Fatal("po obnově čekám jen 1 userbouquet, je", o)
	}
	if txt, err = VratObnovu(); err != nil {
		t.Fatal(err)
	}
	t.Log(txt)
	if soucet() != pred {
		t.Fatal("po vrácení se seznam liší")
	}
	if txt, err = ObnovKanaly(data); err != nil { // vlastní záloha zpět
		t.Fatal(err)
	}
	if soucet() != pred {
		t.Fatal("obnova vlastní zálohy se liší od originálu")
	}
}
