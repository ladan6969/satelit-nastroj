package main

import (
	"strings"
	"testing"
	"time"
)

func sim(t *testing.T, standby, zmena, nahrava bool) ([]string, *Prubeh) {
	return simP(t, standby, zmena, nahrava, false)
}

// simP: přijímač po newstate=5 usne a po newstate=4 se probudí; probudit=true – během čekání ho někdo probudí
func simP(t *testing.T, standby, zmena, nahrava, probudit bool) ([]string, *Prubeh) {
	cas := int64(1000)
	kol, dotazy := 0, 0
	var vol []string
	puvP, puvS := prikaz, spani
	defer func() { prikaz, spani = puvP, puvS }()
	spani = func(time.Duration) {}
	prikaz = func(c string) (string, error) {
		switch {
		case strings.Contains(c, "timerlist"):
			if nahrava {
				return "<e2state>2</e2state>", nil
			}
			return "", nil
		case strings.Contains(c, "powerstate?newstate"):
			vol = append(vol, c[strings.Index(c, "newstate="):strings.Index(c, "newstate=")+10])
			standby = strings.Contains(c, "newstate=5")
			return "", nil
		case strings.Contains(c, "/api/powerstate"):
			if dotazy++; probudit && dotazy > 2 {
				standby = false
			}
			if standby {
				return `{"instandby": true}`, nil
			}
			return `{"instandby": false}`, nil
		case strings.Contains(c, "stat -c"):
			kol++
			if zmena && kol > 3 {
				cas = 2000
			}
			return "1000\n" + strings.Repeat("", 0) + itoa(cas), nil
		}
		return "", nil
	}
	p := &Prubeh{}
	fastScan(p)
	return vol, p
}
func itoa(n int64) string { return time.Unix(n, 0).UTC().Format("") + fmtI(n) }
func fmtI(n int64) string {
	if n == 2000 {
		return "2000"
	}
	return "1000"
}
func TestFS(t *testing.T) {
	v, p := sim(t, false, true, false)
	if strings.Join(v, ",") != "newstate=5,newstate=4" || !strings.Contains(p.Log[0], "proběhl") {
		t.Fatal(v, p.Log)
	}
	v, p = sim(t, true, true, false)
	if strings.Join(v, ",") != "newstate=4,newstate=5" {
		t.Fatal("spici", v, p.Log)
	}
	v, p = sim(t, false, false, false)
	if strings.Join(v, ",") != "newstate=5,newstate=4" || !strings.Contains(p.Log[0], "neproběhl") {
		t.Fatal("bez", v, p.Log)
	}
	v, p = sim(t, false, true, true)
	if len(v) != 0 || !strings.Contains(p.Log[0], "nahrává") {
		t.Fatal("nahravani", v, p.Log)
	}
	v, p = simP(t, false, false, false, true) // probuzen během čekání: hned konec, nebudit znovu
	if strings.Join(v, ",") != "newstate=5" || !strings.Contains(p.Log[0], "probudil") {
		t.Fatal("probuzeni", v, p.Log)
	}
}

func TestInstal(t *testing.T) {
	var vol []string
	puvP, puvS := prikaz, spani
	defer func() { prikaz, spani = puvP, puvS }()
	spani = func(time.Duration) {}
	prikaz = func(c string) (string, error) {
		vol = append(vol, c)
		switch {
		case strings.Contains(c, "cut -d. -f3"):
			return "1\n", nil
		case strings.Contains(c, "opkg install"):
			return "Configuring\n1\n", nil
		case strings.Contains(c, "/web/about"):
			return "<e2about>", nil
		}
		return "", nil
	}
	p := &Prubeh{}
	if err := instalujFS("sk", p); err != nil {
		t.Fatal(err)
	}
	s := strings.Join(vol, "\n")
	for _, x := range []string{"init 4", "('1', 'Skylink Slovak Republic', True, True, False, False)", "provider=31", "FastScan.tuner=1", "init 3"} {
		if !strings.Contains(s, x) {
			t.Fatal("chybi", x, s)
		}
	}
	if strings.Index(s, "opkg install") > strings.Index(s, "init 4") || strings.Index(s, "init 4") > strings.Index(s, "init 3") {
		t.Fatal("poradi")
	}
	prikaz = func(c string) (string, error) {
		if strings.Contains(c, "cut -d. -f3") {
			return "", nil
		}
		return "", nil
	}
	if err := instalujFS("cz", &Prubeh{}); err == nil || !strings.Contains(err.Error(), "23,5") {
		t.Fatal("bez 23,5", err)
	}
}

func TestSrvid2(t *testing.T) {
	v := string(naSrvid2([]byte("# hlava\n\n0B00,0624:0302|Canal+|Nat Geo HD|\n0624:100D|Canal+|(18+) Hustler TV CZ|TV|popis\n0500@051910:3392|M7|Prima HD\nblbost\n")))
	c := "# hlava\n\n0302:0B00,0624|Nat Geo HD|||Canal+\n100D:0624|(18+) Hustler TV CZ|TV|popis|Canal+\n3392:0500@051910|Prima HD|||M7\n"
	if v != c {
		t.Fatalf("%q", v)
	}
}
