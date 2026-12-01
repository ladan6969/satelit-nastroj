package soubory

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func cekej(t *testing.T) map[string]any {
	t.Helper()
	for i := 0; i < 200; i++ {
		s := uloha.Stav()
		if !s["bezi"].(bool) {
			return s
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("kopírování neskončilo")
	return nil
}

func TestKopirovaniSlozky(t *testing.T) {
	z, c := t.TempDir(), t.TempDir()
	os.MkdirAll(filepath.Join(z, "oscam", "pod"), 0o755)
	os.WriteFile(filepath.Join(z, "oscam", "oscam.conf"), []byte("[global]\n"), 0o644)
	os.WriteFile(filepath.Join(z, "oscam", "pod", "a.txt"), []byte("abc"), 0o644)
	if err := Kopiruj("pc", "pc", []string{filepath.Join(z, "oscam")}, c, false); err != nil {
		t.Fatal(err)
	}
	if s := cekej(t); s["chyba"] != "" || s["pocet"] != 2 || s["hotovo"] != int64(12) {
		t.Fatal(s)
	}
	if b, _ := os.ReadFile(filepath.Join(c, "oscam", "pod", "a.txt")); string(b) != "abc" {
		t.Fatal("obsah")
	}
	if _, err := os.Stat(filepath.Join(c, "oscam", "oscam.conf"+castecny)); !os.IsNotExist(err) {
		t.Fatal("dočasný soubor zůstal")
	}
	// podruhé: soubory existují → dotaz na přepsání, nic se nespustí
	err := Kopiruj("pc", "pc", []string{filepath.Join(z, "oscam")}, c, false)
	if !JeExistuje(err) {
		t.Fatal("má se ptát na přepsání", err)
	}
	os.WriteFile(filepath.Join(z, "oscam", "pod", "a.txt"), []byte("nové"), 0o644)
	if err := Kopiruj("pc", "pc", []string{filepath.Join(z, "oscam")}, c, true); err != nil {
		t.Fatal(err)
	}
	cekej(t)
	if b, _ := os.ReadFile(filepath.Join(c, "oscam", "pod", "a.txt")); string(b) != "nové" {
		t.Fatal("nepřepsáno")
	}
}

func TestSeznamATextAMazani(t *testing.T) {
	d := t.TempDir()
	os.WriteFile(filepath.Join(d, "b.txt"), []byte("x"), 0o644)
	os.Mkdir(filepath.Join(d, "A"), 0o755)
	v, err := Seznam("pc", d)
	if err != nil || len(v.Polozky) != 2 || !v.Polozky[0].Slozka || v.Polozky[1].Jmeno != "b.txt" {
		t.Fatal(v, err)
	}
	if err := UlozText("pc", filepath.Join(d, "b.txt"), "ahoj\n"); err != nil {
		t.Fatal(err)
	}
	if s, err := CtiText("pc", filepath.Join(d, "b.txt")); err != nil || s != "ahoj\n" {
		t.Fatal(s, err)
	}
	os.WriteFile(filepath.Join(d, "bin"), []byte{1, 0, 2}, 0o644)
	if _, err := CtiText("pc", filepath.Join(d, "bin")); err == nil {
		t.Fatal("binární soubor se nemá otevřít")
	}
	if err := Prejmenuj("pc", filepath.Join(d, "b.txt"), "../x"); err == nil {
		t.Fatal("jméno s cestou")
	}
	if err := Prejmenuj("pc", filepath.Join(d, "b.txt"), "c.txt"); err != nil {
		t.Fatal(err)
	}
	if err := Smaz("pc", []string{filepath.Join(d, "A"), filepath.Join(d, "c.txt")}); err != nil {
		t.Fatal(err)
	}
	if err := Smaz("box", []string{"/etc/enigma2"}); err == nil {
		t.Fatal("systémová složka se nesmí smazat")
	}
}

func TestJmenaWindows(t *testing.T) {
	for _, j := range []string{"player_api.php?username=davidas", `a:b*c"d<e>f|g\h`, "konec.", "film - díl 1: začátek.ts", "obyčejný.txt"} {
		w := jmenoProWindows(j)
		if strings.ContainsAny(w, `<>:"|?*\`) || strings.HasSuffix(w, ".") {
			t.Fatalf("%q → %q je pro Windows neplatné", j, w)
		}
		if z := jmenoZWindows(w); z != j {
			t.Fatalf("%q → %q → %q (nevrátilo se)", j, w, z)
		}
	}
	if w := jmenoProWindows("aux.conf"); w != "_aux.conf" {
		t.Fatal(w)
	}
}

func TestChybaNezastaviKopirovani(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root přečte i soubor bez práv")
	}
	z, c := t.TempDir(), t.TempDir()
	os.MkdirAll(filepath.Join(z, "d"), 0o755)
	os.WriteFile(filepath.Join(z, "d", "a.txt"), []byte("a"), 0o644)
	os.WriteFile(filepath.Join(z, "d", "b.txt"), []byte("b"), 0o000) // nejde přečíst
	os.WriteFile(filepath.Join(z, "d", "c.txt"), []byte("c"), 0o644)
	if err := Kopiruj("pc", "pc", []string{filepath.Join(z, "d")}, c, false); err != nil {
		t.Fatal(err)
	}
	s := cekej(t)
	if s["pocet"] != 2 || !strings.Contains(s["chyba"].(string), "Zkopírováno 2 z 3") || !strings.Contains(s["chyba"].(string), "b.txt") {
		t.Fatal(s)
	}
	if _, err := os.Stat(filepath.Join(c, "d", "c.txt")); err != nil {
		t.Fatal("po chybě se nepokračovalo")
	}
}

func TestNahledObrazku(t *testing.T) { // NAHLED_OBR_V1
	for p, cek := range map[string]string{"a.PNG": "image/png", "/x/y.jpeg": "image/jpeg", "b.webp": "image/webp", "c.svg": "", "d.txt": "", "bez": ""} {
		if g := TypObrazku(p); g != cek {
			t.Errorf("%s: %q", p, g)
		}
	}
	d := t.TempDir()
	png := filepath.Join(d, "p.png")
	os.WriteFile(png, []byte("\x89PNG\r\n\x1a\nxx"), 0o644)
	b, typ, err := CtiObrazek("pc", png)
	if err != nil || typ != "image/png" || len(b) != 10 {
		t.Fatal(len(b), typ, err)
	}
	if _, _, err := CtiObrazek("pc", filepath.Join(d, "a.svg")); err == nil {
		t.Error("svg nesmí")
	}
	if _, _, err := CtiObrazek("pc", d+string(os.PathSeparator)+"neni.png"); err == nil {
		t.Error("neexistující")
	}
}
