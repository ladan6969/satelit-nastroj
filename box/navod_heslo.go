package box

// HESLO_NAVOD_V1 (29. 11. 2026, uživatel: „kontrolu ‚připojení se nepovedlo kvůli heslu‘ s návodem“). Heslo root
// z přijímače vyčíst nejde – v /etc/shadow je jen otisk. Ovladačem se ale dá nastavit nové (cesty podle data/menu.xml
// jednotlivých image). Image se pozná ještě před přihlášením z OpenWebif (/web/about bývá bez hesla).

import (
	"io"
	"net"
	"net/http"
	"regexp"
	"strings"
	"time"
)

var (
	reE2Distro = regexp.MustCompile(`<e2distroversion>\s*([^<\s]+)\s*</e2distroversion>`)
	reE2Image  = regexp.MustCompile(`<e2imageversion>\s*([^<]*?)\s*</e2imageversion>`)
)

// ObrazZWebu: image přijímače z OpenWebif bez přihlášení (prázdný Obraz = nejde zjistit)
func ObrazZWebu(adresa string) Obraz {
	c := &http.Client{Timeout: 4 * time.Second}
	r, err := c.Get("http://" + net.JoinHostPort(adresa, "80") + "/web/about")
	if err != nil {
		return Obraz{}
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(r.Body, 64<<10))
	return obrazZAbout(b)
}

// obrazZAbout: profil image z odpovědi /web/about
func obrazZAbout(b []byte) Obraz {
	m := reE2Distro.FindSubmatch(b)
	if m == nil {
		return Obraz{}
	}
	j := string(m[1])
	if v := reE2Image.FindSubmatch(b); v != nil && len(v[1]) > 0 {
		j += " " + string(v[1])
	}
	return RozeberObraz(j)
}

// NavodHeslo: kroky pro nastavení nového hesla root ovladačem (podle image)
type NavodHeslo struct {
	Obraz string   `json:"obraz"` // „openATV 7.5.1“ nebo "" (nepoznáno)
	Kroky []string `json:"kroky"`
}

// položka s heslem má level 2 – vidět jen v režimu Expert (config.usage.setup_level)
const (
	krokExpertATV = "Položka s heslem je vidět jen v režimu Expert: Menu → Nastavení → Použití a GUI (Usage & GUI) → Přizpůsobit nastavení systému (Customize System Settings) → Režim nastavení (Setup mode) → Expert."
	krokExpertViX = "Položka s heslem je vidět jen v režimu Expert: Menu → Nastavení → Systém → Přizpůsobit (Customize) → Režim nastavení (Settings mode) → Expert."
)

func navodATV() []string {
	return []string{krokExpertATV,
		"Menu → Nastavení → Síť → Nastavení hesla (Password Settings).",
		"Zadej nové heslo (nebo žlutým tlačítkem vytvoř náhodné a opiš si ho) a ulož zeleným. Staré heslo menu nechce.",
		"Nové heslo zadej sem do programu a připoj se."}
}

func navodViX() []string {
	return []string{krokExpertViX,
		"Menu → Nastavení → Síť → Heslo (Password).",
		"Zadej nové heslo a ulož zeleným. Staré heslo menu nechce.",
		"Nové heslo zadej sem do programu a připoj se."}
}

func navodPLi() []string {
	return []string{"Menu → Nastavení → Systém → Změnit heslo (Change Password).",
		"Když má root heslo, OpenPLi chce nejdřív to současné. Pokud ho opravdu nikdo nezná, ovladačem nové nastavit nejde – zbývá nahrát image znovu (nastavení lze předtím zazálohovat z menu Zálohování).",
		"Nové heslo zadej sem do programu a připoj se."}
}

// Navod: kroky podle image; nepoznaný image = obecný návod
func Navod(o Obraz) NavodHeslo {
	n := NavodHeslo{Obraz: o.Nazev}
	switch {
	case o.Distro == "openpli":
		n.Kroky = navodPLi()
	case o.Distro == "openvix":
		n.Kroky = navodViX()
	case o.Rodina == "oea":
		n.Kroky = navodATV()
	default:
		n.Kroky = []string{
			"openATV a podobné (Egami, OpenBH…): " + strings.Join(navodATV()[:3], " "),
			"OpenViX: " + strings.Join(navodViX()[:3], " "),
			"OpenPLi: " + strings.Join(navodPLi()[:2], " "),
			"Nové heslo zadej sem do programu a připoj se."}
	}
	n.Kroky = append(n.Kroky, "Po připojení si ulož do přijímače klíč tohoto počítače – příště se program připojí i bez hesla.")
	return n
}
