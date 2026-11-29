package image

// Nepřipojené flashky (28. 11. 2026, uživatel: „nejde nahrát img, protože nevidí flashku“ – flashka NTFS, image ji
// nepřipojil): připojit do /media/usb… (NTFS – doinstaluje ntfs-3g, exFAT – exfat-fuse). Data na flashce se nemažou
// (uživatel: „nesmí smazat flashku“), formátování program nenabízí. ofgwrite ntfs-3g/exfat-fuse při zápisu nechá běžet.

import (
	"errors"
	"fmt"
	"strings"

	"satelit-nastroj/box"
)

func najdiNep(dev string) (*NepDisk, error) {
	p, err := InfoPrijimace()
	if err != nil {
		return nil, err
	}
	for i := range p.Nepripojene {
		if p.Nepripojene[i].Dev == dev {
			return &p.Nepripojene[i], nil
		}
	}
	return nil, errors.New("taková nepřipojená flashka v přijímači není")
}

// volnyBod: /media/usb, jinak /media/usb2… (prázdná, nepřipojená složka)
const volnyBod = `M=; for x in /media/usb /media/usb2 /media/usb3 /media/usb4; do grep -q " $x " /proc/mounts || { M=$x; break; }; done; [ -n "$M" ] || { echo E2S_BOD; exit 1; }; mkdir -p $M`

// PripojDisk připojí nepřipojenou flashku (NTFS přes ntfs-3g – případně ho doinstaluje).
func PripojDisk(dev string) (string, error) {
	n, err := najdiNep(dev)
	if err != nil {
		return "", err
	}
	var prikaz string
	switch n.Typ {
	case "ntfs":
		prikaz = `command -v ntfs-3g >/dev/null || { opkg update >/dev/null 2>&1; opkg install ntfs-3g >/dev/null 2>&1 || opkg install enigma2-plugin-drivers-ntfs-3g >/dev/null 2>&1; }
command -v ntfs-3g >/dev/null || { echo E2S_NTFS; exit 1; }
` + volnyBod + `; ntfs-3g -o big_writes ` + dev + ` $M 2>&1 && echo "E2S_OK $M"`
	case "vfat", "ext2", "ext3", "ext4":
		prikaz = volnyBod + `; mount -t ` + n.Typ + ` ` + dev + ` $M 2>&1 && echo "E2S_OK $M"`
	case "exfat":
		prikaz = `command -v mount.exfat-fuse >/dev/null || { opkg update >/dev/null 2>&1; opkg install fuse-exfat >/dev/null 2>&1 || opkg install exfat-utils >/dev/null 2>&1; }
command -v mount.exfat-fuse >/dev/null || { echo E2S_EXFAT; exit 1; }
` + volnyBod + `; mount.exfat-fuse ` + dev + ` $M 2>&1 && echo "E2S_OK $M"`
	default:
		return "", fmt.Errorf("formát flashky %q přijímač nezná – připoj ji v počítači a zkontroluj ji", n.Typ)
	}
	o, _ := box.Prikaz(prikaz)
	switch {
	case strings.Contains(o, "E2S_NTFS"):
		return "", errors.New("ovladač NTFS (ntfs-3g) se nepodařilo doinstalovat – zkontroluj internet v přijímači")
	case strings.Contains(o, "E2S_EXFAT"):
		return "", errors.New("ovladač exFAT se nepodařilo doinstalovat – zkontroluj internet v přijímači")
	case strings.Contains(o, "E2S_BOD"):
		return "", errors.New("není volné místo pro připojení (/media/usb…)")
	case !strings.Contains(o, "E2S_OK") && (strings.Contains(o, "chkdsk") || strings.Contains(o, "inconsistent") || strings.Contains(o, "hibernat") || strings.Contains(o, "unclean")):
		// ntfs-3g odmítá poškozený nebo neodpojený NTFS (28. 11.: viper, flashka z Windows) – data se nemažou
		return "", errors.New("souborový systém NTFS na flashce je poškozený nebo nebyl správně odpojen (Windows ho toleruje, přijímač ne). Klikni na Opravit flashku (ntfsfix přímo v přijímači, soubory nemaže), nebo ji zkontroluj ve Windows (chkdsk X: /f). Zatím jsem na flashce nic neměnil")
	case !strings.Contains(o, "E2S_OK"):
		return "", errors.New("flashku nejde připojit: " + box.Zkrat(o))
	}
	m := strings.TrimSpace(o[strings.Index(o, "E2S_OK")+6:])
	return "Flashka je připojená jako " + m + " (data na ní zůstala). Teď jde použít pro nahrání image, zálohy i picony.", nil
}

// OpravDisk: ntfsfix na NTFS flashce (oprava záložní tabulky MFTMirr a žurnálu – stejně jako kontrola disku ve Windows
// u nejčastějších chyb; soubory nemaže) a nové připojení (uživatel 28. 11.: „proč by měla projít kontrolou ve Win? to
// snad jde i tady“)
func OpravDisk(dev string) (string, error) {
	n, err := najdiNep(dev)
	if err != nil {
		return "", err
	}
	if n.Typ != "ntfs" {
		return "", errors.New("opravit jde jen flashku NTFS")
	}
	o, _ := box.Prikaz(`command -v ntfsfix >/dev/null || { opkg update >/dev/null 2>&1; opkg install ntfs-3g-ntfsprogs >/dev/null 2>&1; }
command -v ntfsfix >/dev/null || { echo E2S_CHYBI; exit 1; }
ntfsfix ` + dev + ` 2>&1; echo "E2S_KOD $?"`)
	if strings.Contains(o, "E2S_CHYBI") {
		return "", errors.New("nástroj ntfsfix se nepodařilo doinstalovat (balík ntfs-3g-ntfsprogs) – zkontroluj internet v přijímači")
	}
	vypis := strings.TrimSpace(o[:strings.Index(o, "E2S_KOD")])
	t, err := PripojDisk(dev)
	if err != nil {
		return "", fmt.Errorf("ntfsfix proběhl, ale flashka se pořád nepřipojí. Pokud je to levná flashka s velkou kapacitou, může být falešná (skutečně menší, než hlásí) – ověř ji ve Windows programem H2testw, nebo použij jinou. Výpis ntfsfix: %s", box.Zkrat(vypis))
	}
	return "Flashka je opravená (ntfsfix). " + t, nil
}
