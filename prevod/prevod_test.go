package prevod

import (
	"strings"
	"testing"
)

const cccam = `# můj CCcam.cfg
C: server.example.com 12000 jan heslo1
C: druhy.example.org 15000 petr heslo2 yes
N: nc.example.net 15050 user pass 01 02 03 04 05 06 07 08 09 10 11 12 13 14 # 0D96:4
N: nc2.example.net 15051 u2 p2 0102030405060708091011121314
L: cs.example.net 25000 u3 p3 0D96 4 1
R: rg.example.net 30000 0624 0
F: kamarad tajne 2 0 0 { 0:0:2 }
#C: vypnuty.example.com 1 a b
C: spatny port x y
`

func TestCCcamNaOscam(t *testing.T) {
	n := Rozeber(cccam)
	if n.Format != "CCcam.cfg" || len(n.Ctecky) != 7 || len(n.Ucty) != 1 {
		t.Fatalf("rozebráno %s %d čteček %d účtů %v", n.Format, len(n.Ctecky), len(n.Ucty), n.Varovani)
	}
	if len(n.Varovani) != 1 {
		t.Fatalf("varování %v", n.Varovani)
	}
	o, pocet, _ := Vystup(n, "oscam.server", "", Volby{Skupina: 2, Neaktivita: 60})
	for _, x := range []string{"protocol              = cccam", "device                = server.example.com,12000", "cccversion            = 2.3.2",
		"protocol              = newcamd", "key                   = 0102030405060708091011121314", "caid                  = 0D96", "ident                 = 0D96:000004",
		"protocol              = cs357x", "protocol              = radegast", "group                 = 2", "inactivitytimeout     = 60", "label                 = server_jan"} {
		if !strings.Contains(o, x) {
			t.Errorf("chybí %q v\n%s", x, o)
		}
	}
	if pocet != 7 {
		t.Errorf("počet %d", pocet)
	}
	u, pu, _ := Vystup(n, "oscam.user", "", Volby{})
	if pu != 1 || !strings.Contains(u, "cccmaxhops            = 2") {
		t.Errorf("user: %s", u)
	}
}

func TestOscamZpetNaCCcam(t *testing.T) {
	o, _, _ := Vystup(Rozeber(cccam), "oscam.server", "", Volby{})
	n := Rozeber(o)
	if n.Format != "oscam" || len(n.Ctecky) != 7 {
		t.Fatalf("%v %d", n.Format, len(n.Ctecky))
	}
	c, _, _ := Vystup(n, "CCcam.cfg", "", Volby{})
	for _, x := range []string{"C: server.example.com 12000 jan heslo1\n", "C: druhy.example.org 15000 petr heslo2\n",
		"N: nc.example.net 15050 user pass 01 02 03 04 05 06 07 08 09 10 11 12 13 14 # 0D96:000004\n",
		"L: cs.example.net 25000 u3 p3 0D96 000004\n", "R: rg.example.net 30000 0624 0\n", "#C: vypnuty.example.com 1 a b\n"} {
		if !strings.Contains(c, x) {
			t.Errorf("chybí %q v\n%s", x, c)
		}
	}
}

func TestNewcamdList(t *testing.T) {
	n := Rozeber(cccam)
	o, pocet, v := Vystup(n, "newcamd.list", "", Volby{})
	if pocet != 2 || !strings.Contains(o, "CWS = nc2.example.net 15051 u2 p2 01 02 03 04 05 06 07 08 09 10 11 12 13 14") || len(v) != 2 {
		t.Fatalf("%d %v\n%s", pocet, v, o)
	}
	z := Rozeber("CWS_KEEPALIVE = 300\nCWS = a.b 1000 u p 11 12 13 14 15 16 17 18 19 20 21 22 23 24 lan\n")
	if z.Format != "newcamd.list" || len(z.Ctecky) != 1 || z.Ctecky[0].Klic != "1112131415161718192021222324" {
		t.Fatalf("%+v", z)
	}
}

func TestPripojeniBezDuplicit(t *testing.T) {
	puv := "[reader]\nlabel = server_jan\nprotocol = cccam\ndevice = server.example.com,12000\nuser = jan\npassword = heslo1\n"
	o, pocet, _ := Vystup(Rozeber(cccam), "oscam.server", puv, Volby{})
	if pocet != 6 || !strings.HasPrefix(o, puv) || strings.Count(o, "server.example.com,12000") != 1 {
		t.Fatalf("%d\n%s", pocet, o)
	}
	o2, p2, v := Vystup(Rozeber(cccam), "oscam.server", o, Volby{})
	if p2 != 0 || o2 != o || len(v) == 0 {
		t.Fatalf("podruhé přidal %d", p2)
	}
}

func TestMistniCteckaVarovani(t *testing.T) {
	n := Rozeber("[reader]\nlabel = karta\nprotocol = internal\ndevice = /dev/sci0\n")
	if len(n.Ctecky) != 0 || len(n.Varovani) != 1 {
		t.Fatalf("%+v", n)
	}
}

func TestVypnuteZpet(t *testing.T) {
	n := Rozeber("# C: <hostname> <port> <username> <password>\n#N: 127.0.0.1 10000 dummy dummy 01 02 03 04 05 06 07 08 09 10 11 12 13 14\n#L: 127.0.0.1 567 dummy dummy 0100 000080\n#C: a.b 1000 u p\n")
	if len(n.Ctecky) != 1 || !n.Ctecky[0].Vypnuto || len(n.Varovani) != 0 {
		t.Fatalf("%+v", n)
	}
	o, _, _ := Vystup(n, "oscam.server", "", Volby{})
	if !strings.Contains(o, "enable                = 0") {
		t.Fatal(o)
	}
	l, _, _ := Vystup(Rozeber("[reader]\nlabel=x\nenable=0\nprotocol=newcamd\ndevice=h,1\nuser=u\npassword=p\n"), "newcamd.list", "", Volby{})
	z := Rozeber(l)
	if z.Format != "newcamd.list" || len(z.Ctecky) != 1 || !z.Ctecky[0].Vypnuto {
		t.Fatalf("%s %+v", l, z)
	}
}

func TestKontrolaPortu(t *testing.T) {
	if PortCCcam("# x\nSERVER LISTEN PORT : 15000\n") != 15000 || PortCCcam("#SERVER LISTEN PORT : 1") != 0 {
		t.Fatal("PortCCcam")
	}
	conf := "[global]\nport = 1\n[cccam]\nport                          = 12000\nversion = 2.2.1\n[dvbapi]\n"
	nasl := Naslouchajici("tcp        0      0 0.0.0.0:12000           0.0.0.0:*               LISTEN      21619/oscam-stable\ntcp 0 0 :::16000 :::* LISTEN 99/CCcam\n")
	if nasl[12000] != "oscam-stable" || nasl[16000] != "CCcam" {
		t.Fatalf("%v", nasl)
	}
	if v := KontrolaPortu(conf, true, 12000, nasl, "OSCam", "oscam.conf"); len(v) != 1 || !strings.HasPrefix(v[0], "✓") {
		t.Fatalf("vše v pořádku, ale %v", v)
	}
	if v := KontrolaPortu(conf, true, 15000, nasl, "OSCam", "oscam.conf"); len(v) != 1 || !strings.Contains(v[0], "port = 15000") {
		t.Fatalf("%v", v)
	}
	if v := KontrolaPortu("[global]\n", true, 0, nasl, "OSCam", "oscam.conf"); len(v) != 1 || !strings.Contains(v[0], "port = 12000") {
		t.Fatalf("%v", v)
	}
	if v := KontrolaPortu("[cccam]\nport = 16000\n", true, 16000, nasl, "OSCam", "oscam.conf"); len(v) != 1 || !strings.Contains(v[0], "drží CCcam") {
		t.Fatalf("%v", v)
	}
	if v := KontrolaPortu("[cccam]\nport = 17000\n", true, 0, nasl, "NCam", "ncam.conf"); len(v) != 1 || !strings.Contains(v[0], "nic neposlouchá") {
		t.Fatalf("%v", v)
	}
	if v := KontrolaPortu("", false, 0, nil, "OSCam", "oscam.conf"); len(v) != 1 {
		t.Fatalf("%v", v)
	}
}
