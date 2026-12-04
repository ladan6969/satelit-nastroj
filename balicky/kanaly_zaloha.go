package balicky

// POROVNANI_ZALOHA_V1 (3. 12. 2026, uživatel: „a co porovnání z uložené zálohy settingu“): seznam kanálů z libovolné
// zálohy – ZIP E2 Studia / Vhannibal (naplocho nebo v jedné složce), záloha nastavení přijímače (Backup Manager
// OpenATV/OpenPLi/OpenViX: etc/enigma2/…), TAR, TAR.GZ, TAR.BZ2, RAR.

import (
	"errors"
	"path"
	"regexp"
	"strings"
)

var reKanalySoubor = regexp.MustCompile(`^(lamedb|bouquets\.(tv|radio)|userbouquet\.[\p{L}\p{N}_.+-]{1,100}\.(tv|radio))$`)

const maxKanalSoubor = 30 << 20

// SouboryKanalu: lamedb, bouquets.* a userbouquet.* ze zálohy (při více výskytech vyhrává etc/enigma2/)
func SouboryKanalu(data []byte) (map[string][]byte, error) {
	out, odkud := map[string][]byte{}, map[string]string{}
	var celkem int64
	err := projdiData(data, func(p polozkaArchivu) error {
		if p.slozka || !p.obycejny || strings.Contains(p.jmeno, "..") {
			return nil
		}
		j := strings.TrimPrefix(strings.ReplaceAll(p.jmeno, "\\", "/"), "./")
		jm := path.Base(j)
		if strings.HasPrefix(jm, "._") || !reKanalySoubor.MatchString(jm) {
			return nil
		}
		etc := strings.HasSuffix(path.Dir("/"+j), "/etc/enigma2")
		if d, byl := odkud[jm]; byl && (strings.HasSuffix(path.Dir("/"+d), "/etc/enigma2") || !etc) {
			return nil
		}
		b, err := p.cti(maxKanalSoubor)
		if err != nil {
			return errors.New(jm + " v záloze nejde přečíst: " + err.Error())
		}
		if celkem += int64(len(b)); celkem > 4*maxKanalSoubor {
			return errors.New("seznam kanálů v záloze je moc velký")
		}
		out[jm], odkud[jm] = b, j
		return nil
	})
	if err != nil {
		return nil, err
	}
	if out["bouquets.tv"] == nil && out["bouquets.radio"] == nil {
		return nil, errors.New("v záloze není seznam kanálů (bouquets.tv) – vyber zálohu nastavení nebo ZIP se seznamem kanálů")
	}
	return out, nil
}
