package tunery

import (
	"os"
	"strconv"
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

// AUTODISEQC_V1 naostro (mění nastavení tuneru!): SAT_TEST_IP + SAT_AUTO_TUNER=1 SAT_AUTO_DISEQC=diseqc_a_b
func TestZivyAuto(t *testing.T) {
	if os.Getenv("SAT_TEST_IP") == "" || os.Getenv("SAT_AUTO_TUNER") == "" {
		t.Skip()
	}
	if err := box.Pripoj(os.Getenv("SAT_TEST_IP"), os.Getenv("SAT_TEST_HESLO")); err != nil {
		t.Fatal(err)
	}
	if os.Getenv("SAT_AUTO_POMOCNIK") != "" {
		if err := box.InstalujPomocnika(); err != nil {
			t.Fatal(err)
		}
	}
	c, _ := strconv.Atoi(os.Getenv("SAT_AUTO_TUNER"))
	z, err := AutoZjisti(c, os.Getenv("SAT_AUTO_DISEQC"))
	t.Log(z, err)
	if err != nil {
		t.Fatal(err)
	}
}

// HLEDANI_V1: SAT_TEST_IP + SAT_HL=info|spust (spust = skutečné hledání!)
func TestZivyHledani(t *testing.T) {
	if os.Getenv("SAT_TEST_IP") == "" || os.Getenv("SAT_HL") == "" {
		t.Skip()
	}
	if err := box.Pripoj(os.Getenv("SAT_TEST_IP"), os.Getenv("SAT_TEST_HESLO")); err != nil {
		t.Fatal(err)
	}
	if os.Getenv("SAT_AUTO_POMOCNIK") != "" {
		if err := box.InstalujPomocnika(); err != nil {
			t.Fatal(err)
		}
	}
	i, err := HledaniInfo()
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%+v", *i)
}
