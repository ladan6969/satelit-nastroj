package balicky

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"io"
	"path"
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

// ZALOHA_ARCHIVY_V1: záloha přijímače (Backup Manager OpenATV) jako tar.gz – nastavení, programy, balík, nic navíc
func tarZ(t *testing.T, gz bool, polozky ...[2]string) []byte {
	var b bytes.Buffer
	var w io.Writer = &b
	var g *gzip.Writer
	if gz {
		g = gzip.NewWriter(&b)
		w = g
	}
	tw := tar.NewWriter(w)
	for _, p := range polozky {
		if strings.HasPrefix(p[1], "->") {
			tw.WriteHeader(&tar.Header{Name: p[0], Typeflag: tar.TypeSymlink, Linkname: p[1][2:]})
			continue
		}
		tw.WriteHeader(&tar.Header{Name: p[0], Mode: 0644, Size: int64(len(p[1])), Typeflag: tar.TypeReg})
		tw.Write([]byte(p[1]))
	}
	tw.Close()
	if g != nil {
		g.Close()
	}
	return b.Bytes()
}

func TestZalohaPrijimaceTarGz(t *testing.T) {
	elf := "\x7fELF\x01\x01\x01\x00\x00\x00\x00\x00\x00\x00\x00\x00\x02\x00\x28\x00rest"
	d := tarZ(t, true,
		[2]string{"etc/tuxbox/config/oscam-stable/oscam.conf", "stare"},
		[2]string{"etc/tuxbox/config/oscam-stable/oscam.server", "[reader]"},
		[2]string{"etc/tuxbox/config/oscam-stable/oscam.ccache", "cache"},
		[2]string{"etc/tuxbox/config/oscam-stable/oscam.user.pred-e2studio", "x"},
		[2]string{"etc/tuxbox/config/oscam-stable/oscam.conf", "nove"},
		[2]string{"etc/enigma2/settings", "config.x=1"},
		[2]string{"etc/ssl/private/server.key", "TAJNE"},
		[2]string{"usr/bin/oscam-stable", elf},
		[2]string{"usr/bin/python3", elf},
		[2]string{"etc/init.d/softcam.oscam-stable", "#!/bin/sh\n"},
		[2]string{"etc/init.d/softcam", "->softcam.oscam-stable"},
		[2]string{"home/root/enigma2-plugin-softcams-oscam-stable_1.20_cortexa15hf.ipk", "!<arch>\n"},
		[2]string{"home/root/enigma2-plugin-extensions-neco.ipk", "!<arch>\n"})
	s, err := rozeberZalohuEmu(d, []string{"/etc/tuxbox/config", "/etc"}, "/etc/tuxbox/config/oscam-stable")
	if err != nil {
		t.Fatal(err)
	}
	m := map[string]souborObnovy{}
	for _, x := range s {
		m[x.cesta] = x
	}
	if len(s) != 5 || string(m["/etc/tuxbox/config/oscam-stable/oscam.conf"].data) != "nove" || !m["/usr/bin/oscam-stable"].bin ||
		!m["/etc/init.d/softcam.oscam-stable"].bin || !m["ipk:enigma2-plugin-softcams-oscam-stable_1.20_cortexa15hf.ipk"].ipk || m["/etc/tuxbox/config/oscam-stable/oscam.server"].data == nil {
		for _, x := range s {
			t.Log(x.cesta, x.bin, x.ipk)
		}
		t.Fatal("špatný rozbor", len(s))
	}
	if ok, _ := kontrolaBin(m["/usr/bin/oscam-stable"], "armv7l"); !ok {
		t.Fatal("ARM program na armv7l nesedí")
	}
	if ok, _ := kontrolaBin(m["/usr/bin/oscam-stable"], "mips"); ok {
		t.Fatal("ARM program na MIPS prošel")
	}
	// stejná záloha zabalená do ZIPu (poslaná kamarádem) a jako tar.bz2 se pozná podle obsahu
	var zb bytes.Buffer
	z := zip.NewWriter(&zb)
	w, _ := z.Create("zaloha/enigma2settingsbackup.tar.gz")
	w.Write(d)
	z.Close()
	if s2, err := rozeberZalohuEmu(zb.Bytes(), []string{"/etc/tuxbox/config"}, "/etc/tuxbox/config/oscam-stable"); err != nil || len(s2) != 5 {
		t.Fatal("vnořená záloha", len(s2), err)
	}
	if s3, err := rozeberZalohuEmu(tarZ(t, false, [2]string{"./etc/tuxbox/config/oscam/oscam.server", "[reader]"}), []string{"/etc/tuxbox/config"}, ""); err != nil || len(s3) != 1 || s3[0].cesta != "/etc/tuxbox/config/oscam/oscam.server" {
		t.Fatal("obyčejný tar", s3, err)
	}
	if _, err := rozeberZalohuEmu([]byte("nic"), nil, ""); err == nil || !strings.Contains(err.Error(), "není záloha") {
		t.Fatal(err)
	}
}

// ZALOHA_SKUPINY_V1: skupiny po emulátorech, CCcam.xml z /etc/ppanels a ukázky v pluginech pryč
func TestZalohaSkupiny(t *testing.T) {
	elf := "\x7fELF\x01\x01\x01\x00\x00\x00\x00\x00\x00\x00\x00\x00\x02\x00\x28\x00rest"
	d := tarZ(t, true,
		[2]string{"etc/tuxbox/config/oscam-stable/oscam.conf", "a"},
		[2]string{"etc/tuxbox/config/oscam-stable/oscam.server", "a"},
		[2]string{"etc/CCcam.cfg", "C: x"},
		[2]string{"etc/ppanels/CCcam.xml", "<x/>"},
		[2]string{"usr/lib/enigma2/python/Plugins/Extensions/Neco/oscam.conf", "ukazka"},
		[2]string{"usr/keys/mg_cfg", "M: 1"},
		[2]string{"usr/keys/SoftCam.Key", "F 1"},
		[2]string{"usr/bin/oscam-stable", elf},
		[2]string{"usr/bin/CCcam-2.3.9", elf},
		[2]string{"usr/bin/mgcamd-1.46", elf},
		[2]string{"etc/init.d/softcam.CCcam-2.3.9", "#!/bin/sh\n"},
		[2]string{"home/root/enigma2-plugin-softcams-oscam-stable_1.20_arm.ipk", "!<arch>\n"})
	s, err := rozeberZalohuEmu(d, []string{"/etc/tuxbox/config"}, cilPozdeji)
	if err != nil {
		t.Fatal(err)
	}
	sk := skupinyEmu(s)
	m := map[string]string{}
	for i, x := range s {
		m[path.Base(x.cesta)] = sk[i]
	}
	ocek := map[string]string{"oscam.conf": "oscam-stable", "oscam.server": "oscam-stable", "CCcam.cfg": "CCcam-2.3.9", "mg_cfg": "mgcamd-1.46", "SoftCam.Key": "",
		"oscam-stable": "oscam-stable", "CCcam-2.3.9": "CCcam-2.3.9", "softcam.CCcam-2.3.9": "CCcam-2.3.9", "mgcamd-1.46": "mgcamd-1.46", "ipk:enigma2-plugin-softcams-oscam-stable_1.20_arm.ipk": "oscam-stable"}
	if len(s) != len(ocek) {
		t.Fatal("počet", len(s), m)
	}
	for k, v := range ocek {
		if g, ok := m[k]; !ok || g != v {
			t.Errorf("%s: %q, čekám %q (%v)", k, g, v, m)
		}
	}
}

func TestChybaZavislosti(t *testing.T) {
	o := "Problem 1/1:\n  - conflicting requests\n  - nothing provides libcrypto3 >= 3.3.1 needed by enigma2-plugin-softcams-oscam-stable\n"
	if z := chybaZavislosti(o); !strings.Contains(z, "libcrypto3 >= 3.3.1") || !strings.Contains(z, "jiný image") {
		t.Fatal(z)
	}
	if z := chybaZavislosti(" * satisfy_dependencies_for: Cannot satisfy the following dependencies for x:\n *\tlibssl1.1 (>= 1.1.1)\n"); !strings.Contains(z, "libssl1.1") {
		t.Fatal(z)
	}
	if chybaZavislosti("Collected errors: * file is corrupt") != "" {
		t.Fatal("bez závislostí")
	}
}
