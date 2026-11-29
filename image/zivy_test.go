package image

import (
	"os"
	"testing"

	"satelit-nastroj/box"
)

// SAT_TEST_IP=… SAT_TEST_HESLO=… go test -run Zivy ./image (jinak se přeskočí)
func TestZivyMisto(t *testing.T) {
	ip := os.Getenv("SAT_TEST_IP")
	if ip == "" {
		t.Skip("bez SAT_TEST_IP")
	}
	if err := box.Pripoj(ip, os.Getenv("SAT_TEST_HESLO")); err != nil {
		t.Fatal(err)
	}
	p, err := InfoPrijimace()
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("model %s multi %v disky %v RAM %d MB flash %d MB", p.Model, p.Multi, p.Disky, p.RamMB, p.FlashMB)
	for _, vel := range []int64{30 << 20, 126 << 20} {
		ok, txt := mistoPro(&Rozbor{Zdroj: "pc", Velikost: vel}, p)
		t.Logf("%d MB → %v: %s", vel>>20, ok, txt)
	}
}
