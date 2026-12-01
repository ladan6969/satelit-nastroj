package balicky

import (
	"encoding/json"
	"strings"
	"testing"
)

// EMU_DALSI_V1: výstupy zachycené 30. 11. 2026 na GigaBlue (CCcam 2.3.9, mgcamd 1.46 proti newcamd serveru OSCamu)

func TestCCcamServery(t *testing.T) {
	r := strings.Split(`CCcam info pagesWelcome to CCcam 2.3.9.arm server Server connections: 2
+-----------------------+------------+---------+--------+----------------+-------+-------------------------------+
| Host                  | Connected  | Type    | Version| NodeID         | Cards | CAID/Idents                   |
+-----------------------+------------+---------+--------+----------------+-------+-------------------------------+
|line.blogsite.org:55556|00d 00:00:41|CCcam-s2s|2.2.1   |a33fcf79109014ff|   149 |local 0b02:000000 6(0)         |
|                       |            |         |        |                |       |local 0653:000000 5(5)         |
|card.selfip.info:55556 |00d 00:00:41|CCcam-s2s|2.1.4   |920ef47b10a914fd|    13 |                               |
|10.99.99.99:12000      |            |CCcam-s2s|        |                |     0 |                               |
+-----------------------+------------+---------+--------+----------------+-------+-------------------------------+`, "\n")
	c := rozeberCCcamServery(r)
	if len(c) != 3 {
		t.Fatalf("%d serverů: %+v", len(c), c)
	}
	if c[0].Nazev != "line.blogsite.org:55556" || c[0].Stav != "CONNECTED" || c[0].Karty != 149 || c[0].Caid != "0B02, 0653" || !strings.Contains(c[0].Info, "00d 00:00:41") {
		t.Errorf("%+v", c[0])
	}
	if c[1].Karty != 13 || c[1].Stav != "CONNECTED" {
		t.Errorf("%+v", c[1])
	}
	if c[2].Stav != "OFFLINE" {
		t.Errorf("%+v", c[2])
	}
}

func TestCCcamSdileni(t *testing.T) {
	r := strings.Split(`Available shares: 4
+-----------------------+---------+----+-----------+-----------------------------------+-------+-----------------------------------------+
| Host                  | Type    |Caid| System    | Providers                         |Uphops | Nodes                                   |
|                       |         |    |           |                                   |Maxdown|                                         |
+-----------------------+---------+----+-----------+-----------------------------------+-------+-----------------------------------------+
|line.blogsite.org:55556|CCcam-s2s| 100|seca       |6a,6d,6b,6c                        |2   1  |a33fcf79109014ff,5238345ad86c6f2f_65     |
|line.blogsite.org:55556|CCcam-s2s| 500|viaccess   |50f00                              |2   1  |a33fcf79109014ff,5238345ad86c6f2f_6a     |
|card.selfip.info:55556 |CCcam-s2s| 500|viaccess   |60200,61200                        |1   1  |920ef47b10a914fd_74                      |
|card.selfip.info:55556 |CCcam-s2s| d97|irdeto     |4                                  |1   0  |920ef47b10a914fd_75                      |`, "\n")
	s, n := rozeberCCcamSdileni(r)
	if n != 4 || len(s) != 3 {
		t.Fatalf("%d %+v", n, s)
	}
	if s[0].Caid != "0100" || s[0].Pocet != 1 || s[1].Caid != "0500" || s[1].Pocet != 2 || s[1].MinHop != 1 || s[2].Caid != "0D97" || s[2].System != "irdeto" {
		t.Errorf("%+v", s)
	}
}

func TestMgcamd(t *testing.T) {
	stat := strings.Split("Mgcamd v1.46 by mixvt (Sep 07 2020) for cardsharing.cc, Mon Nov 30 11:52:40 2026\nmg uptime 00d 00h 00m 11s, service changes: 0, ecm processed: 0, lost cw warnings: 0\n\nNewcamd:\n     Host/port\t\tRecon.\tEmm out\tEcm out\tCw in\tAvg. ecm time\n127.0.0.1     :47827\t1\t0\t5\t5\t180\n10.0.0.9      :15000\t3\t0\t0\t0\t0\n\nBox: uptime = 75709s", "\n")
	share := []string{"newcamd route 0D97:e2stest:127.0.0.1:47827:cardserver EMM OFF online", "newcamd route 0624:x:10.0.0.9:15000:cardserver EMM OFF offline"}
	v, c := rozeberMgcamd(stat, share)
	if v != "mgcamd 1.46" || len(c) != 2 {
		t.Fatalf("%q %+v", v, c)
	}
	if c[0].Nazev != "127.0.0.1:47827" || c[0].Protokol != "newcamd" || c[0].Stav != "CONNECTED" || c[0].Caid != "0D97" || c[0].ECM != "180" || !strings.Contains(c[0].Info, "účet e2stest") || !strings.Contains(c[0].Info, "reconnectů 1") {
		t.Errorf("%+v", c[0])
	}
	if c[1].Stav != "OFFLINE" || c[1].ECM != "" {
		t.Errorf("%+v", c[1])
	}
}

func TestECMInfoBezCW(t *testing.T) {
	p := rozeberECM([]string{"caid: 0x0624", "pid: 0x1B76", "prov: 0x000000", "reader: reader_624", "from: 192.168.1.37:45558", "protocol: cs378x", "hops: 0", "ecm time: 0.126", "cw0: DC 0F 82 6D 02 3C 31 6F", "cw1: BB FC"})
	t.Logf("%+v", p)
	for _, x := range p {
		if strings.Contains(x.Hodnota, "DC 0F") || strings.Contains(x.Hodnota, "BB FC") {
			t.Fatal("řídicí slovo v náhledu")
		}
	}
	if len(p) != 8 || p[7].Klic != "Čas ECM" || p[7].Hodnota != "126 ms" {
		t.Errorf("%+v", p)
	}
	// CCcam: using / address
	q := rozeberECM([]string{"system:     Irdeto", "caid:       0x653", "provider:   Unknown", "provid:     0x000", "pid:        0x1b7d", "using:      CCcam-s2s",
		"address:    line.blogsite.org:55556", "hops:       1", "share:      a33fcf79109014ff_10005", "ecm time:   0.356", "cw0: 01 02"})
	if len(q) != 8 || q[2].Klic != "Provider" || q[2].Hodnota != "0x000" || q[4].Klic != "Protokol" || q[5].Klic != "Odkud" || q[7].Hodnota != "356 ms" {
		t.Errorf("%+v", q)
	}
}

func TestSlucCI(t *testing.T) { // CI_V1
	soub := []CISlot{{Slot: 0, Stav: -1, Tuner: "A", Kanaly: 3}, {Slot: 1, Stav: -1}}
	var en []CISlot
	if err := json.Unmarshal([]byte(`[{"slot":0,"stav":2,"modul":"Irdeto CI+","caid":["0624","0653"],"vice":"auto","pin":true},{"slot":2,"stav":0,"modul":"","caid":[]}]`), &en); err != nil {
		t.Fatal(err)
	}
	r := slucCI(soub, en)
	if len(r) != 3 || r[0].Modul != "Irdeto CI+" || r[0].Tuner != "A" || r[0].Kanaly != 3 || r[0].Stav != 2 || len(r[0].Caid) != 2 || !r[0].Pin {
		t.Errorf("%+v", r)
	}
	if r[1].Stav != -1 || r[2].Slot != 2 || r[2].Stav != 0 {
		t.Errorf("%+v", r)
	}
}
