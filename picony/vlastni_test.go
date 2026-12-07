package picony

import (
	"os"
	"strings"
	"testing"

	"satelit-nastroj/box"
)

func TestZivyVlastni(t *testing.T) {
	if os.Getenv("SAT_TEST_IP") == "" {
		t.Skip("bez SAT_TEST_IP")
	}
	if err := box.Pripoj(os.Getenv("SAT_TEST_IP"), os.Getenv("SAT_TEST_HESLO")); err != nil {
		t.Fatal(err)
	}
	d := "/tmp/e2s-pt/picon"
	defer box.Prikaz("rm -rf /tmp/e2s-pt")
	box.Prikaz("mkdir -p " + d + "/" + Vlastni + " " + d + ".zastinene && echo vlastni > " + d + "/" + Vlastni + "/1_0_19_A_B_C_D_0_0_0.png && echo puv > " + d + "/" + Vlastni + "/1_0_19_A_B_C_D_0_0_0.puvodni && echo balik > " + d + "/1_0_19_A_B_C_D_0_0_0.png && echo stary > " + d + ".zastinene/1_0_19_A_B_C_D_0_0_0.png")
	if n := obnovVlastni(d); n != 1 {
		t.Fatal("obnoveno", n)
	}
	o, _ := box.Prikaz("cat " + d + "/1_0_19_A_B_C_D_0_0_0.png; ls " + d + ".zastinene | wc -l; ls " + d)
	if !strings.HasPrefix(o, "vlastni\n0\n") || strings.Contains(o, "puvodni") {
		t.Fatal(o)
	}
}
