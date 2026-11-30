package soubory

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"satelit-nastroj/box"
)

// SAT_TEST_IP=10.10.0.20 SAT_KLIC=~/.ssh/id_ed25519 SAT_SOUBORY=1 go test ./soubory -run Zivy -v
// Na přijímači pracuje jen v /tmp/e2s-zkouska*. Jména jako ve Windows (naWindows) se zkouší i na Linuxu.
func TestZivyKopirovaniJmen(t *testing.T) {
	if os.Getenv("SAT_TEST_IP") == "" || os.Getenv("SAT_SOUBORY") == "" {
		t.Skip()
	}
	if err := box.Pripoj(os.Getenv("SAT_TEST_IP"), os.Getenv("SAT_TEST_HESLO")); err != nil {
		t.Fatal(err)
	}
	naWindows = true
	defer func() { naWindows = false }()
	box.PrikazVstup("rm -rf /tmp/e2s-zkouska /tmp/e2s-zkouska2; mkdir -p /tmp/e2s-zkouska/d && cd /tmp/e2s-zkouska && "+
		"printf x > 'player_api.php?username=davidas' && printf y > 'film: díl*1.ts' && printf z > 'konec.' && "+
		"for i in $(seq 1 400); do printf %s $i > d/s$i.txt; done", nil)
	defer box.PrikazVstup("rm -rf /tmp/e2s-zkouska /tmp/e2s-zkouska2", nil)
	pcC := t.TempDir()
	vid := 0
	hotovo := make(chan bool)
	go func() { // průběh přípravy musí být vidět
		for {
			select {
			case <-hotovo:
				return
			default:
			}
			if s := uloha.Stav(); s["pripravuje"].(bool) {
				vid++
			}
			time.Sleep(5 * time.Millisecond)
		}
	}()
	if err := Kopiruj("box", "pc", []string{"/tmp/e2s-zkouska"}, pcC, false); err != nil {
		t.Fatal(err)
	}
	t0 := time.Now()
	s := cekej2(t)
	close(hotovo)
	t.Logf("stažení %v", time.Since(t0).Round(time.Second))
	if s["chyba"] != "" || s["pocet"] != 403 {
		t.Fatal(s)
	}
	t.Logf("příprava viditelná %d×, %v", vid, s["zprava"])
	for _, j := range []string{"player_api.php？username=davidas", "film： díl＊1.ts", "konec．"} {
		if _, err := os.Stat(filepath.Join(pcC, "e2s-zkouska", j)); err != nil {
			t.Fatal("v počítači chybí", j)
		}
	}
	// zpět do přijímače → původní jména
	if err := Kopiruj("pc", "box", []string{filepath.Join(pcC, "e2s-zkouska")}, "/tmp", false); err != nil && !JeExistuje(err) {
		t.Fatal(err)
	}
	box.PrikazVstup("mv /tmp/e2s-zkouska /tmp/e2s-zkouska-puv 2>/dev/null; true", nil)
	if err := Kopiruj("pc", "box", []string{filepath.Join(pcC, "e2s-zkouska")}, "/tmp", false); err != nil {
		t.Fatal(err)
	}
	t0 = time.Now()
	if s := cekej2(t); s["chyba"] != "" {
		t.Fatal(s)
	} else {
		t.Logf("nahrání do přijímače %v: %v", time.Since(t0).Round(time.Second), s["zprava"])
	}
	out, _ := box.PrikazVstup("cd /tmp/e2s-zkouska && ls -1 | sort | tr '\\n' '|'; ls d | wc -l; rm -rf /tmp/e2s-zkouska-puv", nil)
	if !strings.Contains(out, "film: díl*1.ts|konec.|player_api.php?username=davidas|") || !strings.Contains(out, "400") {
		t.Fatal("v přijímači: ", out)
	}
}

func cekej2(t *testing.T) map[string]any {
	for i := 0; i < 6000; i++ {
		if s := uloha.Stav(); !s["bezi"].(bool) {
			return s
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("kopírování neskončilo")
	return nil
}
