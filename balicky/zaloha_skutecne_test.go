package balicky

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// SAT_ZALOHY=<složka se zálohami přijímače> go test ./balicky -run Skutecne -v – rozbor skutečných záloh (nic se nezapisuje)
func TestZalohySkutecne(t *testing.T) {
	dir := os.Getenv("SAT_ZALOHY")
	if dir == "" {
		t.Skip("bez SAT_ZALOHY")
	}
	soub, _ := filepath.Glob(filepath.Join(dir, "*"))
	for _, f := range soub {
		fh, _ := os.Open(f)
		st, _ := fh.Stat()
		t0 := time.Now()
		s, err := rozeberZalohu(func(cb func(polozkaArchivu) error) error { return projdiArchiv(fh, st.Size(), cb) }, []string{"/etc/tuxbox/config", "/usr/keys"}, cilPozdeji)
		fh.Close()
		t.Logf("== %s (%d B, %v): %v, přeskočeno %d", filepath.Base(f), st.Size(), time.Since(t0).Round(time.Millisecond), err, len(preskocenoObnova))
		for _, x := range s {
			ok, why := kontrolaBin(x, "armv7l")
			if !x.bin {
				ok, why = true, ""
			}
			t.Logf("   %-62s %7d bin=%v %v %s", x.cesta, len(x.data), x.bin, ok, why)
		}
	}
}
