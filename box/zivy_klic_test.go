package box

import (
	"os"
	"testing"

	"golang.org/x/crypto/ssh"
)

// SAT_TEST_IP=… SAT_SSH_CIL=… SAT_KLIC=… SAT_KLIC_PC=/tmp/x go test -run ZivyKlic ./box – uloží klíč programu, ověří
// přihlášení jen klíčem a klíč zase odebere; přečte stav PINu (nic nemění)
func TestZivyKlic(t *testing.T) {
	ip := os.Getenv("SAT_TEST_IP")
	if ip == "" || os.Getenv("SAT_KLIC_PC") == "" {
		t.Skip()
	}
	if err := Pripoj(ip, os.Getenv("SAT_TEST_HESLO")); err != nil {
		t.Fatal(err)
	}
	bezHesla := false // přijímač s prázdným heslem pustí i bez klíče (dropbear -B) – přihlášení klíčem pak nejde odlišit
	if k, err := ssh.Dial("tcp", os.Getenv("SAT_SSH_CIL"), &ssh.ClientConfig{User: "root", HostKeyCallback: ssh.InsecureIgnoreHostKey()}); err == nil {
		k.Close()
		bezHesla = true
		t.Log("přijímač pustí roota bez hesla")
	}
	if KlicVPrijimaci() {
		t.Fatal("klíč už v přijímači je – zkouška by ho na konci smazala")
	}
	if err := UlozKlic(); err != nil {
		t.Fatal(err)
	}
	if !KlicVPrijimaci() {
		t.Fatal("po uložení klíč v přijímači není")
	}
	k, err := vytoc(ip, "", true, false)
	if err != nil {
		t.Fatal("přihlášení jen klíčem:", err)
	}
	k.Close()
	if err := UlozKlic(); err != nil { // podruhé nesmí přidat řádek navíc
		t.Fatal(err)
	}
	o, _ := Prikaz(klicSkript + `grep -c e2studio "$A"`)
	t.Log("řádků s e2studio:", o)
	p, err := PinZjisti()
	t.Logf("PIN: %+v %v", p, err)
	if err := OdeberKlic(); err != nil {
		t.Fatal(err)
	}
	if KlicVPrijimaci() {
		t.Fatal("po odebrání klíč v přijímači zůstal")
	}
	if k, err := vytoc(ip, "", true, false); err == nil && !bezHesla {
		k.Close()
		t.Fatal("po odebrání se pořád jde přihlásit klíčem")
	}
}
