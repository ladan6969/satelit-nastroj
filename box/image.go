package box

import (
	"strings"
	"sync"
)

// OBRAZY_V1 (29. 11. 2026, uživatel: „budeme zapojovat i ostatní img, ne jen atv“) – společné části skriptů, které
// fungují v openATV i OpenPLi (a dalších OE imagech):
//   - OpenPLi nemá /etc/image-version (jen /usr/lib/enigma.info s hodnotami v uvozovkách, starší jen /etc/issue)
//   - OpenPLi nemá připojený /boot – oddíl se soubory STARTUP_N se hledá a připojí jen na chvíli (jako Tools/Multiboot.py)
//   - busybox v OpenPLi neumí zkrácený zápis head s číslem ani head -c (jen head -n N)

// IVInfo: shell funkce ivinfo [kořen] → „distro verze|sestavení“ (prázdné, když image nejde poznat)
const IVInfo = `ivinfo() { _r="$1"; _d=; _v=; _b=
 if [ -f "$_r/etc/image-version" ]; then
  _d=$(grep -h '^distro=' "$_r/etc/image-version" | head -n 1 | cut -d= -f2-)
  _v=$(grep -h '^imageversion=' "$_r/etc/image-version" | head -n 1 | cut -d= -f2-)
  _b=$(grep -hE '^(imagebuild|build)=' "$_r/etc/image-version" | head -n 1 | cut -d= -f2-)
 fi
 # OpenViX má v image-version jen distro – verzi a sestavení doplnit z enigma.info
 if { [ -z "$_d" ] || [ -z "$_v" ]; } && [ -f "$_r/usr/lib/enigma.info" ]; then
  _e="$_r/usr/lib/enigma.info"
  [ -z "$_d" ] && _d=$(sed -n "s/^distro=['\"]\{0,1\}\([^'\"]*\).*/\1/p" "$_e" | head -n 1)
  _v=$(sed -n "s/^imageversion=['\"]\{0,1\}\([^'\"]*\).*/\1/p" "$_e" | head -n 1)
  [ -z "$_b" ] && _b=$(sed -n "s/^imagebuild=['\"]\{0,1\}\([^'\"]*\).*/\1/p" "$_e" | head -n 1)
 fi
 if [ -z "$_d" ] && [ -f "$_r/etc/issue" ]; then
  _i=$(grep -v '^[[:space:]]*$' "$_r/etc/issue" | grep -iv '^welcome' | head -n 1 | sed 's/\\[a-z]//g')
  _d=$(echo $_i | cut -d' ' -f1 | tr 'A-Z' 'a-z'); _v=$(echo $_i | cut -d' ' -f2)
 fi
 [ -n "$_d" ] && echo "$_d $_v|$_b"; }
`

// BootNajdi: nastaví B na složku se soubory STARTUP_N (multiboot). Když /boot připojený není (OpenPLi), zkusí oddíly jako
// OpenPLi a připojí ho na /tmp/e2s-boot (BMNT=1 → na konci BootKonec). rw=1 před voláním = připojit pro zápis.
// Když multiboot nenajde, B=/boot (soubory tam nejsou – skripty to poznají podle chybějícího STARTUP_N).
const BootNajdi = `B=/boot; BMNT=
if ! ls /boot/STARTUP_[0-9]* >/dev/null 2>&1; then
 for d in /dev/block/by-name/bootoptions /dev/block/by-name/startup /dev/mmcblk0p1 /dev/mmcblk1p1 /dev/mmcblk0p3 /dev/mmcblk0p4 /dev/mtdblock2; do
  [ -b "$d" ] || continue
  r=$(readlink -f "$d"); grep -q "^$r / " /proc/mounts && continue
  m=$(grep "^$r " /proc/mounts | head -n 1 | cut -d' ' -f2)
  if [ -n "$m" ]; then ls "$m"/STARTUP_[0-9]* >/dev/null 2>&1 && { B=$m; [ "$rw" = 1 ] && mount -o remount,rw "$m" 2>/dev/null; break; }; continue; fi
  mkdir -p /tmp/e2s-boot
  if [ "$rw" = 1 ]; then mount "$d" /tmp/e2s-boot 2>/dev/null || continue; else mount -o ro "$d" /tmp/e2s-boot 2>/dev/null || continue; fi
  if ls /tmp/e2s-boot/STARTUP_[0-9]* >/dev/null 2>&1; then B=/tmp/e2s-boot; BMNT=1; break; fi
  umount /tmp/e2s-boot 2>/dev/null
 done
fi
`

// BootKonec: odpojit oddíl STARTUP, pokud ho připojil BootNajdi
const BootKonec = `[ "$BMNT" = 1 ] && { sync; umount /tmp/e2s-boot 2>/dev/null; rmdir /tmp/e2s-boot 2>/dev/null; }; true
`

// ImageJmeno: „openpli 9.2“, „openatv 7.5.1“ (prázdné = nejde poznat)
func ImageJmeno() (jmeno, sestaveni string) {
	o, _ := Prikaz(IVInfo + "ivinfo ''")
	o = strings.TrimSpace(o)
	if i := strings.Index(o, "|"); i >= 0 {
		return strings.TrimSpace(o[:i]), strings.TrimSpace(o[i+1:])
	}
	return o, ""
}

// ── profil image (OBRAZ_V1, 29. 11. 2026: „mělo by to na začátku při připojení rozeznat img a podle toho nabízet“) ──

// Obraz: co je v přijímači za image – zjistí se jednou při připojení, okno podle toho nabízí jen to, co do image patří.
type Obraz struct {
	Distro      string `json:"distro"` // openatv, openpli, openvix, openbh, egami… ("" = nejde poznat)
	Verze       string `json:"verze"`
	Nazev       string `json:"nazev"`       // „OpenPLi 9.2“
	Rodina      string `json:"rodina"`      // oea (oe-alliance: openATV, OpenViX, OpenBH…), pli (OpenPLi), "" neznámá
	SoftcamFeed bool   `json:"softcamFeed"` // secret feed oe-alliance patří jen do image oe-alliance
}

var (
	obrazMu  sync.Mutex
	obrazAkt Obraz
)

var nazvyDistro = map[string]string{"openatv": "openATV", "openpli": "OpenPLi", "openvix": "OpenViX", "openbh": "OpenBH",
	"egami": "Egami", "openspa": "OpenSPA", "openhdf": "OpenHDF", "teamblue": "TeamBlue", "opendroid": "OpenDroid",
	"pure2": "PurE2", "openeight": "OpenEight", "satdreamgr": "SatDreamGr", "vti": "VTi", "openvision": "Open Vision"}

var rodinaOEA = map[string]bool{"openatv": true, "openvix": true, "openbh": true, "egami": true, "openspa": true, "openhdf": true,
	"teamblue": true, "opendroid": true, "pure2": true, "openeight": true}

// RozeberObraz: z „distro verze“ (výstup ivinfo) profil image
func RozeberObraz(jmeno string) Obraz {
	d, v, _ := strings.Cut(strings.TrimSpace(jmeno), " ")
	d = strings.ToLower(strings.TrimSpace(d))
	o := Obraz{Distro: d, Verze: strings.TrimSpace(v)}
	switch {
	case d == "openpli":
		o.Rodina = "pli"
	case rodinaOEA[d]:
		o.Rodina = "oea"
	}
	o.SoftcamFeed = o.Rodina == "oea"
	o.Nazev = nazvyDistro[d]
	if o.Nazev == "" && d != "" {
		o.Nazev = d
	}
	if o.Verze != "" {
		o.Nazev = strings.TrimSpace(o.Nazev + " " + o.Verze)
	}
	return o
}

// ZjistiObraz zjistí image připojeného přijímače a zapamatuje si ho (volá se při připojení)
func ZjistiObraz() Obraz {
	jm, _ := ImageJmeno()
	o := RozeberObraz(jm)
	obrazMu.Lock()
	obrazAkt = o
	obrazMu.Unlock()
	return o
}

// AktObraz: image zjištěný při posledním připojení
func AktObraz() Obraz {
	obrazMu.Lock()
	defer obrazMu.Unlock()
	return obrazAkt
}
