package box

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestPinZjisti(t *testing.T) {
	puv := Prikaz
	defer func() { Prikaz = puv }()
	Prikaz = func(string) (string, error) {
		return "config.ParentalControl.configured=True\nconfig.ParentalControl.servicepin.0=42\nconfig.ParentalControl.retries.servicepin.tries=0\nE2S_OK\n", nil
	}
	p, err := PinZjisti()
	if err != nil || !p.Kanaly || p.Nastaveni || p.Pin != "0042" || p.Pokusy != "0" {
		t.Fatalf("%+v %v", p, err)
	}
	// PIN_VYCHOZI_V1: OpenPLi/ViX .pyc – Tovární nastavení zamčené výchozím; uložená hodnota vyhrává; .py – výchozí ze zdrojáku
	for _, c := range []struct {
		vystup string
		ma     map[string]bool
	}{
		{"E2S_OK\nSEKCE configuration\nSEKCE manufacturer_reset\n", map[string]bool{"configuration": false, "manufacturer_reset": true}},
		{"E2S_OK\nE2S_ATV\nSEKCE manufacturer_reset\n", map[string]bool{"manufacturer_reset": false}},
		{"config.ParentalControl.config_sections.manufacturer_reset=False\nE2S_OK\nSEKCE manufacturer_reset\n", map[string]bool{"manufacturer_reset": false}},
		{"config.ParentalControl.config_sections.configuration=True\nE2S_OK\nSEKCE configuration False\nSEKCE manufacturer_reset True\nSEKCE vixmenu False\n", map[string]bool{"configuration": true, "manufacturer_reset": true, "vixmenu": false}},
	} {
		v := c.vystup
		Prikaz = func(string) (string, error) { return v, nil }
		p, _ := PinZjisti()
		if fmt.Sprint(p.Sekce) != fmt.Sprint(c.ma) {
			t.Errorf("%q → %v", v, p.Sekce)
		}
	}
}

// skript PinZmen pustí místní sh nad zkušebním settings (ZastavGUI/init nahrazené prázdnými příkazy)
func TestPinZmenSkript(t *testing.T) {
	d := t.TempDir()
	os.Setenv("SAT_ETC", d)
	defer os.Unsetenv("SAT_ETC")
	S := filepath.Join(d, "settings")
	zaklad := "config.av.x=1\nconfig.ParentalControl.configured=True\nconfig.ParentalControl.setuppinactive=True\nconfig.ParentalControl.servicepin.0=1234\nconfig.ParentalControl.retries.servicepin.tries=0\nconfig.ParentalControl.age=12\n"
	puv := Prikaz
	defer func() { Prikaz = puv }()
	Prikaz = func(c string) (string, error) { return "", nil }
	spust := func(co, pin string) string {
		os.WriteFile(S, []byte(zaklad), 0o644)
		bin := t.TempDir()
		for _, n := range []string{"init", "pidof"} {
			os.WriteFile(filepath.Join(bin, n), []byte("#!/bin/sh\n[ \"$0\" != \"${0%pidof}\" ] && exit 1; exit 0\n"), 0o755)
		}
		puvV := pinPrikaz
		defer func() { pinPrikaz = puvV }()
		pinPrikaz = func(c string, vstup string) string {
			cmd := exec.Command("sh", "-c", strings.ReplaceAll(c, "/tmp/e2s-pin-radky", filepath.Join(d, "radky")))
			cmd.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"))
			cmd.Stdin = strings.NewReader(vstup)
			o, _ := cmd.CombinedOutput()
			return string(o)
		}
		if err := PinZmen(co, pin); err != nil {
			t.Fatal(err)
		}
		b, _ := os.ReadFile(S)
		return string(b)
	}
	if v := spust("vypnout", ""); v != "config.av.x=1\nconfig.ParentalControl.age=12\n" {
		t.Fatalf("vypnout: %q", v)
	}
	if v := spust("novy", "0815"); !strings.Contains(v, "configured=True") || !strings.Contains(v, "servicepin.0=815\n") || strings.Contains(v, "1234") || strings.Contains(v, "retries") {
		t.Fatalf("novy: %q", v)
	}
	if err := PinZmen("novy", "0000"); err == nil {
		t.Fatal("0000 projel")
	}
	// openATV 7.5 ukládá i setuppin (jiné jméno servicepin[0]) – nový PIN ho musí smazat, jinak by starý PIN zůstal
	zaklad += "config.ParentalControl.setuppin=1234\n"
	if v := spust("novy", "0815"); strings.Contains(v, "setuppin=") {
		t.Fatalf("setuppin zůstal: %q", v)
	}
	// PIN_SEKCE_V1: jen zámek nastavení (kanály ne), vybrané části menu, PIN beze změny
	nastav := func(kan, nas bool, sek map[string]bool, pin string) (string, error) {
		os.WriteFile(S, []byte(zaklad+"config.ParentalControl.config_sections.main_menu=True\n"), 0o644)
		puvV := pinPrikaz
		defer func() { pinPrikaz = puvV }()
		bin := t.TempDir() // init/pidof jen jako zkušební příkazy – nikdy skutečné init počítače
		for _, n := range []string{"init", "pidof"} {
			os.WriteFile(filepath.Join(bin, n), []byte("#!/bin/sh\n[ \"$0\" != \"${0%pidof}\" ] && exit 1; exit 0\n"), 0o755)
		}
		pinPrikaz = func(c string, vstup string) string {
			cmd := exec.Command("sh", "-c", strings.ReplaceAll(c, "/tmp/e2s-pin-radky", filepath.Join(d, "radky")))
			cmd.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"))
			cmd.Stdin = strings.NewReader(vstup)
			o, _ := cmd.CombinedOutput()
			return string(o)
		}
		Prikaz = func(string) (string, error) { return "config.ParentalControl.servicepin.0=1234\nE2S_OK\n", nil }
		err := PinNastav(kan, nas, sek, pin)
		b, _ := os.ReadFile(S)
		return string(b), err
	}
	v, err := nastav(false, true, map[string]bool{"configuration": true, "main_menu": false, "software_update": true}, "")
	if err != nil || !strings.Contains(v, "configured=False\n") || !strings.Contains(v, "setuppinactive=True\n") || !strings.Contains(v, "config_sections.configuration=True\n") ||
		!strings.Contains(v, "config_sections.main_menu=False\n") || strings.Count(v, "main_menu") != 1 || !strings.Contains(v, "servicepin.0=1234") {
		t.Fatalf("jen nastavení: %q %v", v, err)
	}
	if _, err := nastav(false, true, map[string]bool{"configuration": false}, ""); err == nil {
		t.Fatal("zámek menu bez vybraných částí prošel")
	}
}

func TestNavodHeslo(t *testing.T) {
	o := obrazZAbout([]byte("<e2about><e2distroversion>openvix</e2distroversion><e2imageversion>6.9.007</e2imageversion></e2about>"))
	if o.Nazev != "OpenViX 6.9.007" {
		t.Fatalf("%+v", o)
	}
	for _, c := range []struct {
		o  Obraz
		ma string
	}{{o, "Síť → Heslo"}, {RozeberObraz("openatv 7.5"), "Nastavení hesla"}, {RozeberObraz("openpli 9.2"), "Změnit heslo"}, {Obraz{}, "OpenPLi:"}} {
		n := Navod(c.o)
		if !strings.Contains(strings.Join(n.Kroky, "\n"), c.ma) {
			t.Errorf("%s: %v", c.o.Distro, n.Kroky)
		}
	}
}
