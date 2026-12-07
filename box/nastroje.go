package box

import (
	"errors"
	"strings"
)

// NASTROJE_V1 (29. 11. 2026): image nemají stejné nástroje – OpenPLi 9 nemá sfdisk, mkfs.vfat, mkfs.exfat, fsck.vfat,
// smartctl, bzip2, blockdev ani curl (openATV je má). Funkce, která nástroj potřebuje, si ho tady při první potřebě
// doinstaluje z feedu image. Kandidáti balíků: jména se mezi image liší (exfat-utils × exfatprogs).

type Nastroj struct {
	Prikaz string   // co musí být v PATH
	Baliky []string // balíky, které ho obsahují (zkouší se po řadě, jen ty, které ve feedu jsou)
}

var (
	Sfdisk    = Nastroj{"sfdisk", []string{"util-linux-sfdisk", "util-linux"}}
	MkfsVfat  = Nastroj{"mkfs.vfat", []string{"dosfstools"}}
	FsckVfat  = Nastroj{"fsck.vfat", []string{"dosfstools"}}
	MkfsExfat = Nastroj{"mkfs.exfat", []string{"exfatprogs", "exfat-utils"}}
	FsckExfat = Nastroj{"fsck.exfat", []string{"exfatprogs", "exfat-utils"}}
	Smartctl  = Nastroj{"smartctl", []string{"smartmontools"}}
	Bzip2     = Nastroj{"bzip2", []string{"bzip2"}}
	Curl      = Nastroj{"curl", []string{"curl"}}
	Blockdev  = Nastroj{"blockdev", []string{"util-linux-blockdev", "util-linux"}}
	E2fsck    = Nastroj{"e2fsck", []string{"e2fsprogs-e2fsck", "e2fsprogs"}}
	MkfsExt4  = Nastroj{"mkfs.ext4", []string{"e2fsprogs-mke2fs", "e2fsprogs"}}
)

// Ma: je nástroj v přijímači?
func Ma(n Nastroj) bool {
	o, _ := Prikaz("command -v " + n.Prikaz + " >/dev/null 2>&1 && echo E2S_ANO")
	return strings.Contains(o, "E2S_ANO")
}

// Zajisti: když nástroj chybí, nainstaluje ho z feedu (opkg update jen když seznam balíků chybí nebo je starší než
// hodina). zapis = kam psát, co se děje (může být nil).
func Zajisti(zapis func(string), nastroje ...Nastroj) error {
	for _, n := range nastroje {
		if Ma(n) {
			continue
		}
		if zapis != nil {
			zapis("V přijímači chybí " + n.Prikaz + " – instaluji ho z feedu image…")
		}
		kand := strings.Join(n.Baliky, " ")
		o, _ := Prikaz(CekejNaOpkg + `command -v opkg >/dev/null || { echo E2S_BEZ_OPKG; exit 0; }
s=$(ls -t /var/lib/opkg/lists/* 2>/dev/null | head -n 1); st=999999; [ -n "$s" ] && st=$(( $(date +%s) - $(stat -c %Y "$s") ))
[ $st -gt 3600 ] && opkg update >/dev/null 2>&1
for b in ` + kand + `; do opkg list 2>/dev/null | grep -q "^$b " || continue; opkg install "$b" 2>&1 | tail -n 3; break; done
command -v ` + n.Prikaz + ` >/dev/null 2>&1 && echo E2S_ANO`)
		switch {
		case strings.Contains(o, "E2S_ANO"):
			if zapis != nil {
				zapis(n.Prikaz + " je nainstalovaný.")
			}
		case strings.Contains(o, "E2S_BEZ_OPKG"):
			return errors.New("v přijímači chybí " + n.Prikaz + " a image nemá opkg, kterým by šel doinstalovat")
		default:
			return errors.New("v přijímači chybí " + n.Prikaz + " a z feedu image ho nejde nainstalovat (balík " + n.Baliky[0] + ")")
		}
	}
	return nil
}
