package softcam

import (
	"os"
	"strings"
	"testing"

	"satelit-nastroj/box"
	"satelit-nastroj/prubeh"
)

// SRVID2_NOVY_V1 na přijímači ve /tmp: SAT_TEST_IP + SAT_ETC + klíč z sestavit.sh
func TestZivySrvid2Novy(t *testing.T) {
	ip := os.Getenv("SAT_TEST_IP")
	if ip == "" || os.Getenv("SAT_ETC") == "" {
		t.Skip("bez SAT_TEST_IP/SAT_ETC")
	}
	if err := box.Pripoj(ip, ""); err != nil {
		t.Fatal(err)
	}
	d := "/tmp/e2test-srvid2"
	box.Prikaz(`rm -rf ` + d + `; mkdir -p ` + d + `; echo "0D96:0001|Puvodni|Puvodni|||" > ` + d + `/oscam.srvid; : > ` + d + `/oscam.conf`)
	defer box.Prikaz(`rm -rf ` + d)
	ls := func() string { o, _ := box.Prikaz(`cd ` + d + ` && ls -1 | tr '\n' ' '`); return o }
	if err := Nahraj(d, false, &prubeh.Prubeh{}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(ls(), "oscam.srvid2 ") {
		t.Fatal("bez volby vznikl srvid2: " + ls())
	}
	if err := Nahraj(d, true, &prubeh.Prubeh{}); err != nil {
		t.Fatal(err)
	}
	o, _ := box.Prikaz(`head -c 300 ` + d + `/oscam.srvid2; echo; grep -c . ` + d + `/oscam.srvid2`)
	t.Log(ls(), "\n", o)
	if !strings.Contains(ls(), "oscam.srvid2.novy-e2studio") {
		t.Fatal("chybí značka")
	}
	if _, err := Vrat(d, &prubeh.Prubeh{}); err != nil {
		t.Fatal(err)
	}
	o, _ = box.Prikaz(`cat ` + d + `/oscam.srvid`)
	t.Log("po vrácení:", ls(), o)
	if strings.Contains(ls(), "srvid2") || !strings.Contains(o, "Puvodni") {
		t.Fatal("vrácení nesedí")
	}
}
