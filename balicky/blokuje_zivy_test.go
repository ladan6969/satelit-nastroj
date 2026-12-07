package balicky

import (
	"os"
	"strings"
	"testing"

	"satelit-nastroj/box"
	"satelit-nastroj/prubeh"
)

// SAT_TEST_IP=… SAT_SSH_CIL=127.0.0.1:2241 go test ./balicky -run ZivyBlokuje -v – v přijímači musí být nainstalované zkušební
// balíky e2stest-cil 1 + e2stest-zamek 1 (Depends: e2stest-cil (= 1)) a v /tmp e2stest-cil_2_all.ipk
func TestZivyBlokuje(t *testing.T) {
	ip := os.Getenv("SAT_TEST_IP")
	if ip == "" {
		t.Skip()
	}
	if err := box.Pripoj(ip, os.Getenv("SAT_TEST_HESLO")); err != nil {
		t.Fatal(err)
	}
	p := &prubeh.Prubeh{}
	err := opkgOdblokuj(p, "opkg install --force-reinstall /tmp/e2stest-cil_2_all.ipk", false)
	t.Logf("bez odblokování: %v", err)
	if err == nil || !strings.Contains(err.Error(), "e2stest-zamek 1 (vyžaduje e2stest-cil = 1)") {
		t.Fatal("čekal jsem chybu s blokujícím e2stest-zamek")
	}
	err = opkgOdblokuj(p, "opkg install --force-reinstall /tmp/e2stest-cil_2_all.ipk", true)
	t.Logf("s odblokováním: %v", err)
	for _, r := range p.Log() {
		t.Log("  ", r)
	}
	o, _ := box.Prikaz("opkg list-installed | grep e2stest")
	t.Log(o)
	if err != nil || !strings.Contains(o, "e2stest-cil - 2") || strings.Contains(o, "e2stest-zamek") {
		t.Fatal("odblokování nedopadlo")
	}
}
