package fastscan

import (
	"os"
	"testing"
	"time"

	"satelit-nastroj/box"
	"satelit-nastroj/prubeh"
)

func TestZivyPomocnik(t *testing.T) {
	if os.Getenv("SAT_TEST_IP") == "" || os.Getenv("SAT_POMOCNIK") == "" {
		t.Skip()
	}
	if err := box.Pripoj(os.Getenv("SAT_TEST_IP"), os.Getenv("SAT_TEST_HESLO")); err != nil {
		t.Fatal(err)
	}
	t0 := time.Now()
	if err := box.InstalujPomocnika(); err != nil {
		t.Fatal(err)
	}
	ok, v := box.Pomocnik()
	t.Logf("instalace %.0f s, běží %v verze %q", time.Since(t0).Seconds(), ok, v)
	if !ok {
		t.Fatal("pomocník neběží")
	}
	o, _ := box.PomocnikPrikaz("nahrava", 3*time.Second)
	t.Log("nahrává:", o, " nahrava()", box.Nahrava())
	t.Log("reload:", box.NactiSeznam("2"))
	if os.Getenv("SAT_POMOCNIK") == "fs" {
		p := &prubeh.Prubeh{}
		t1 := time.Now()
		Spust(p)
		t.Logf("Fast Scan %.0f s: %v", time.Since(t1).Seconds(), p.Log())
	}
}
