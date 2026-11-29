package tunery

import (
	"os"
	"testing"

	"satelit-nastroj/box"
)

func TestZivyCti(t *testing.T) {
	if os.Getenv("SAT_TEST_IP") == "" {
		t.Skip()
	}
	if err := box.Pripoj(os.Getenv("SAT_TEST_IP"), os.Getenv("SAT_TEST_HESLO")); err != nil {
		t.Fatal(err)
	}
	s, _, infix, err := Cti()
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("infix dvbs %v, družic %d (první %+v, poslední %+v)", infix, len(s.Druzice), s.Druzice[0], s.Druzice[len(s.Druzice)-1])
	for _, x := range s.Tunery {
		t.Logf("%+v", x)
	}
}
