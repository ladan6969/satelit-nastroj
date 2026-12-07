package box

import (
	"os"
	"testing"
)

// SAT_TEST_IP=… SAT_TEST_HESLO=… SAT_HESLO_ZKOUSKA=1 go test -run ZivyHeslo ./box – změní heslo a vrátí ho zpět
func TestZivyHeslo(t *testing.T) {
	ip, puv := os.Getenv("SAT_TEST_IP"), os.Getenv("SAT_TEST_HESLO")
	if ip == "" || os.Getenv("SAT_HESLO_ZKOUSKA") == "" {
		t.Skip()
	}
	if err := Pripoj(ip, puv); err != nil {
		t.Fatal(err)
	}
	if err := ZmenHeslo("spatne", "E2sZkouska-1"); err == nil {
		t.Fatal("prošlo se špatným starým heslem")
	} else {
		t.Log("špatné staré:", err)
	}
	if err := ZmenHeslo(puv, "E2sZkouska-1"); err != nil {
		t.Fatal(err)
	}
	t.Log("změněno")
	if k, err := Vytoc(ip, puv); err == nil {
		k.Close()
		t.Error("staré heslo pořád funguje")
	}
	if o, err := Prikaz("echo jede"); err != nil || o != "jede\n" {
		t.Error("program po změně nepokračuje:", o, err)
	}
	if err := ZmenHeslo("E2sZkouska-1", puv); err != nil {
		t.Fatal("NEJDE VRÁTIT PŮVODNÍ HESLO:", err)
	}
	t.Log("vráceno")
}
