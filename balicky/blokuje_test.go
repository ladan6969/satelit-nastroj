package balicky

import "testing"

// BLOKUJE_V1: stav zákazníka VU+ Uno 4K SE / OpenATV 7.3 – cizí ffmpeg 181 přibil exteplayer3 na verzi 181
const statusBlokuje = `Package: exteplayer3
Version: 181
Depends: libc6 (>= 2.20)
Status: install ok installed
Architecture: cortexa15hf-neon-vfpv4

Package: ffmpeg
Version: 181
Depends: exteplayer3 (= 181), libc6 (>= 2.20)
Status: install user installed
Architecture: cortexa15hf-neon-vfpv4

Package: enigma2-plugin-systemplugins-serviceapp
Version: 0.5+git184+afdd0ca-r2.2.2
Depends: enigma2, exteplayer3, libc6 (>= 2.37)
Status: install ok installed

Package: stary-prehravac
Version: 1.0
Conflicts: exteplayer3
Status: install ok installed

Package: odebrany
Version: 2
Depends: exteplayer3 (<< 100)
Status: deinstall ok not-installed
`

func TestNajdiBlokujici(t *testing.T) {
	bl := najdiBlokujici(statusBlokuje, "exteplayer3")
	if len(bl) != 2 || bl[0].Balik != "ffmpeg" || bl[0].Verze != "181" || bl[0].Proc != "vyžaduje exteplayer3 = 181" ||
		bl[1].Balik != "stary-prehravac" || bl[1].Proc != "vylučuje se s exteplayer3" {
		t.Fatalf("%+v", bl)
	}
	if bl := najdiBlokujici(statusBlokuje, "curl"); len(bl) != 0 {
		t.Fatalf("curl: %+v", bl)
	}
	m := reNevybrano.FindStringSubmatch("opkg_solver_install: Cannot install package exteplayer3.\nNot selecting exteplayer3 67+gitr126+37b1479 as installing it would break existing dependencies.\n")
	if m == nil || m[1] != "exteplayer3" {
		t.Fatalf("%v", m)
	}
	if s := (&chybaBlokuje{Cil: "exteplayer3", Bl: bl}).Error(); s != "opkg skončil chybou – instalaci exteplayer3 brání ffmpeg 181 (vyžaduje exteplayer3 = 181), stary-prehravac 1.0 (vylučuje se s exteplayer3)" {
		t.Fatal(s)
	}
}
