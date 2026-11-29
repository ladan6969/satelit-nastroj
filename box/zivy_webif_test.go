package box

import (
	"os"
	"strings"
	"testing"
)

func TestZivyWebif(t *testing.T) {
	if os.Getenv("SAT_TEST_IP") == "" || os.Getenv("SAT_WEBIF") == "" {
		t.Skip()
	}
	if err := Pripoj(os.Getenv("SAT_TEST_IP"), os.Getenv("SAT_TEST_HESLO")); err != nil {
		t.Fatal(err)
	}
	t.Log("adresa:", webif(), "vypnutý:", WebifVypnuty())
	if !MaWebif() || !strings.Contains(API("/api/powerstate"), "instandby") {
		t.Fatal("OpenWebif neodpovídá")
	}
	t.Log(strings.TrimSpace(API("/api/powerstate")))
}
