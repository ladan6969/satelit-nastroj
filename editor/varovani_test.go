package editor

import (
	"satelit-nastroj/box"
	"strings"
	"testing"
)

func TestVarovaniFastScan(t *testing.T) {
	puv := box.Prikaz
	defer func() { box.Prikaz = puv; Reset() }()
	for _, c := range []struct {
		settings string
		soubor   string
		ceka     bool
	}{
		{"config.misc.fastscan.last_configuration=('1', 'Skylink Czech Republic', True, True, False, False)", "userbouquet.SkylinkCzechRepublic.tv", true},
		{"config.misc.fastscan.last_configuration=('1', 'Skylink Czech Republic', True, True, False, False)", "userbouquet.SkylinkSlovakRepublic.tv", false},
		{"config.misc.fastscan.last_configuration=('1', 'Skylink Slovak Republic', True, True, False, True)", "userbouquet.SkylinkSlovakRepublic.radio", true},
		{"config.misc.fastscan.last_configuration=('1', 'Skylink Czech Republic', True, True, False, False)\nconfig.misc.fastscan.autoproviders=Skylink Czech Republic,Skylink Slovak Republic", "userbouquet.SkylinkSlovakRepublic.tv", true},
		{"", "userbouquet.skylink.tv", false},
		{"config.misc.fastscan.last_configuration=('1', 'Skylink Czech Republic', True, True, False, False)", "userbouquet.skylink.tv", false},
	} {
		Reset()
		s := c.settings
		box.Prikaz = func(string) (string, error) { return s, nil }
		if v := varovani(c.soubor) != ""; v != c.ceka {
			t.Errorf("%q / %q: varování %v, čekáno %v", strings.SplitN(c.settings, "\n", 2)[0], c.soubor, v, c.ceka)
		}
	}
	if varovani("userbouquet.LastScanned.tv") == "" {
		t.Error("LastScanned bez varování")
	}
}
