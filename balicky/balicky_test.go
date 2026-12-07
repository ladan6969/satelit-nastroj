package balicky

import "testing"

func TestRozeber(t *testing.T) {
	o := "enigma2-plugin-softcams-oscam-stable-ipv4only - 1.20+115810-r2 - OSCam stable\n fix issue for slow dhcp server with softcams\nenigma2-plugin-extensions-epgimport - 1.9 - EPG import\nbusybox - 1.36\n"
	b := rozeber(o)
	if len(b) != 3 || b[0].Popis != "OSCam stable" || b[2].Nazev != "busybox" || b[2].Popis != "" {
		t.Fatalf("%+v", b)
	}
	if druh(b[0].Nazev) != "softcamy" || druh(b[1].Nazev) != "pluginy" || druh("softcam-feed-universal") != "softcamy" || druh("busybox") != "ostatni" {
		t.Fatal("druh")
	}
}

func elf(stroj uint16) []byte {
	h := make([]byte, 64)
	copy(h, "\x7fELF")
	h[4], h[5] = 1, 1
	h[18], h[19] = byte(stroj), byte(stroj>>8)
	return h
}

func TestElf(t *testing.T) {
	if j, ok, err := elfStroj(elf(40), "armv7l\n"); err != nil || !ok || j != "ARM" {
		t.Fatal(j, ok, err)
	}
	if _, ok, _ := elfStroj(elf(8), "armv7l"); ok {
		t.Fatal("MIPS na ARM nesmí projít")
	}
	if _, ok, _ := elfStroj(elf(8), "mips"); !ok {
		t.Fatal("MIPS")
	}
	if _, _, err := elfStroj([]byte("<html>"), "armv7l"); err == nil {
		t.Fatal("ne-ELF")
	}
}

func TestVyberExte(t *testing.T) {
	as := []asset{{Name: "exteplayer3_188_ffmpeg9_aarch64.ipk"}, {Name: "exteplayer3_188_ffmpeg9_armhf_dreamos.deb"}, {Name: "exteplayer3_188_ffmpeg9_armv7ahf.ipk"},
		{Name: "exteplayer3_188_ffmpeg9_mips32el.ipk"}, {Name: "exteplayer3_188_ffmpeg9_mipsel_dreamos.deb"}}
	for _, c := range []struct {
		u   string
		dm  bool
		cek string
	}{{"armv7l\n", false, "exteplayer3_188_ffmpeg9_armv7ahf.ipk"}, {"mips", false, "exteplayer3_188_ffmpeg9_mips32el.ipk"}, {"aarch64", false, "exteplayer3_188_ffmpeg9_aarch64.ipk"},
		{"aarch64", true, "exteplayer3_188_ffmpeg9_armhf_dreamos.deb"}, {"mips", true, "exteplayer3_188_ffmpeg9_mipsel_dreamos.deb"}} {
		a, err := vyberExte(as, c.u, c.dm)
		if err != nil || a.Name != c.cek {
			t.Errorf("%q %v: %s %v", c.u, c.dm, a.Name, err)
		}
	}
	if _, err := vyberExte(as, "sh4", false); err == nil {
		t.Error("sh4 nemá balík")
	}
}

func TestRozeberStroj(t *testing.T) {
	for _, c := range []struct {
		d, u string
		dm   bool
	}{{"U=armv7l\nE=1\n", "armv7l", false}, {"U=aarch64\nE=2\n", "aarch64", false}, {"U=aarch64\nE=1\n", "armv7l", false},
		{"ANO\nU=aarch64\nE=2\n", "aarch64", true}, {"U=mips\nE=1", "mips", false}, {"U=aarch64\nE=\n", "aarch64", false}} {
		dm, u := rozeberStroj(c.d)
		if dm != c.dm || u != c.u {
			t.Errorf("%q: %v %q", c.d, dm, u)
		}
	}
}

func TestStatus(t *testing.T) {
	o := "dreamos=0\nPackage: exteplayer3\nVersion: 188\nStatus: install user installed\nArchitecture: cortexa15hf\n\nPackage: curl\nVersion: 8.9.1-r0\nStatus: deinstall ok not-installed\n\nPackage: enigma2-plugin-extensions-archivczsk\nStatus: install ok installed\nVersion: 3.9.5\n"
	n := rozeberStatus(o)
	if n["exteplayer3"] != "188" || n["enigma2-plugin-extensions-archivczsk"] != "3.9.5" || n["curl"] != "" {
		t.Fatal(n)
	}
}
