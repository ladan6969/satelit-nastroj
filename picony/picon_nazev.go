package picony

// Picony s názvem kanálu (10. 11. 2026, uživatel: „vytvořit a zapamatovat do doby než vyjde na zdrojích co máme, pak ho přepsat“).
// Kanál z přehledů, který po nahrání nemá žádný picon, dostane picon s názvem ve zvoleném stylu a velikosti.
// Seznam takových kanálů je na přijímači v <picon>/.canalplus-nazvy; při každém běhu se vytvoří znovu (změna stylu),
// a jakmile picon kanálu vyjde v balíku, balík ho přepíše a kanál ze seznamu zmizí.
//
// Kanály CANAL+ (11. 11. 2026, uživatel: „CANAL+ Česko má logo TLC a CANAL+ Drama logo Comedy Central“): Skylink dal novým
// kanálům identifikátory po starých stanicích a jejich staré picony v přijímači zůstaly. Kanál, jehož název začíná
// „CANAL+“, proto dostane picon s názvem i tehdy, když pod jeho identifikátorem nějaký picon už leží – ledaže ho právě
// zapsal balík nebo vestavěné logo s logem CANAL+.

import (
	"archive/tar"
	"bytes"
	_ "embed"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"path"
	"satelit-nastroj/box"
	"satelit-nastroj/kanaly"
	"sort"
	"strconv"
	"strings"
	"time"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

//go:embed pismo/DejaVuSansCondensed-Bold.ttf
var pismoTTF []byte

const seznamNazvu = ".canalplus-nazvy"

// snp: název souboru piconu podle názvu kanálu (pravidla projektu picons/picons)
func snp(nazev string) string {
	s := kanaly.BezDiakritiky.Replace(strings.ToLower(nazev))
	s = strings.NewReplacer("&", "and", "+", "plus", "*", "star").Replace(s)
	var b strings.Builder
	for _, c := range s {
		if (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') {
			b.WriteRune(c)
		}
	}
	return b.String()
}

// rozmery "220x132-190x102" → plátno a pole pro text
func rozmery(r string) (w, h, bw, bh int, err error) {
	c := strings.FieldsFunc(r, func(x rune) bool { return x == 'x' || x == '-' })
	if len(c) != 4 {
		return 0, 0, 0, 0, errors.New("neznámá velikost piconu")
	}
	var n [4]int
	for i := range c {
		if n[i], err = strconv.Atoi(c[i]); err != nil || n[i] <= 0 || n[i] > 2000 {
			return 0, 0, 0, 0, errors.New("neznámá velikost piconu")
		}
	}
	return n[0], n[1], n[2], n[3], nil
}

// zalom rozdělí název do nejvýš dvou řádků, aby se vešel do šířky
func zalom(f font.Face, slova []string, sirka int) []string {
	mer := func(s string) int { return font.MeasureString(f, s).Ceil() }
	cely := strings.Join(slova, " ")
	if mer(cely) <= sirka {
		return []string{cely}
	}
	nej := []string(nil)
	for i := 1; i < len(slova); i++ {
		a, b := strings.Join(slova[:i], " "), strings.Join(slova[i:], " ")
		if mer(a) <= sirka && mer(b) <= sirka {
			if nej == nil || abs(mer(a)-mer(b)) < abs(mer(nej[0])-mer(nej[1])) {
				nej = []string{a, b}
			}
		}
	}
	return nej
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// vykresliNazev: PNG s názvem kanálu, průhledné pozadí (u stylu na bílé bílé), světlé písmo pro „light“ styly, tmavé pro „dark“
func vykresliNazev(nazev, rozliseni, styl string) ([]byte, error) {
	w, h, bw, bh, err := rozmery(rozliseni)
	if err != nil {
		return nil, err
	}
	ft, err := opentype.Parse(pismoTTF)
	if err != nil {
		return nil, err
	}
	barva := color.RGBA{255, 255, 255, 255}
	if strings.HasPrefix(styl, "dark") {
		barva = color.RGBA{24, 24, 24, 255}
	}
	slova := strings.Fields(nazev)
	if len(slova) == 0 {
		return nil, errors.New("prázdný název")
	}
	var face font.Face
	var radky []string
	for vel := float64(bh) * 0.62; vel >= 6; vel *= 0.93 {
		f, e := opentype.NewFace(ft, &opentype.FaceOptions{Size: vel, DPI: 72, Hinting: font.HintingFull})
		if e != nil {
			return nil, e
		}
		r := zalom(f, slova, bw)
		vyska := f.Metrics().Height.Ceil() * len(r)
		if r != nil && vyska <= bh {
			face, radky = f, r
			break
		}
		f.Close()
	}
	if face == nil { // ani nejmenší písmo se nevejde: jeden řádek, oříznutý
		face, _ = opentype.NewFace(ft, &opentype.FaceOptions{Size: 6, DPI: 72, Hinting: font.HintingFull})
		radky = []string{nazev}
	}
	defer face.Close()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	if bilyPodklad(styl) { // bílé pozadí: celý picon bílý, tmavé písmo
		draw.Draw(img, img.Bounds(), image.White, image.Point{}, draw.Src)
	}
	met := face.Metrics()
	rv := met.Height.Ceil()
	y0 := (h-rv*len(radky))/2 + met.Ascent.Ceil()
	d := &font.Drawer{Dst: img, Src: image.NewUniform(barva), Face: face}
	for i, r := range radky {
		x := (w - font.MeasureString(face, r).Ceil()) / 2
		d.Dot = fixed.P(x, y0+i*rv)
		d.DrawString(r)
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// jeCanal: kanál CANAL+ podle názvu („CANAL+ Drama“, „Canal + Sport“)
func jeCanal(nazev string) bool {
	return strings.HasPrefix(strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(nazev), " ", "")), "CANAL+")
}

// cizíLogo: balík kanálu CANAL+ přiřadil logo, které CANAL+ není (starý identifikátor)
func ciziLogo(logo string) bool {
	return logo != "" && !strings.Contains(strings.ToLower(path.Base(logo)), "canal")
}

// planNazvu rozhodne, kterým kanálům vytvořit picon s názvem. soubory = výpis složky piconů, drive = seznam z minula,
// klice = co právě zapsal balík nebo vestavěné logo, logoBaliku = klíč → soubor loga v balíku. Vrací kanály k vytvoření a nový seznam.
func planNazvu(seznam []kanaly.Kanal, nazvy map[string]string, soubory string, drive map[string]bool, klice map[string]bool, logoBaliku map[string]string) ([]kanaly.Kanal, []string) {
	ma, maSnp := map[string]bool{}, map[string]bool{}
	for _, jm := range strings.Split(soubory, "\n") {
		jm = strings.TrimSpace(jm)
		if m := reTyp.FindStringSubmatch(jm); m != nil {
			ma[m[2]] = true
		} else if strings.HasSuffix(jm, ".png") {
			maSnp[strings.TrimSuffix(jm, ".png")] = true
		}
	}
	var vyrobit []kanaly.Kanal
	novy, videno := []string{}, map[string]bool{}
	for _, k := range seznam {
		if videno[k.Klic] {
			continue
		}
		videno[k.Klic] = true
		if k.Nazev == "" && k.Typ != "" {
			k.Nazev = nazvy[k.Klic+"|"+k.Typ]
		}
		if k.Nazev == "" {
			k.Nazev = nazvy[k.Klic]
		}
		canal := jeCanal(k.Nazev)
		if klice[k.Klic] && !(canal && ciziLogo(logoBaliku[k.Klic])) { // picon vyšel v balíku – přepsal ten s názvem
			continue
		}
		if strings.TrimSpace(k.Nazev) == "" {
			continue
		}
		if !canal && !drive[k.Klic] && (ma[k.Klic] || maSnp[snp(k.Nazev)]) { // skutečný picon už má
			continue
		}
		vyrobit = append(vyrobit, k)
		novy = append(novy, k.Klic)
	}
	sort.Strings(novy)
	return vyrobit, novy
}

// doplnNazvy vytvoří picony s názvem pro kanály bez piconu (a kanály CANAL+ se starým cizím piconem) a uloží seznam.
// Vrací počet vytvořených a jejich klíče (k odklizení starých piconů jiného typu, které by je zakryly).
func doplnNazvy(v Volby, klice map[string]bool, logoBaliku map[string]string) (int, []string, error) {
	bq, _ := box.Prikaz("cat " + box.Etc() + "/*.tv " + box.Etc() + "/*.radio 2>/dev/null")
	seznam := kanaly.Prehledu(bq)
	if len(seznam) == 0 {
		return 0, nil, nil
	}
	ld, _ := box.Prikaz("cat " + box.Etc() + "/lamedb 2>/dev/null")
	soubory, err := box.Prikaz("ls -1 " + v.Dir)
	if err != nil {
		return 0, nil, errors.New("složku piconů nejde přečíst")
	}
	sez, _ := box.Prikaz("cat " + v.Dir + "/" + seznamNazvu + " 2>/dev/null")
	drive := map[string]bool{}
	for _, x := range strings.Fields(sez) {
		drive[x] = true
	}
	vyrobit, novy := planNazvu(seznam, kanaly.NazvyLamedb(ld), soubory, drive, klice, logoBaliku)
	if len(vyrobit) == 0 && len(drive) == 0 {
		return 0, nil, nil
	}
	var buf bytes.Buffer
	w := tar.NewWriter(&buf)
	pridej := func(jm string, data []byte) error {
		if e := w.WriteHeader(&tar.Header{Name: jm, Mode: 0o644, Size: int64(len(data)), Typeflag: tar.TypeReg, ModTime: time.Now()}); e != nil {
			return e
		}
		_, e := w.Write(data)
		return e
	}
	n, zapsane := 0, []string{}
	for _, k := range vyrobit {
		data, e := vykresliNazev(k.Nazev, v.Rozliseni, v.Styl)
		if e != nil {
			continue
		}
		if e := pridej("1_0_1_"+k.Klic+"_0_0_0.png", data); e != nil {
			return 0, nil, e
		}
		n++
		zapsane = append(zapsane, k.Klic)
	}
	if e := pridej(seznamNazvu, []byte(strings.Join(novy, "\n")+"\n")); e != nil {
		return 0, nil, e
	}
	w.Close()
	s, err := box.Relace()
	if err != nil {
		return 0, nil, errors.New("spojení s přijímačem se přerušilo")
	}
	defer s.Close()
	s.Stdin = &buf
	if o, e := s.CombinedOutput("tar xf - -C " + v.Dir); e != nil {
		return 0, nil, errors.New("přijímač picony s názvem neuložil: " + strings.TrimSpace(string(o)))
	}
	return n, zapsane, nil
}
