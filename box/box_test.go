package box

import (
	"os"
	"strings"
	"testing"
)

// Zkouška se skutečným přijímačem: SAT_TEST_IP=… SAT_KLIC=… go test ./box (jinak se přeskočí).
func TestPrijimac(t *testing.T) {
	ip := os.Getenv("SAT_TEST_IP")
	if ip == "" {
		t.Skip("bez SAT_TEST_IP")
	}
	if err := Pripoj(ip, os.Getenv("SAT_TEST_HESLO")); err != nil {
		t.Fatal(err)
	}
	if o, err := Prikaz("echo AHOJ"); err != nil || strings.TrimSpace(o) != "AHOJ" {
		t.Fatal(o, err)
	}
	c, err := SFTP()
	if err != nil {
		t.Fatal(err)
	}
	f, err := c.Create("/tmp/e2studio-sftp-test")
	if err != nil {
		t.Fatal(err)
	}
	f.Write([]byte("ok"))
	f.Close()
	if o, _ := Prikaz("cat /tmp/e2studio-sftp-test; rm -f /tmp/e2studio-sftp-test"); o != "ok" {
		t.Fatalf("SFTP zapsalo %q", o)
	}
	if st, err := c.Stat("/etc/enigma2"); err != nil || !st.IsDir() {
		t.Fatal("stat /etc/enigma2", err)
	}
	if !strings.Contains(API("/web/about"), "e2about") {
		t.Fatal("OpenWebif neodpovídá")
	}
}
