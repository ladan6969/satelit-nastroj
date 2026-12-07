package balicky

import (
	"os"
	"strings"
	"testing"

	"satelit-nastroj/box"
)

// SAT_TEST_IP=… SAT_TEST_HESLO=… go test -run Zivy ./balicky (jinak se přeskočí); záloha a obnova softcamu tam a zpět
func TestZivyZalohaEmu(t *testing.T) {
	ip := os.Getenv("SAT_TEST_IP")
	if ip == "" {
		t.Skip("bez SAT_TEST_IP")
	}
	if err := box.Pripoj(ip, os.Getenv("SAT_TEST_HESLO")); err != nil {
		t.Fatal(err)
	}
	data, jm, err := ZalohaEmu()
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%s: %d B", jm, len(data))
	if os.Getenv("SAT_TEST_OBNOVA") == "" {
		return
	}
	pred, _ := box.Prikaz(`cd /etc/tuxbox/config && find . -type f ! -name '*.pred-e2studio' -exec md5sum {} + | sort`)
	txt, err := ObnovEmu(data, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Log(txt)
	po, _ := box.Prikaz(`cd /etc/tuxbox/config && find . -type f ! -name '*.pred-e2studio' -exec md5sum {} + | sort`)
	if strings.TrimSpace(pred) != strings.TrimSpace(po) {
		t.Fatalf("obsah se změnil:\n%s\n---\n%s", pred, po)
	}
}
