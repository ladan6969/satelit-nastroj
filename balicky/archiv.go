package balicky

// ZALOHA_ARCHIVY_V1 (2. 12. 2026, uživatel: „aby dostal zálohu zip/rar/tar/tar.gz a vyčetl bin i conf emulátorů“):
// obnova softcamu bere kromě vlastního ZIPu E2 Studia i zálohy přijímače (Backup Manager OpenATV/OpenPLi/OpenViX:
// enigma2settingsbackup.tar.gz, PLi-AutoBackup.tar.gz…), TAR, TAR.BZ2 a RAR – formát se pozná podle obsahu, ne přípony.

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"bytes"
	"compress/bzip2"
	"compress/gzip"
	"errors"
	"io"
	"strings"

	"github.com/nwaples/rardecode"
)

// polozkaArchivu: jeden soubor archivu; cti přečte nejvýš max bajtů (víc = chyba)
type polozkaArchivu struct {
	jmeno    string
	vel      int64
	slozka   bool
	obycejny bool // obyčejný soubor (ne odkaz, zařízení…)
	cti      func(max int64) ([]byte, error)
	proud    func() (io.Reader, error) // obsah jako proud (vnořený rootfs.tar.bz2 v záloze image – bez načtení do paměti)
}

// IMG_ZALOHA_V1: záloha celého image (ZIP s gigablue/ue4k/rootfs.tar.bz2, stovky MB) se čte přímo ze souboru (ReaderAt) – nic se nenačítá celé
const maxVnorenyZip = 400 << 20 // vnořený ZIP v proudu se musí načíst do paměti (ZIP potřebuje skákat)

func projdiData(data []byte, f func(p polozkaArchivu) error) error {
	return projdiArchiv(bytes.NewReader(data), int64(len(data)), f)
}

var errMoc = errors.New("soubor je moc velký")

func ctiMax(r io.Reader, max int64) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, max+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > max {
		return nil, errMoc
	}
	return b, nil
}

// druhArchivu podle prvních bajtů
func druhArchivu(d []byte) string {
	switch {
	case bytes.HasPrefix(d, []byte("PK\x03\x04")) || bytes.HasPrefix(d, []byte("PK\x05\x06")):
		return "zip"
	case bytes.HasPrefix(d, []byte{0x1f, 0x8b}):
		return "gz"
	case bytes.HasPrefix(d, []byte("BZh")):
		return "bz2"
	case bytes.HasPrefix(d, []byte("Rar!\x1a\x07")):
		return "rar"
	case bytes.HasPrefix(d, []byte{0xfd, '7', 'z', 'X', 'Z', 0}):
		return "xz"
	case bytes.HasPrefix(d, []byte("7z\xbc\xaf\x27\x1c")):
		return "7z"
	case len(d) > 262 && string(d[257:262]) == "ustar":
		return "tar"
	}
	return ""
}

// projdiArchiv zavolá f pro každou položku (ZIP, TAR, TAR.GZ, TAR.BZ2, RAR); f vrátí chybu = konec
func projdiArchiv(ra io.ReaderAt, size int64, f func(p polozkaArchivu) error) error {
	h := make([]byte, 264)
	n, _ := ra.ReadAt(h, 0)
	if druhArchivu(h[:n]) != "zip" {
		return projdiProud(io.NewSectionReader(ra, 0, size), f)
	}
	z, err := zip.NewReader(ra, size)
	if err != nil {
		return errors.New("ZIP je poškozený")
	}
	for _, x := range z.File {
		x := x
		p := polozkaArchivu{jmeno: x.Name, vel: int64(x.UncompressedSize64), slozka: x.FileInfo().IsDir(), obycejny: x.Mode().IsRegular()}
		p.cti = func(max int64) ([]byte, error) {
			if int64(x.UncompressedSize64) > max {
				return nil, errMoc
			}
			r, err := x.Open()
			if err != nil {
				return nil, errors.New("ZIP je poškozený")
			}
			defer r.Close()
			return ctiMax(r, max)
		}
		p.proud = func() (io.Reader, error) { return x.Open() }
		if err := f(p); err != nil {
			return err
		}
	}
	return nil
}

// projdiProud: archiv, který jde číst jen popořadě (TAR, TAR.GZ, TAR.BZ2, RAR; ZIP se načte do paměti)
func projdiProud(r io.Reader, f func(p polozkaArchivu) error) error {
	br := bufio.NewReaderSize(r, 1<<16)
	h, _ := br.Peek(264)
	switch d := druhArchivu(h); d {
	case "zip":
		b, err := ctiMax(br, maxVnorenyZip)
		if err != nil {
			return errors.New("vnořený ZIP je moc velký")
		}
		return projdiData(b, f)
	case "gz":
		g, err := gzip.NewReader(br)
		if err != nil {
			return errors.New("archiv .gz je poškozený")
		}
		return projdiTar(g, f)
	case "bz2":
		return projdiTar(bzip2.NewReader(br), f)
	case "tar":
		return projdiTar(br, f)
	case "rar":
		r, err := rardecode.NewReader(br, "")
		if err != nil {
			return errors.New("RAR je poškozený")
		}
		for {
			h, err := r.Next()
			if err == io.EOF {
				return nil
			}
			if err != nil {
				if strings.Contains(strings.ToLower(err.Error()), "password") || strings.Contains(err.Error(), "encrypt") {
					return errors.New("RAR je zaheslovaný – rozbal ho v počítači a nahraj jako ZIP")
				}
				return errors.New("RAR je poškozený nebo v nepodporované verzi (" + err.Error() + ")")
			}
			p := polozkaArchivu{jmeno: strings.ReplaceAll(h.Name, "\\", "/"), vel: h.UnPackedSize, slozka: h.IsDir, obycejny: !h.IsDir && h.Mode().IsRegular()}
			p.cti = func(max int64) ([]byte, error) { return ctiMax(r, max) }
			p.proud = func() (io.Reader, error) { return r, nil }
			if err := f(p); err != nil {
				return err
			}
		}
	case "xz", "7z":
		return errors.New("archiv " + map[string]string{"xz": ".tar.xz", "7z": ".7z"}[d] + " neumím – v počítači ho rozbal a zabal jako ZIP")
	}
	return errors.New("soubor není záloha (ZIP, RAR, TAR ani TAR.GZ)")
}

func projdiTar(r io.Reader, f func(p polozkaArchivu) error) error {
	t := tar.NewReader(r)
	for {
		h, err := t.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return errors.New("archiv TAR je poškozený nebo neúplný")
		}
		p := polozkaArchivu{jmeno: h.Name, vel: h.Size, slozka: h.Typeflag == tar.TypeDir, obycejny: h.Typeflag == tar.TypeReg || h.Typeflag == tar.TypeRegA}
		p.cti = func(max int64) ([]byte, error) {
			if h.Size > max {
				return nil, errMoc
			}
			return ctiMax(t, max)
		}
		p.proud = func() (io.Reader, error) { return t, nil }
		if err := f(p); err != nil {
			return err
		}
	}
}

// jeArchivJmeno: vnořený archiv (záloha přijímače zabalená ještě do ZIPu/RARu)
func jeArchivJmeno(j string) bool {
	l := strings.ToLower(j)
	for _, x := range []string{".zip", ".rar", ".tar", ".tar.gz", ".tgz", ".tar.bz2", ".tbz2"} {
		if strings.HasSuffix(l, x) {
			return true
		}
	}
	return false
}
