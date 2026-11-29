package fastscan

import (
	"os"
	"testing"

	"satelit-nastroj/box"
	"satelit-nastroj/prubeh"
)

func TestZivyNastav(t *testing.T) {
	if os.Getenv("SAT_TEST_IP") == "" || os.Getenv("SAT_FS_NASTAV") == "" {
		t.Skip()
	}
	if err := box.Pripoj(os.Getenv("SAT_TEST_IP"), os.Getenv("SAT_TEST_HESLO")); err != nil {
		t.Fatal(err)
	}
	m := map[string]any{}
	Info(m)
	p := &prubeh.Prubeh{}
	if err := Nastav(Volby{Posk: os.Getenv("SAT_FS_NASTAV"), Tuner: "0", HD: false, Cisla: true, NazvyFS: false, Radio: false}, p); err != nil {
		t.Fatal(err, p.Log())
	}
	t.Log(p.Log())
	o, _ := box.Prikaz("grep -E '^config.(plugins.FastScan|misc.fastscan)' /etc/enigma2/settings")
	t.Log(o)
}
