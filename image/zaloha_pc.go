package image

// Záloha image rovnou do počítače: přijímač pošle kernel (dd) a rootfs (tar | bzip2) přes SSH, počítač z nich složí
// stejný ZIP jako Software → Záloha image. ZIP vznikne v dočasné složce počítače a okno ho pak uloží tam, kam uživatel
// zvolil hned při spuštění (Uložit jako – uživatel 28. 11.: „měl by se zeptat kam uložit“), jinak ho nabídne ke stažení. V přijímači se nic neukládá (jen bind mount
// běžícího systému / jiný slot jen pro čtení), takže není potřeba disk ani flashka. Přenos běží na vlastním SSH spojení
// (dropbear shodí spojení, když se během velkého výstupu otevře další kanál).

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"

	"satelit-nastroj/box"
	"satelit-nastroj/prubeh"
)

type zdrojZalohy struct {
	imagedir, kfile, rfile, kdev, rootdev, subdir, jmeno string
	bezi                                                 bool
	velMB                                                int64
}

var (
	pcMu              sync.Mutex
	pcZaloha, pcJmeno string // hotová záloha čekající na uložení oknem
)

// PCZaloha: hotová záloha v dočasné složce ("" = žádná)
func PCZaloha() (string, string) {
	pcMu.Lock()
	defer pcMu.Unlock()
	return pcZaloha, pcJmeno
}

// stahniDoPC: soubor z přijímače do dočasné složky počítače jako hotová záloha k uložení oknem
func stahniDoPC(zdroj, jmeno string) error {
	SmazPCZalohu()
	c, err := box.SFTP()
	if err != nil {
		return err
	}
	r, err := c.Open(zdroj)
	if err != nil {
		return errors.New("záloha v přijímači nevznikla")
	}
	defer r.Close()
	cil := filepath.Join(os.TempDir(), "e2studio-zaloha-"+jmeno)
	f, err := os.Create(cil)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, r); err != nil {
		f.Close()
		os.Remove(cil)
		return errors.New("stažení zálohy se přerušilo")
	}
	f.Close()
	pcMu.Lock()
	pcZaloha, pcJmeno = cil, jmeno
	pcMu.Unlock()
	return nil
}

// SmazPCZalohu smaže dočasnou kopii (po uložení oknem nebo před další zálohou)
func SmazPCZalohu() {
	pcMu.Lock()
	defer pcMu.Unlock()
	if pcZaloha != "" {
		os.Remove(pcZaloha)
	}
	pcZaloha, pcJmeno = "", ""
}

// citacZalohy: průběh podle přijatých bajtů
type citacZalohy struct {
	w        io.Writer
	n        int64
	co       string
	od, do   int
	odhad    int64
	p        *prubeh.Prubeh
	posledni time.Time
}

func (c *citacZalohy) Write(b []byte) (int, error) {
	n, err := c.w.Write(b)
	c.n += int64(n)
	if time.Since(c.posledni) > time.Second {
		c.posledni = time.Now()
		pct := c.od
		if c.odhad > 0 {
			pct = c.od + int(int64(c.do-c.od)*c.n/c.odhad)
			if pct > c.do {
				pct = c.do
			}
		}
		c.p.Krok(fmt.Sprintf("%s %d MB", c.co, c.n>>20), pct)
	}
	return n, err
}

func spustNa(k *ssh.Client, prikaz string, out io.Writer) (string, error) {
	s, err := k.NewSession()
	if err != nil {
		return "", errors.New("spojení s přijímačem se přerušilo")
	}
	defer s.Close()
	if out == nil { // jeden zapisovač pro stdout i stderr se zámkem (dva gorutiny do jednoho bytes.Buffer ztrácely výstup)
		o, err := s.CombinedOutput(prikaz)
		return string(o), err
	}
	var chyby bytes.Buffer
	s.Stdout, s.Stderr = out, &chyby
	err = s.Run(prikaz)
	return chyby.String(), err
}

func zalohaPC(z zdrojZalohy, popis string, p *prubeh.Prubeh) (chyba error) {
	ip, heslo, ok := box.Udaje()
	if !ok {
		return errors.New("přijímač není připojený")
	}
	if err := box.Zajisti(p.Zapis, box.Bzip2); err != nil { // NASTROJE_V1: OpenPLi nemá bzip2
		return err
	}
	k, err := box.Vytoc(ip, heslo)
	if err != nil {
		return errors.New("druhé spojení s přijímačem se nepodařilo: " + err.Error())
	}
	defer k.Close()
	SmazPCZalohu() // předchozí nevyzvednutá záloha
	cilZip := filepath.Join(os.TempDir(), "e2studio-zaloha-"+z.jmeno)
	tmp, err := os.MkdirTemp("", "e2studio-zaloha-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	p.Zapis("Zálohuji " + popis + " přímo do počítače (v přijímači se nic neukládá).")

	p.Krok("Kopíruji kernel…", 2)
	kf, err := os.Create(filepath.Join(tmp, "kernel"))
	if err != nil {
		return err
	}
	if e, err := spustNa(k, `dd if="`+z.kdev+`" bs=1M 2>/dev/null`, kf); err != nil {
		kf.Close()
		return errors.New("kernel nejde přečíst (" + z.kdev + "): " + box.Zkrat(e))
	}
	kf.Close()
	if st, _ := os.Stat(kf.Name()); st == nil || st.Size() < 100000 {
		return errors.New("kernel je podezřele malý, záloha by nešla nahrát")
	}

	p.Krok("Připojuji systém…", 4)
	const M = "/tmp/e2s-zaloha-root"
	pripoj := `mount --bind / ` + M
	if !z.bezi {
		pripoj = `t=$(blkid "` + z.rootdev + `" 2>/dev/null | grep -o ' TYPE="[^"]*"' | cut -d'"' -f2); { mount ${t:+-t $t} -o ro "` + z.rootdev + `" ` + M + ` 2>/dev/null || mount ${t:+-t $t} "` + z.rootdev + `" ` + M + `; }`
	}
	if e, _ := spustNa(k, `umount `+M+` 2>/dev/null; mkdir -p `+M+` && `+pripoj+` && echo OK`, nil); !strings.Contains(e, "OK") {
		return errors.New("systém nejde připojit pro zálohu: " + box.Zkrat(e))
	}
	defer spustNa(k, `umount `+M+` 2>/dev/null; rmdir `+M+` 2>/dev/null`, nil)

	// tar → bzip2 v přijímači, do počítače teče jen komprimovaný proud
	rf, err := os.Create(filepath.Join(tmp, "rootfs"))
	if err != nil {
		return err
	}
	odhad := z.velMB * 1048576 * 38 / 100
	c := &citacZalohy{w: rf, co: "Balím a stahuji systém (tar + bzip2 v přijímači)…", od: 6, do: 92, odhad: odhad, p: p}
	p.Krok(c.co, 6)
	prikaz := `B=bzip2; command -v pbzip2 >/dev/null && B="pbzip2 -p$(nproc 2>/dev/null || echo 2)"
cd "` + M + `/` + z.subdir + `" || exit 9
( tar -cf - ` + tarVyjimky + ` . ; echo "E2S_TAR=$?" >&2 ) | $B -c`
	e, err := spustNa(k, prikaz, c)
	rf.Close()
	if err != nil {
		return errors.New("komprimace v přijímači selhala: " + box.Zkrat(e))
	}
	if i := strings.Index(e, "E2S_TAR="); i < 0 || !(strings.HasPrefix(e[i+8:], "0") || strings.HasPrefix(e[i+8:], "1")) {
		return errors.New("tar v přijímači skončil chybou: " + box.Zkrat(e))
	}
	hl := make([]byte, 3)
	if f, err := os.Open(rf.Name()); err == nil {
		f.Read(hl)
		f.Close()
	}
	if string(hl) != "BZh" || c.n < 10<<20 {
		return errors.New("stažený systém není platný archiv bzip2")
	}
	p.Zapis(fmt.Sprintf("Systém stažen: %d MB.", c.n>>20))

	p.Krok("Skládám ZIP v počítači…", 94)
	if err := slozZip(cilZip, z, kf.Name(), rf.Name()); err != nil {
		os.Remove(cilZip)
		return errors.New("ZIP v počítači nejde uložit (málo místa?): " + err.Error())
	}
	st, _ := os.Stat(cilZip)
	vel := int64(0)
	if st != nil {
		vel = st.Size()
	}
	pcMu.Lock()
	pcZaloha, pcJmeno = cilZip, z.jmeno
	pcMu.Unlock()
	p.Zapis(fmt.Sprintf("Záloha je hotová (%d MB). Jde nahrát zpět tady (Nahrát image ze ZIPu) i v přijímači (Flash Manager).", vel>>20))
	return nil
}

func slozZip(cil string, z zdrojZalohy, kernel, rootfs string) error {
	f, err := os.Create(cil)
	if err != nil {
		return err
	}
	w := zip.NewWriter(f)
	pridej := func(jm string, r io.Reader) error {
		h := &zip.FileHeader{Name: z.imagedir + "/" + jm, Method: zip.Store, Modified: time.Now()}
		x, err := w.CreateHeader(h)
		if err != nil {
			return err
		}
		_, err = io.Copy(x, r)
		return err
	}
	for _, x := range [][2]string{{z.kfile, kernel}, {z.rfile, rootfs}} {
		s, err := os.Open(x[1])
		if err != nil {
			f.Close()
			return err
		}
		err = pridej(x[0], s)
		s.Close()
		if err != nil {
			f.Close()
			return err
		}
	}
	if err := pridej("imageversion", strings.NewReader(strings.TrimSuffix(z.jmeno, "_usb.zip")+"\n")); err != nil {
		f.Close()
		return err
	}
	if err := w.Close(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
