package picony

// Podepsané odkazy na velikosti piconů z ladan.cz (28. 11. 2026, uživatel: „jak zabezpečit, aby cizí aplikace nekradly
// picony z ladan.cz“). Balíky na webu nejdou stáhnout přímo (.htaccess), vydá je jen picony/stahnout.php s platným
// podpisem HMAC-SHA256(klíč, "<soubor>|<čas>") starým nejvýš 15 minut. Klíč není ve zdrojovém kódu: vkládá se při
// sestavení (sestavit.sh, -ldflags -X) zamaskovaný, aby nebyl vidět jako čitelný text v .exe. Bez klíče (sestavení
// ze zdrojů na GitHubu) program nabízí jen velikosti z GitHubu.

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// nastavuje sestavit.sh: klicID = číslo klíče na serveru, klicSkryty = hex(klíč XOR maska)
var klicID, klicSkryty string

var maska = []byte("e2s/picony\x00\x17\x9c\xd3\x41\x08\xee\x5a\x2b\x90\x7c\x13\xf4\x66\x0d\xb8\x29\x51\xca\x84\x3e\x07")

func klicPodpisu() []byte {
	b, err := hex.DecodeString(klicSkryty)
	if err != nil || len(b) < 16 || klicID == "" {
		return nil
	}
	for i := range b {
		b[i] ^= maska[i%len(maska)]
	}
	return b
}

// podepsany: odkaz na stahnout.php se soubor, časem, číslem klíče a podpisem
func podepsany(jm string, ted time.Time) string {
	k := klicPodpisu()
	if k == nil {
		return ""
	}
	t := strconv.FormatInt(ted.Unix(), 10)
	m := hmac.New(sha256.New, k)
	m.Write([]byte(jm + "|" + t))
	zaklad := hostovaneURL[:strings.LastIndex(hostovaneURL, "/")+1]
	return zaklad + "stahnout.php?f=" + url.QueryEscape(jm) + "&t=" + t + "&k=" + url.QueryEscape(klicID) + "&s=" + hex.EncodeToString(m.Sum(nil))
}

// PodepsanyOdkaz: podepsaný odkaz na jiný chráněný soubor z ladan.cz (oscam.srvid); "" = sestavení bez klíče
func PodepsanyOdkaz(jm string) string { return podepsany(jm, time.Now()) }
