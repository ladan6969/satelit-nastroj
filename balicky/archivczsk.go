package balicky

// Archiv CZSK (28. 11. 2026, uživatel: „instalovat plugin archiv czsk + volby jeho součásti jako exteplayer3, serviceapp
// a podobně co je v návodu“). Podle wiki github.com/archivczsk/archivczsk/wiki: plugin z build/ipk (latest.xml → archivczsk_
// <verze>-<datum>.ipk, opkg install --force-reinstall, na DreamOS dpkg), doporučené ServiceApp + exteplayer3 a SubsSupport
// z feedu, volitelně vylepšený exteplayer3 (github.com/skyjet18/exteplayer3, releases) a curl. Plugin a vylepšený
// exteplayer3 stahuje program sám (přijímač nemusí mít curl ani https).

import (
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"satelit-nastroj/box"
	"satelit-nastroj/prubeh"
)

var (
	ArchivURL     = "https://raw.githubusercontent.com/archivczsk/archivczsk/main/build/ipk/"
	ExtePlayerAPI = "https://api.github.com/repos/skyjet18/exteplayer3/releases/latest"
)

const balikArchiv = "enigma2-plugin-extensions-archivczsk"

// součásti z feedu distribuce
var soucastiFeed = map[string][]string{
	"serviceapp":  {"enigma2-plugin-systemplugins-serviceapp", "exteplayer3"},
	"subssupport": {"enigma2-plugin-extensions-subssupport"},
	"curl":        {"curl"},
}

func stahni(url string, limit int64) ([]byte, error) {
	q, _ := http.NewRequest("GET", url, nil)
	q.Header.Set("User-Agent", box.UA)
	r, err := (&http.Client{Timeout: 5 * time.Minute}).Do(q)
	if err != nil {
		return nil, errors.New("stahování se nepovedlo, zkontroluj internet v počítači")
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return nil, fmt.Errorf("stahování skončilo chybou %d (%s)", r.StatusCode, url)
	}
	return io.ReadAll(io.LimitReader(r.Body, limit))
}

var reVerzeArchiv = regexp.MustCompile(`^[0-9][0-9.]{0,20}$`)
var reDatum = regexp.MustCompile(`^[0-9]{8}$`)

// ArchivPosledni: poslední verze pluginu podle latest.xml → (verze, jméno ipk)
func ArchivPosledni() (string, string, error) {
	b, err := stahni(ArchivURL+"latest.xml", 65536)
	if err != nil {
		return "", "", err
	}
	var x struct {
		Version string `xml:"version,attr"`
		Date    string `xml:"date,attr"`
	}
	if xml.Unmarshal(b, &x) != nil || !reVerzeArchiv.MatchString(x.Version) || !reDatum.MatchString(x.Date) {
		return "", "", errors.New("informace o poslední verzi Archivu CZSK nejdou přečíst")
	}
	return x.Version, "archivczsk_" + x.Version + "-" + x.Date + ".ipk", nil
}

type asset struct {
	Name string `json:"name"`
	URL  string `json:"browser_download_url"`
	Size int64  `json:"size"`
}

// rozeberStroj: výstup příkazu v instalujArchiv → (DreamOS, procesor pro výběr balíku); 64bitový procesor s 32bitovým
// systémem se bere jako armv7l (SYSTEM_BITY_V1).
func rozeberStroj(d string) (bool, string) {
	dreamos, u, e := false, "", ""
	for _, r := range strings.Split(d, "\n") {
		r = strings.TrimSpace(r)
		switch {
		case r == "ANO":
			dreamos = true
		case strings.HasPrefix(r, "U="):
			u = strings.TrimSpace(r[2:])
		case strings.HasPrefix(r, "E="):
			e = strings.TrimSpace(r[2:])
		}
	}
	if (u == "aarch64" || u == "arm64") && e == "1" {
		u = "armv7l"
	}
	return dreamos, u
}

// extePlayerBalik: vylepšený exteplayer3 pro procesor přijímače (uname -m) a balíčkovací systém
func extePlayerBalik(uname string, dreamos bool) (string, asset, error) {
	b, err := stahni(ExtePlayerAPI, 1<<20)
	if err != nil {
		return "", asset{}, err
	}
	var d struct {
		Tag    string  `json:"tag_name"`
		Assets []asset `json:"assets"`
	}
	if json.Unmarshal(b, &d) != nil {
		return "", asset{}, errors.New("seznam balíků exteplayer3 nejde přečíst")
	}
	a, err := vyberExte(d.Assets, uname, dreamos)
	return d.Tag, a, err
}

func vyberExte(as []asset, uname string, dreamos bool) (asset, error) {
	u := strings.TrimSpace(uname)
	var pripona []string
	switch {
	case dreamos && strings.HasPrefix(u, "mips"):
		pripona = []string{"_mipsel_dreamos.deb"}
	case dreamos:
		pripona = []string{"_armhf_dreamos.deb"}
	case u == "aarch64":
		pripona = []string{"_aarch64.ipk"}
	case strings.HasPrefix(u, "arm"):
		pripona = []string{"_armv7ahf.ipk"}
	case strings.HasPrefix(u, "mips"):
		pripona = []string{"_mips32el.ipk"}
	default:
		return asset{}, errors.New("vylepšený exteplayer3 pro procesor " + u + " není")
	}
	for _, p := range pripona {
		for _, a := range as {
			if strings.HasSuffix(a.Name, p) && strings.HasPrefix(a.Name, "exteplayer3_") {
				return a, nil
			}
		}
	}
	return asset{}, errors.New("vylepšený exteplayer3 pro " + u + " v posledním vydání chybí")
}

// ArchivStav: co z Archivu CZSK a jeho součástí v přijímači je
func ArchivStav() (map[string]any, error) {
	// stav přímo ze souboru status (opkg i dpkg) – opkg list-installed při souběhu s jiným opkg narazí na zámek
	o, err := box.Prikaz(`[ -e /usr/bin/dpkg ] && echo dreamos=1
for f in /var/lib/opkg/status /usr/lib/opkg/status /var/lib/dpkg/status; do [ -f $f ] && cat $f && break; done; true`)
	if err != nil && o == "" {
		return nil, errors.New("přijímač neodpovídá")
	}
	m := map[string]any{"dreamos": strings.Contains(o, "dreamos=1")}
	n := map[string]string{}
	chci := map[string]bool{balikArchiv: true, "enigma2-plugin-systemplugins-serviceapp": true, "exteplayer3": true, "enigma2-plugin-extensions-subssupport": true, "curl": true}
	for jm, v := range rozeberStatus(o) {
		if chci[jm] {
			n[jm] = v
		}
	}
	m["nainstalovano"] = n
	if v, _, err := ArchivPosledni(); err == nil {
		m["posledni"] = v
	}
	return m, nil
}

type VolbyArchiv struct {
	Archiv, ServiceApp, SubsSupport, ExtePlayer, Curl, Restart bool
	Odblokovat                                                 bool // BLOKUJE_V1: odebrat balíky, které instalaci brání
}

// InstalujArchiv nainstaluje zvolené součásti v pořadí z návodu.
func InstalujArchiv(v VolbyArchiv) error {
	if !v.Archiv && !v.ServiceApp && !v.SubsSupport && !v.ExtePlayer && !v.Curl {
		return errors.New("vyber, co nainstalovat")
	}
	return spust(func(p *prubeh.Prubeh) error { return instalujArchiv(v, p) })
}

func instalujArchiv(v VolbyArchiv, p *prubeh.Prubeh) error {
	// SYSTEM_BITY_V1: uname -m říká procesor, ne systém – 64bitový procesor může mít 32bitový systém (balík aarch64 by nešel).
	// Třída ELF programu /bin/sh (5. bajt: 1 = 32 bitů, 2 = 64 bitů) přes dd + tr – busybox všude, bez od/hexdump/head -c.
	d, _ := box.Prikaz(`[ -e /usr/bin/dpkg ] && echo ANO; echo "U=$(uname -m)"; echo "E=$(dd if=/bin/sh bs=1 skip=4 count=1 2>/dev/null | tr '\001\002' '12')"`)
	dreamos, uname := rozeberStroj(d)
	var feed []string
	for _, x := range []struct {
		ano bool
		k   string
	}{{v.ServiceApp, "serviceapp"}, {v.SubsSupport, "subssupport"}, {v.Curl, "curl"}} {
		if x.ano {
			feed = append(feed, soucastiFeed[x.k]...)
		}
	}
	if len(feed) > 0 {
		p.Krok("Načítám seznam balíků…", 5)
		prikaz := "opkg install"
		if dreamos {
			box.Prikaz("apt-get update >/dev/null 2>&1")
			prikaz = "apt-get install -y"
		} else {
			opkgUpdate(p)
		}
		// každou součást zvlášť – co ve feedu tohoto image není (např. SubsSupport na starším image), se přeskočí
		nejde, _ := instalujPoJednomO(p, prikaz, feed, 10, 33, v.Odblokovat)
		if len(nejde) > 0 {
			p.Zapis("Z feedu se nenainstalovalo: " + strings.Join(nejde, ", ") + " – ostatní pokračuje.")
		}
	}
	var chyby []string
	nainstalovano := false
	if v.Archiv {
		if err := func() error {
			p.Krok("Stahuji Archiv CZSK…", 35)
			ver, jm, err := ArchivPosledni()
			if err != nil {
				return err
			}
			data, err := stahni(ArchivURL+jm, 64<<20)
			if err != nil {
				return err
			}
			if !strings.HasPrefix(string(data), "!<arch>") {
				return errors.New("stažený balík Archivu CZSK je poškozený")
			}
			p.Krok("Instaluji Archiv CZSK "+ver+"…", 50)
			if err := nainstalujSoubor(p, jm, data, dreamos, v.Odblokovat); err != nil {
				return err
			}
			p.Zapis("Archiv CZSK " + ver + " je nainstalovaný.")
			return nil
		}(); err != nil {
			chyby = append(chyby, "Archiv CZSK: "+err.Error())
			p.Zapis("Archiv CZSK se nenainstaloval: " + err.Error())
		} else {
			nainstalovano = true
		}
	}
	if v.ExtePlayer {
		if err := func() error {
			p.Krok("Stahuji vylepšený exteplayer3…", 65)
			tag, a, err := extePlayerBalik(uname, dreamos)
			if err != nil {
				return err
			}
			data, err := stahni(a.URL, 100<<20)
			if err != nil {
				return err
			}
			if a.Size > 0 && int64(len(data)) != a.Size || !strings.HasPrefix(string(data), "!<arch>") {
				return errors.New("stažený exteplayer3 je poškozený")
			}
			p.Krok("Instaluji vylepšený exteplayer3 "+tag+"…", 80)
			if err := nainstalujSoubor(p, a.Name, data, dreamos, v.Odblokovat); err != nil {
				return err
			}
			p.Zapis("Vylepšený exteplayer3 " + tag + " je nainstalovaný (" + a.Name + ").")
			return nil
		}(); err != nil {
			chyby = append(chyby, "exteplayer3: "+err.Error())
			p.Zapis("Vylepšený exteplayer3 se nenainstaloval: " + err.Error())
		} else {
			nainstalovano = true
		}
	}
	if v.Restart && (nainstalovano || len(feed) > 0) {
		if nahrava() {
			p.Zapis("Přijímač nahrává – GUI jsem nerestartoval, udělej to po skončení nahrávání.")
		} else {
			p.Krok("Restartuji GUI přijímače…", 90)
			if err := box.RestartGUIaCekej(); err != nil {
				chyby = append(chyby, err.Error())
			} else {
				p.Zapis("GUI znovu běží. Archiv CZSK najdeš v Pluginech.")
			}
		}
	}
	if len(chyby) > 0 {
		return errors.New("něco se nepovedlo: " + strings.Join(chyby, "; ") + " – zbytek je hotový, chybějící část zkus znovu")
	}
	return nil
}

// nainstalujSoubor nahraje balík do /tmp a nainstaluje ho (ipk opkg, DreamOS dpkg).
func nainstalujSoubor(p *prubeh.Prubeh, jmeno string, data []byte, dreamos, odblokovat bool) error {
	c, err := box.SFTP()
	if err != nil {
		return err
	}
	cil := "/tmp/e2studio-" + jmeno
	if dreamos {
		cil = strings.TrimSuffix(cil, ".ipk") + ".deb"
		if !strings.HasSuffix(cil, ".deb") {
			cil += ".deb"
		}
	}
	f, err := c.Create(cil)
	if err != nil {
		return errors.New("balík nejde nahrát do /tmp přijímače: " + err.Error())
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		return errors.New("přenos balíku se přerušil")
	}
	f.Close()
	prikaz := "opkg install --force-reinstall " + cil
	if dreamos {
		prikaz = "dpkg --install " + cil
	}
	err = opkgOdblokuj(p, prikaz, odblokovat && !dreamos)
	box.Prikaz("rm -f " + cil)
	return err
}

// rozeberStatus: nainstalované balíky ze souboru status (bloky Package/Version/Status oddělené prázdným řádkem)
func rozeberStatus(o string) map[string]string {
	out := map[string]string{}
	for _, blok := range strings.Split(strings.ReplaceAll(o, "\r", ""), "\n\n") {
		var jm, ver, st string
		for _, r := range strings.Split(blok, "\n") {
			k, v, ok := strings.Cut(r, ": ")
			if !ok {
				continue
			}
			switch k {
			case "Package":
				jm = strings.TrimSpace(v)
			case "Version":
				ver = strings.TrimSpace(v)
			case "Status":
				st = v
			}
		}
		if jm != "" && strings.Contains(st, "installed") && !strings.Contains(st, "not-installed") && !strings.Contains(st, "config-files") {
			out[jm] = ver
		}
	}
	return out
}
