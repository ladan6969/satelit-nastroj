package editor

import (
	"strings"
	"testing"
)

func TestSlOdkaz(t *testing.T) {
	for vstup, chci := range map[string]string{
		"1:0:19:3391:C9D:3:EB0000:0:0:0:":     "1:0:19:3391:C9D:3:EB0000:0:0:0:",
		"1:0:1:3C2E:C90:3:EB0000:0:0:0::Nova": "1:0:1:3C2E:C90:3:EB0000:0:0:0:",
		"4097:0:1:ECE4:ED3C:2:FFFF0000:0:0:0:http%3A//mojetv.xyz%3A4000/live/a/b/996.ts:Prima HD": "4097:0:1:ECE4:ED3C:2:FFFF0000:0:0:0:http%3A//mojetv.xyz%3A4000/live/a/b/996.ts",
	} {
		if o, err := slOdkaz(vstup); err != nil || o != chci {
			t.Errorf("%q → %q, %v (chci %q)", vstup, o, err, chci)
		}
	}
	if o, _ := slOdkaz("1:0:1:2:3:4:5:6:7:8:x$(reboot)"); o != "1:0:1:2:3:4:5:6:7:8:" {
		t.Errorf("DVB odkaz má jít bez 11. pole, je %q", o)
	}
	for _, zle := range []string{"1:0:1:'; rm -rf /:0:0:0:0:0:0:", "1:0:1", "abc", "4097:0:1:0:0:0:0:0:0:0:http%3a//x/'$(reboot)'"} {
		if _, err := slOdkaz(zle); err == nil {
			t.Errorf("%q měl být odmítnut", zle)
		}
	}
}

func TestSlBezSumu(t *testing.T) {
	v := slBezSumu("[h264 @ 0x8cbc0] non-existing PPS 0 referenced\n    Last message repeated 1 times\n[http @ 0x70950] Stream ends prematurely at 28\nError opening input files: Input/output error\n")
	if v != "[http @ 0x70950] Stream ends prematurely at 28\nError opening input files: Input/output error" {
		t.Errorf("zbylo %q", v)
	}
}

func TestSlPrikazIPTV(t *testing.T) {
	ref, err := slOdkaz("4097:0:1:ECE4:ED3C:2:FFFF0000:0:0:0:http%3A//mojetv.xyz%3A4000/live/a/b/996.ts%23User-Agent=Mozilla%2F5.0%20%28MojeTV%20E2%201.3.2%3B%20Win64%29:Prima HD")
	if err != nil {
		t.Fatal(err)
	}
	c, err := slPrikaz(ref, "", true)
	if err != nil {
		t.Fatal(err)
	}
	if want := "-user_agent 'Mozilla/5.0 (MojeTV E2 1.3.2; Win64)' -i 'http://mojetv.xyz:4000/live/a/b/996.ts'"; !strings.Contains(c, want) {
		t.Errorf("příkaz %q neobsahuje %q", c, want)
	}
	if c, _ := slPrikaz("1:0:1:3C2E:C90:3:EB0000:0:0:0:", "", false); c != "exec wget -qO- 'http://127.0.0.1:8001/1:0:1:3C2E:C90:3:EB0000:0:0:0:'" {
		t.Errorf("DVB bez ffmpeg: %q", c)
	}
	if _, err := slPrikaz("4097:0:1:0:0:0:0:0:0:0:http%3A//x/a%27b", "", true); err == nil {
		t.Error("apostrof v adrese měl být odmítnut")
	}
}
