package balicky

import (
	"os"
	"testing"

	"satelit-nastroj/box"
)

func TestZivyStavSoftcamu(t *testing.T) {
	if os.Getenv("SAT_TEST_IP") == "" {
		t.Skip()
	}
	if err := box.Pripoj(os.Getenv("SAT_TEST_IP"), os.Getenv("SAT_TEST_HESLO")); err != nil {
		t.Fatal(err)
	}
	s, err := StavSoftcamuZjisti()
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("procesy %+v aktivní %q webif %q verze %q uptime %d", s.Procesy, s.Aktivni, s.Webif, s.Verze, s.Uptime)
	for _, c := range s.Ctecky {
		t.Logf("čtečka %+v", c)
	}
	t.Logf("klientů %d, zdroj %q, sdílení %d %+v", len(s.Klienti), s.Zdroj, s.PocetSd, s.Sdileni)
	t.Logf("ECM %+v", s.ECMInfo)
	t.Logf("CI %+v pomocník: %q", s.CI, s.CIPom)
}
