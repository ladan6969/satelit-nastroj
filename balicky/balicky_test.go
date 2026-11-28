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
