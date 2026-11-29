// Package presun: uvolnění vnitřní paměti (flash) přesunem velkých složek na disk/USB s odkazem na původním místě
// (28. 11. 2026, uživatel: „možnost uvolnit rom linkem na sd/usb přesunutím souborů – takový plugin už existuje“).
// Na rozdíl od pluginu FlashExpander (celé /usr na USB, vše nebo nic) jde o jednotlivé složky a JEN takové, bez kterých
// Enigma2 vždy naběhne (uživatel: „jen tam, kde je to bezpečné pro náběh e2 – extension atd.“): pluginy z Extensions
// (chybějící cíl odkazu načítání pluginů přeskočí – os.path.isdir) a picony. Skiny, SystemPlugins, OpenWebif ani nic
// dalšího ze systému se nenabízí. Kopie leží v <disk>/e2studio-presun/<původní cesta>, na původním místě je odkaz;
// „Vrátit“ zkopíruje složku zpět do flash a odkaz odstraní.
package presun

import (
	"errors"
	"fmt"
	"path"
	"sort"
	"strconv"
	"strings"

	"satelit-nastroj/box"
	"satelit-nastroj/prubeh"
)

var Uloha = &prubeh.Prubeh{}

const Slozka = "e2studio-presun"

type Polozka struct {
	Cesta string `json:"cesta"`
	Nazev string `json:"nazev"`
	Druh  string `json:"druh"` // plugin | picony
	KB    int64  `json:"kb"`
	Kam   string `json:"kam,omitempty"` // přesunuto: kam vede odkaz
	Chybi bool   `json:"chybi,omitempty"`
	Pozor string `json:"pozor,omitempty"`
}

type Disk struct {
	Cesta   string `json:"cesta"`
	Typ     string `json:"typ"`
	VolnoKB int64  `json:"volnoKB"`
	Linux   bool   `json:"linux"` // umí odkazy a práva (ext4…) – nutné pro pluginy
}

type Stav struct {
	FlashKB int64     `json:"flashKB"`
	ObsazKB int64     `json:"obsazKB"`
	VolnoKB int64     `json:"volnoKB"`
	Polozky []Polozka `json:"polozky"`
	Disky   []Disk    `json:"disky"`
}

const ext = "/usr/lib/enigma2/python/Plugins/Extensions"
const share = "/usr/share/enigma2"

// nenabízet: náš program potřebuje OpenWebif; ostatní jsou součást image
var chranene = map[string]bool{"OpenWebif": true}

// R| = pluginy, na které odkazuje samotný systém (Components, Screens…) nebo některý skin – ty musí zůstat ve vnitřní
// paměti (např. MyMetrixLite u skinu MetrixHD, AutoTimer, EnhancedMovieCenter), aby GUI vždy naběhlo
const stavSkript = `df -k / | tail -1 | awk '{print "flash="$2"|"$3"|"$4}'
grep -raohE "Plugins[./]Extensions[./][A-Za-z0-9_]+" /usr/lib/enigma2/python/Components /usr/lib/enigma2/python/Screens /usr/lib/enigma2/python/Tools /usr/lib/enigma2/python/*.py* /usr/share/enigma2/*/*.xml /usr/share/enigma2/*.xml 2>/dev/null | sed -E 's/.*Extensions[./]/R|/' | sort -u
for d in ` + ext + `/* ` + share + `/picon; do
 [ -d "$d" ] || [ -L "$d" ] || continue
 if [ -L "$d" ]; then k=$(readlink "$d"); s=$(du -sk "$k" 2>/dev/null | cut -f1); [ -d "$k" ] || s=-1; echo "L|$d|$k|$s"
 else echo "D|$d|$(du -sk "$d" 2>/dev/null | cut -f1)"; fi
done
while read -r dev mp typ rest; do case "$mp" in /media/autofs*|/media/net*) ;; /media/*) case "$dev" in /dev/*) echo "M|$mp|$typ|$(df -k "$mp" | tail -1 | awk '{print $(NF-2)}')";; esac;; esac; done < /proc/mounts
true`

var linuxFS = map[string]bool{"ext2": true, "ext3": true, "ext4": true, "f2fs": true, "xfs": true, "btrfs": true, "jfs": true}

func Zjisti() (*Stav, error) {
	o, err := box.Prikaz(stavSkript)
	if err != nil && o == "" {
		return nil, errors.New("přijímač neodpovídá")
	}
	s := &Stav{Polozky: []Polozka{}, Disky: []Disk{}}
	pouziva := map[string]bool{}
	for _, r := range strings.Split(o, "\n") {
		if v, ok := strings.CutPrefix(strings.TrimSpace(r), "R|"); ok {
			pouziva[v] = true
		}
	}
	for _, r := range strings.Split(o, "\n") {
		r = strings.TrimSpace(r)
		if v, ok := strings.CutPrefix(r, "flash="); ok {
			f := strings.Split(v, "|")
			if len(f) == 3 {
				s.FlashKB, s.ObsazKB, s.VolnoKB = cislo(f[0]), cislo(f[1]), cislo(f[2])
			}
			continue
		}
		f := strings.Split(r, "|")
		switch {
		case len(f) == 4 && f[0] == "M" && f[2] != "autofs" && f[2] != "tmpfs":
			s.Disky = append(s.Disky, Disk{Cesta: f[1], Typ: f[2], VolnoKB: cislo(f[3]), Linux: linuxFS[f[2]]})
		case len(f) == 4 && f[0] == "L":
			if !strings.Contains(f[2], "/"+Slozka+"/") {
				continue // odkaz, který neudělal tento program – nesahat
			}
			p := polozka(f[1])
			p.Kam, p.KB, p.Chybi = f[2], cislo(f[3]), f[3] == "-1"
			s.Polozky = append(s.Polozky, p)
		case len(f) == 3 && f[0] == "D":
			p := polozka(f[1])
			if chranene[p.Nazev] || pouziva[p.Nazev] {
				continue
			}
			p.KB = cislo(f[2])
			if p.KB < 1024 {
				continue
			}
			s.Polozky = append(s.Polozky, p)
		}
	}
	sort.SliceStable(s.Polozky, func(i, j int) bool {
		if (s.Polozky[i].Kam == "") != (s.Polozky[j].Kam == "") {
			return s.Polozky[i].Kam != ""
		}
		return s.Polozky[i].KB > s.Polozky[j].KB
	})
	return s, nil
}

func polozka(c string) Polozka {
	p := Polozka{Cesta: c, Nazev: path.Base(c), Druh: "plugin"}
	if c == share+"/picon" {
		p.Druh = "picony"
	}
	if p.Druh == "plugin" {
		p.Pozor = "Po přesunu restartuj GUI. Bez připojeného disku se plugin nenačte."
	}
	return p
}

func cislo(s string) int64 { n, _ := strconv.ParseInt(strings.TrimSpace(s), 10, 64); return n }

// povolena: jen složky, které Zjisti nabízí (žádné libovolné cesty z okna)
func povolena(c string) (*Polozka, *Stav, error) {
	s, err := Zjisti()
	if err != nil {
		return nil, nil, err
	}
	for i := range s.Polozky {
		if s.Polozky[i].Cesta == c {
			return &s.Polozky[i], s, nil
		}
	}
	return nil, nil, errors.New("tuto složku přesouvat nejde")
}

// Presun zkopíruje složku na disk, ověří kopii a nahradí původní složku odkazem. Cesta "*" = všechny nabízené
// (uživatel: „nebo pak přesunout komplet“) – postupně, při chybě se skončí a už přesunuté zůstanou přesunuté.
func Presun(c, disk string) error {
	if c == "*" {
		return presunVse(disk)
	}
	p, s, err := povolena(c)
	if err != nil {
		return err
	}
	if p.Kam != "" {
		return errors.New("složka už je přesunutá")
	}
	if _, err := kontrolaDisku(s, disk, []Polozka{*p}); err != nil {
		return err
	}
	if !Uloha.Zacni() {
		return errors.New("jiný přesun ještě běží")
	}
	go func() { Uloha.Konec(presun(*p, disk, Uloha)) }()
	return nil
}

func presunVse(disk string) error {
	s, err := Zjisti()
	if err != nil {
		return err
	}
	var co []Polozka
	for _, p := range s.Polozky {
		if p.Kam == "" {
			co = append(co, p)
		}
	}
	if len(co) == 0 {
		return errors.New("není co přesouvat")
	}
	d, err := kontrolaDisku(s, disk, nil)
	if err != nil {
		return err
	}
	if !d.Linux { // na FAT/exFAT jen picony
		var jen []Polozka
		for _, p := range co {
			if p.Druh == "picony" {
				jen = append(jen, p)
			}
		}
		if len(jen) == 0 {
			return fmt.Errorf("%s je naformátovaný jako %s – pluginy na něj přesunout nejde (neumí odkazy a práva souborů). Naformátuj ho v přijímači na ext4", disk, d.Typ)
		}
		co = jen
	}
	if _, err := kontrolaDisku(s, disk, co); err != nil {
		return err
	}
	if !Uloha.Zacni() {
		return errors.New("jiný přesun ještě běží")
	}
	go func() {
		var kb int64
		for i, p := range co {
			Uloha.Krok(fmt.Sprintf("Přesouvám %d/%d: %s (%d MB)…", i+1, len(co), p.Nazev, p.KB/1024), 5+90*i/len(co))
			if err := presun(p, disk, Uloha); err != nil {
				Uloha.Konec(fmt.Errorf("%s: %v (předchozí položky zůstaly přesunuté)", p.Nazev, err))
				return
			}
			kb += p.KB
		}
		Uloha.Zapis(fmt.Sprintf("Hotovo: přesunuto %d položek, ve vnitřní paměti uvolněno asi %d MB. Pluginy se z nového místa načtou po restartu GUI.", len(co), kb/1024))
		Uloha.Konec(nil)
	}()
	return nil
}

// kontrolaDisku: disk existuje, umí to, co se na něj přesouvá, a vejde se tam (co == nil: jen existence)
func kontrolaDisku(s *Stav, disk string, co []Polozka) (*Disk, error) {
	var d *Disk
	for i := range s.Disky {
		if s.Disky[i].Cesta == disk {
			d = &s.Disky[i]
		}
	}
	if d == nil || !box.PlatnaSlozka(disk) {
		return nil, errors.New("vyber disk nebo USB")
	}
	if co == nil {
		return d, nil
	}
	var kb int64
	for _, p := range co {
		if !d.Linux && p.Druh != "picony" {
			return nil, fmt.Errorf("%s je naformátovaný jako %s – ten neumí odkazy a práva souborů, které pluginy potřebují. Přesunout na něj jde jen picony; pro pluginy ho naformátuj v přijímači na ext4", disk, d.Typ)
		}
		kb += p.KB
	}
	if d.VolnoKB < kb+50*1024 {
		return nil, fmt.Errorf("na %s není dost místa (potřeba %d MB, volno %d MB)", disk, (kb+50*1024)/1024, d.VolnoKB/1024)
	}
	return d, nil
}

func presun(p Polozka, disk string, u *prubeh.Prubeh) error {
	cil := disk + "/" + Slozka + p.Cesta
	if u.Stav()["pct"].(int) < 5 {
		u.Krok(fmt.Sprintf("Kopíruji %s na %s (%d MB)…", p.Nazev, disk, p.KB/1024), 20)
	}
	o, _ := box.Prikaz(`set -e; src='` + p.Cesta + `'; cil='` + cil + `'
[ -L "$src" ] && { echo UZ; exit 0; }
mkdir -p "$(dirname "$cil")"; rm -rf "$cil.e2s-tmp"
cp -a "$src" "$cil.e2s-tmp" 2>&1
a=$(cd "$src" && find . | wc -l); b=$(cd "$cil.e2s-tmp" && find . | wc -l)
[ "$a" = "$b" ] || { rm -rf "$cil.e2s-tmp"; echo "NESEDI $a $b"; exit 0; }
rm -rf "$cil"; mv "$cil.e2s-tmp" "$cil"
mv "$src" "$src.e2s-puv" && ln -s "$cil" "$src" && [ -d "$src/" ] && rm -rf "$src.e2s-puv" && echo OK && exit 0
rm -f "$src"; mv "$src.e2s-puv" "$src"; echo VRACENO`)
	switch {
	case strings.Contains(o, "UZ"):
		return errors.New("složka už je přesunutá")
	case strings.Contains(o, "NESEDI"):
		return errors.New("kopie na disku nesedí s originálem, nic jsem neměnil (" + box.Zkrat(o) + ")")
	case !strings.Contains(o, "OK"):
		return errors.New("přesun se nepovedl, složka zůstala na místě: " + box.Zkrat(o))
	}
	box.Prikaz("sync")
	u.Zapis(fmt.Sprintf("%s je na %s, ve vnitřní paměti uvolněno asi %d MB.", p.Nazev, cil, p.KB/1024))
	if p.Druh == "plugin" && u.Stav()["pct"].(int) < 5 {
		u.Zapis("Plugin se z nového místa načte po restartu GUI. Disk musí zůstat připojený, jinak se plugin nenačte (přijímač poběží dál).")
	}
	return nil
}

// Vrat zkopíruje složku zpět do vnitřní paměti a odstraní odkaz (kopie na disku se smaže).
func Vrat(c string) error {
	p, s, err := povolena(c)
	if err != nil {
		return err
	}
	if p.Kam == "" {
		return errors.New("složka není přesunutá")
	}
	if p.Chybi {
		return errors.New("disk se složkou není připojený – připoj ho a zkus to znovu")
	}
	if s.VolnoKB < p.KB+20*1024 {
		return fmt.Errorf("ve vnitřní paměti není místo na návrat (potřeba %d MB, volno %d MB)", (p.KB+20*1024)/1024, s.VolnoKB/1024)
	}
	if !Uloha.Zacni() {
		return errors.New("jiný přesun ještě běží")
	}
	go func() { Uloha.Konec(vrat(*p, Uloha)) }()
	return nil
}

func vrat(p Polozka, u *prubeh.Prubeh) error {
	u.Krok(fmt.Sprintf("Kopíruji %s zpět do vnitřní paměti (%d MB)…", p.Nazev, p.KB/1024), 20)
	o, _ := box.Prikaz(`set -e; src='` + p.Cesta + `'; cil='` + p.Kam + `'
[ -L "$src" ] || { echo NENI; exit 0; }
rm -rf "$src.e2s-nove"; cp -a "$cil" "$src.e2s-nove" 2>&1
a=$(cd "$cil" && find . | wc -l); b=$(cd "$src.e2s-nove" && find . | wc -l)
[ "$a" = "$b" ] || { rm -rf "$src.e2s-nove"; echo "NESEDI $a $b"; exit 0; }
rm -f "$src" && mv "$src.e2s-nove" "$src" && rm -rf "$cil" && echo OK`)
	switch {
	case strings.Contains(o, "NENI"):
		return errors.New("složka už je zpátky")
	case !strings.Contains(o, "OK"):
		return errors.New("návrat se nepovedl, složka zůstala na disku: " + box.Zkrat(o))
	}
	box.Prikaz("sync")
	u.Zapis(p.Nazev + " je zase ve vnitřní paměti, kopie na disku je smazaná.")
	return nil
}
