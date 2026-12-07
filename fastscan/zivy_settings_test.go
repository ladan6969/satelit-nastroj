package fastscan

import (
	"os"
	"testing"
	"time"

	"satelit-nastroj/box"
)

func TestZivyZapisDoSettings(t *testing.T) {
	if os.Getenv("SAT_TEST_IP") == "" || os.Getenv("SAT_FS_SETTINGS") == "" {
		t.Skip()
	}
	if err := box.Pripoj(os.Getenv("SAT_TEST_IP"), os.Getenv("SAT_TEST_HESLO")); err != nil {
		t.Fatal(err)
	}
	t0 := time.Now()
	if err := zapisDoSettings("('1', 'Skylink Czech Republic', True, True, False, False)", nil); err != nil {
		t.Fatal(err)
	}
	o, _ := box.Prikaz("grep -c '^config.misc.fastscan.last_configuration=' /etc/enigma2/settings; grep '^config.misc.fastscan.last_configuration=' /etc/enigma2/settings")
	t.Logf("%.0fs, %s", time.Since(t0).Seconds(), o)
}
