package balicky

import (
	"archive/zip"
	"bytes"
	"strings"
	"testing"
)

func zipZ(t *testing.T, jmena ...string) []byte {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for _, j := range jmena {
		w, _ := z.Create(j)
		w.Write([]byte("x=1\n"))
	}
	z.Close()
	return b.Bytes()
}

func TestRozeberZalohuEmu(t *testing.T) {
	pov := []string{"/etc/tuxbox/config", "/usr/keys"}
	s, err := rozeberZalohuEmu(zipZ(t, "etc/tuxbox/config/oscam/oscam.server", "usr/keys/SoftCam.Key", "E2STUDIO-SOFTCAM.txt"), pov, "")
	if err != nil || len(s) != 2 || s[0].cesta != "/etc/tuxbox/config/oscam/oscam.server" {
		t.Fatal(s, err)
	}
	for _, zle := range []string{"etc/passwd", "etc/tuxbox/config/../../shadow", "etc/init.d/softcam", "usr/keys/a b"} {
		if _, err := rozeberZalohuEmu(zipZ(t, zle), pov, ""); err == nil {
			t.Fatal("prošlo:", zle)
		}
	}
}

// obyčejný ZIP souborů OSCamu bez cest (i s blacklist) → do zvolené složky; nepovolené názvy dál neprojdou
func TestZalohaEmuBezCest(t *testing.T) {
	pov := []string{"/etc/tuxbox/config"}
	s, err := rozeberZalohuEmu(zipZ(t, "oscam.conf", "oscam.server", "blacklist", "moje/oscam.user", "etc/enigma2/settings", "etc/enigma2/blacklist"), pov, "/etc/tuxbox/config/oscam-stable")
	if err != nil || len(s) != 3 || len(preskocenoObnova) != 3 {
		t.Fatal(s, err)
	}
	for _, x := range s {
		if !strings.HasPrefix(x.cesta, "/etc/tuxbox/config/oscam-stable/") {
			t.Fatal("mimo cílovou složku:", x.cesta)
		}
	}
	if _, err := rozeberZalohuEmu(zipZ(t, "oscam.conf"), pov, ""); err == nil {
		t.Fatal("bez cílové složky to projít nemá")
	}
	if _, err := rozeberZalohuEmu(zipZ(t, "../../etc/passwd"), pov, "/etc/tuxbox/config/oscam-stable"); err == nil {
		t.Fatal("cesta ven prošla")
	}
}

func TestZalohaEmuKanaly(t *testing.T) {
	_, err := rozeberZalohuEmu(zipZ(t, "lamedb", "bouquets.tv", "userbouquet.favourites.tv", "blacklist", "satellites.xml"), []string{"/etc/tuxbox/config"}, "/etc/tuxbox/config/oscam-master")
	if err == nil || !strings.Contains(err.Error(), "seznamu kanálů") {
		t.Fatal(err)
	}
}
