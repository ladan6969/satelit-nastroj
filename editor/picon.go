package editor

// Vlastní picon kanálu (28. 11. 2026, převzato z e2 SAT Editoru – Picons editor): obrázek z počítače (PNG/JPG) se
// zmenší do velikosti piconů v přijímači, zachová poměr stran, doplní průhledným okrajem a uloží pod přesný odkaz kanálu
// (1_0_19_…png – Enigma2 ho bere přednostně před piconem z balíku). Kopie v <picon>/.e2studio-vlastni chrání picon
// před přepsáním při aktualizaci piconů.

import (
	"bytes"
	"errors"
	"image"
	"image/draw"
	_ "image/jpeg"
	"image/png"
	"io"
	"regexp"
	"strconv"
	"strings"

	xdraw "golang.org/x/image/draw"

	"satelit-nastroj/box"
	"satelit-nastroj/picony"
)

var reJmenoPiconu = regexp.MustCompile(`^[0-9A-F]+(_[0-9A-F]+){9}$`)

// jmenoPiconu: jméno souboru podle odkazu (prvních 10 polí, _ místo :, velkými písmeny)
func jmenoPiconu(ref string) (string, error) {
	if druh, _, _, _ := rozeberRef(ref); druh != "kanal" {
		return "", errors.New("vlastní picon jde jen u kanálu")
	}
	f := strings.Split(strings.TrimSpace(ref), ":")
	j := strings.ToUpper(strings.Join(f[:10], "_"))
	if !reJmenoPiconu.MatchString(j) {
		return "", errors.New("neplatný odkaz kanálu")
	}
	return j, nil
}

// typ1: stejný picon pro obecný typ služby 1 (tak je mají balíky)
func typ1(j string) string {
	f := strings.Split(j, "_")
	f[2] = "1"
	return strings.Join(f, "_")
}

const hledejPicony = `for d in /media/hdd/picon /media/usb/picon /media/mmc/picon /usr/share/enigma2/picon /picon /data/picon; do [ -d "$d" ] && echo "$d $(ls -1 "$d" | grep -c '\.png$')"; done; true`

// slozkaPiconu: složka s nejvíc picony (tam je přijímač bere), jinak /usr/share/enigma2/picon
func slozkaPiconu() string {
	o, _ := box.Prikaz(hledejPicony)
	nej, max := "", -1
	for _, r := range strings.Split(o, "\n") {
		f := strings.Fields(r)
		if len(f) == 2 {
			if n, _ := strconv.Atoi(f[1]); n > max && box.PlatnaSlozka(f[0]) {
				nej, max = f[0], n
			}
		}
	}
	if nej == "" {
		return "/usr/share/enigma2/picon"
	}
	return nej
}

// CtiPicon: picon kanálu tak, jak ho vybere přijímač (přesný typ, pak typ 1)
func CtiPicon(ref string) ([]byte, error) {
	j, err := jmenoPiconu(ref)
	if err != nil {
		return nil, err
	}
	d := slozkaPiconu()
	c, err := box.SFTP()
	if err != nil {
		return nil, err
	}
	for _, jm := range []string{j, typ1(j)} {
		f, err := c.Open(d + "/" + jm + ".png")
		if err != nil {
			continue
		}
		b, err := io.ReadAll(io.LimitReader(f, 4<<20))
		f.Close()
		if err == nil {
			return b, nil
		}
	}
	return nil, errors.New("kanál picon nemá")
}

// velikostPiconu: rozměr piconů ve složce (z hlavičky PNG), jinak 220×132
func velikostPiconu(d string) (int, int) {
	// busybox některých image nezná od -A → nejdřív hexdump (rozměr z hlavičky PNG: bajty 16–23)
	o, _ := box.Prikaz(`f=$(ls -1 "` + d + `" 2>/dev/null | grep -m1 '\.png$'); [ -n "$f" ] && { hexdump -s 16 -n 8 -e '8/1 "%u "' "` + d + `/$f" 2>/dev/null || dd if="` + d + `/$f" bs=1 skip=16 count=8 2>/dev/null | od -An -tu1; }`)
	b := strings.Fields(o)
	if len(b) == 8 {
		n := func(i int) int { x, _ := strconv.Atoi(b[i]); return x }
		w, h := n(2)*256+n(3), n(6)*256+n(7)
		if w >= 50 && w <= 2000 && h >= 30 && h <= 2000 {
			return w, h
		}
	}
	return 220, 132
}

// upravObrazek: zmenšení do w×h se zachováním poměru, průhledný okraj
func upravObrazek(data []byte, w, h int) ([]byte, error) {
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, errors.New("obrázek nejde přečíst – použij PNG nebo JPG")
	}
	sb := src.Bounds()
	if sb.Dx() < 1 || sb.Dy() < 1 || sb.Dx() > 8000 || sb.Dy() > 8000 {
		return nil, errors.New("obrázek má nesmyslnou velikost")
	}
	nw, nh := w, sb.Dy()*w/sb.Dx()
	if nh > h {
		nw, nh = sb.Dx()*h/sb.Dy(), h
	}
	if nw < 1 {
		nw = 1
	}
	if nh < 1 {
		nh = 1
	}
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.Draw(dst, dst.Bounds(), image.Transparent, image.Point{}, draw.Src)
	x, y := (w-nw)/2, (h-nh)/2
	xdraw.CatmullRom.Scale(dst, image.Rect(x, y, x+nw, y+nh), src, sb, xdraw.Over, nil)
	var b bytes.Buffer
	if err := (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(&b, dst); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// UlozPicon nahraje vlastní picon kanálu
func UlozPicon(ref string, data []byte) (string, error) {
	j, err := jmenoPiconu(ref)
	if err != nil {
		return "", err
	}
	d := slozkaPiconu()
	w, h := velikostPiconu(d)
	png, err := upravObrazek(data, w, h)
	if err != nil {
		return "", err
	}
	if o, _ := box.Prikaz(`mkdir -p "` + d + `/` + picony.Vlastni + `" && echo OK`); !strings.Contains(o, "OK") {
		return "", errors.New("složku piconů " + d + " nejde vytvořit")
	}
	// původní picon se stejným jménem (balík, starší picony) odložit, Odebrat ho vrátí
	v := d + "/" + picony.Vlastni + "/" + j
	if o, _ := box.Prikaz(`[ -f "` + v + `.puvodni" ] || [ ! -f "` + d + `/` + j + `.png" ] || [ -f "` + v + `.png" ] || cp -p "` + d + `/` + j + `.png" "` + v + `.puvodni"; echo OK`); !strings.Contains(o, "OK") {
		return "", errors.New("původní picon nejde odložit")
	}
	c, err := box.SFTP()
	if err != nil {
		return "", err
	}
	for _, cil := range []string{d + "/" + picony.Vlastni + "/" + j + ".png", d + "/" + j + ".png"} {
		f, err := c.Create(cil + ".e2s-part")
		if err != nil {
			return "", errors.New("picon nejde zapsat: " + err.Error())
		}
		_, err = f.Write(png)
		f.Close()
		if err != nil {
			return "", errors.New("přenos piconu se přerušil")
		}
		if o, _ := box.Prikaz(`mv -f "` + cil + `.e2s-part" "` + cil + `" && echo OK`); !strings.Contains(o, "OK") {
			return "", errors.New("picon nejde uložit")
		}
	}
	return "Vlastní picon uložen do " + d + " (" + strconv.Itoa(w) + "×" + strconv.Itoa(h) + "). Aktualizace piconů ho nepřepíše. V přijímači se ukáže po přepnutí kanálu.", nil
}

// SmazPicon odebere vlastní picon (zase se použije picon z balíku, pokud je)
func SmazPicon(ref string) (string, error) {
	j, err := jmenoPiconu(ref)
	if err != nil {
		return "", err
	}
	d := slozkaPiconu()
	v := d + "/" + picony.Vlastni + "/" + j
	o, _ := box.Prikaz(`[ -f "` + v + `.png" ] || { echo NENI; exit 0; }; rm -f "` + v + `.png" "` + d + `/` + j + `.png" && { [ ! -f "` + v + `.puvodni" ] || mv -f "` + v + `.puvodni" "` + d + `/` + j + `.png"; } && rmdir "` + d + `/` + picony.Vlastni + `" 2>/dev/null; echo OK`)
	if strings.Contains(o, "NENI") {
		return "", errors.New("tento kanál vlastní picon z programu nemá")
	}
	if !strings.Contains(o, "OK") {
		return "", errors.New("picon nejde smazat")
	}
	return "Vlastní picon odebrán, kanál má zase svůj předchozí picon (pokud nějaký měl).", nil
}

// maVlastni: odkazy kanálů s vlastním piconem (jména souborů bez .png)
func maVlastni() map[string]bool {
	o, _ := box.Prikaz(`ls -1 "` + slozkaPiconu() + `/` + picony.Vlastni + `" 2>/dev/null`)
	m := map[string]bool{}
	for _, r := range strings.Fields(o) {
		m[strings.TrimSuffix(r, ".png")] = true
	}
	return m
}
