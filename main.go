// Canal+ a picony pro Enigma2 (8. 11. 2026). Program pro Windows s oknem v prohlížeči na 127.0.0.1: připojí se k přijímači přes SSH a
// podle voleb přejmenuje přehledy Fast Scanu ze Skylink na CANAL+ a nahraje aktuální picony z projektu github.com/picons/picons (GPL-3.0).
package main

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
)

const verze = "0.3.3"
const ua = "canalplus-picony/" + verze
const skript = "/usr/script/canalplus-nazvy.sh"
const srvidURL = "https://ladan.cz/download/oscam.srvid"

//go:embed web
var web embed.FS

//go:embed loga
var loga embed.FS

type Prubeh struct {
	mu     sync.Mutex
	Krok   string
	Pct    int
	Bezi   bool
	Hotovo bool
	Chyba  string
	Log    []string
}

func (p *Prubeh) krok(k string, pct int) { p.mu.Lock(); p.Krok, p.Pct = k, pct; p.mu.Unlock() }
func (p *Prubeh) zapis(t string)         { p.mu.Lock(); p.Log = append(p.Log, t); p.mu.Unlock() }

var (
	satMu sync.Mutex
	sat   *ssh.Client
)

func etc() string {
	if e := os.Getenv("SAT_ETC"); e != "" { // jen pro zkoušky
		return e
	}
	return "/etc/enigma2"
}

var prikaz = func(c string) (string, error) {
	satMu.Lock()
	k := sat
	satMu.Unlock()
	if k == nil {
		return "", errors.New("přijímač není připojený")
	}
	s, err := k.NewSession()
	if err != nil {
		return "", errors.New("spojení s přijímačem se přerušilo, připoj se znovu")
	}
	defer s.Close()
	o, err := s.CombinedOutput(c)
	return string(o), err
}

var satIP, satHeslo string // pro samostatné spojení terminálu

func pripoj(ip, heslo string) error {
	k, err := vytoc(ip, heslo)
	if err != nil {
		return err
	}
	satMu.Lock()
	if sat != nil {
		sat.Close()
	}
	sat, satIP, satHeslo = k, ip, heslo
	satMu.Unlock()
	return nil
}

func vytoc(ip, heslo string) (*ssh.Client, error) {
	var auth []ssh.AuthMethod
	if f := os.Getenv("SAT_KLIC"); f != "" { // jen pro zkoušky
		b, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		sg, err := ssh.ParsePrivateKey(b)
		if err != nil {
			return nil, err
		}
		auth = append(auth, ssh.PublicKeys(sg))
	}
	auth = append(auth, ssh.Password(heslo), ssh.KeyboardInteractive(func(_, _ string, q []string, _ []bool) ([]string, error) {
		a := make([]string, len(q))
		for i := range a {
			a[i] = heslo
		}
		return a, nil
	}))
	cfg := &ssh.ClientConfig{User: "root", Auth: auth, Timeout: 12 * time.Second, HostKeyCallback: ssh.InsecureIgnoreHostKey()} // přijímač v domácí síti, klíč se mění s každou instalací image
	cfg.KeyExchanges = []string{"curve25519-sha256", "curve25519-sha256@libssh.org", "ecdh-sha2-nistp256", "ecdh-sha2-nistp384", "ecdh-sha2-nistp521", "diffie-hellman-group14-sha256", "diffie-hellman-group14-sha1", "diffie-hellman-group1-sha1"}
	cfg.HostKeyAlgorithms = []string{ssh.KeyAlgoED25519, ssh.KeyAlgoRSASHA512, ssh.KeyAlgoRSASHA256, ssh.KeyAlgoECDSA256, ssh.KeyAlgoECDSA384, ssh.KeyAlgoECDSA521, ssh.KeyAlgoRSA, ssh.KeyAlgoDSA}
	k, err := ssh.Dial("tcp", net.JoinHostPort(ip, "22"), cfg)
	if err != nil {
		if strings.Contains(err.Error(), "unable to authenticate") {
			return nil, errors.New("Přijímač odmítl heslo. Zadej heslo uživatele root, u mnoha přijímačů je prázdné.")
		}
		return nil, errors.New("K přijímači se nejde připojit. Zkontroluj IP adresu a že je zapnutý a ve stejné síti.")
	}
	return k, nil
}

// ── hledání přijímače v síti ─────────────────────────────────────────────
func mojeIP() string {
	c, err := net.Dial("udp", "8.8.8.8:53") // nic neposílá, jen zjistí místní adresu
	if err != nil {
		return ""
	}
	defer c.Close()
	return c.LocalAddr().(*net.UDPAddr).IP.String()
}

func najdi() []string {
	ip := net.ParseIP(mojeIP()).To4()
	if ip == nil {
		return []string{}
	}
	var mu sync.Mutex
	var wg sync.WaitGroup
	nalez := []string{}
	lim := make(chan struct{}, 64)
	h := &http.Client{Timeout: 1500 * time.Millisecond, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for i := 1; i < 255; i++ {
		a := fmt.Sprintf("%d.%d.%d.%d", ip[0], ip[1], ip[2], i)
		wg.Add(1)
		lim <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-lim }()
			c, err := net.DialTimeout("tcp", a+":22", 500*time.Millisecond)
			if err != nil {
				return
			}
			c.Close()
			r, err := h.Get("http://" + a + "/")
			if err != nil {
				return
			}
			defer r.Body.Close()
			b, _ := io.ReadAll(io.LimitReader(r.Body, 20000))
			if strings.Contains(r.Header.Get("WWW-Authenticate"), "OpenWebif") || bytes.Contains(b, []byte("OpenWebif")) || bytes.Contains(b, []byte("Enigma")) {
				mu.Lock()
				nalez = append(nalez, a)
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	sort.Strings(nalez)
	return nalez
}

// ── stav přijímače ───────────────────────────────────────────────────────
func info() (map[string]any, error) {
	e := etc()
	o, err := prikaz(`echo "model=$(cat /etc/hostname 2>/dev/null)"
echo "image=$(grep -h '^distro\|^creator' /etc/image-version 2>/dev/null | head -1 | cut -d= -f2-)"
[ -f ` + e + `/userbouquet.SkylinkCzechRepublic.tv ] && echo "cz=1"
[ -f ` + e + `/userbouquet.SkylinkSlovakRepublic.tv ] && echo "sk=1"
[ -x ` + skript + ` ] && echo "nazvy=1"
for d in /media/hdd/picon /media/usb/picon /media/mmc/picon /usr/share/enigma2/picon /picon; do
 [ -d "$d" ] || continue
 n=$(ls -1 "$d" | wc -l); f=$(df -k "$d" | tail -1 | awk '{print $(NF-2)}'); z=$(ls -1 "$d".zaloha-*.tar.gz 2>/dev/null | wc -l)
 v=$(ls -1 "$d" | grep -m1 png); r=$(dd if="$d/$v" bs=1 skip=16 count=8 2>/dev/null | od -An -tu1 | tr -s ' ')
 echo "dir=$d|$n|$f|$z|$r"
done
[ -d /media/hdd ] && echo "hdd=1"
for p in /proc/[0-9]*; do
 n=$(tr '\0' '\n' < $p/cmdline 2>/dev/null); case "$(echo "$n" | head -1)" in */oscam*|*/ncam*|oscam*|ncam*)
  d=$(echo "$n" | grep -A1 -E '^(-c|--config-dir)$' | tail -1); case "$d" in ""|-*) d=$(echo "$n" | sed -n 's/^--config-dir=//p;s/^-c//p' | head -1);; esac
  [ -n "$d" ] && echo "osc=$d|1";; esac
done
find / -xdev \( -path /proc -o -path /sys -o -path /dev -o -path /tmp -o -path /media -o -path /mnt \) -prune -o \( -name oscam.conf -o -name ncam.conf \) -print 2>/dev/null | head -12 | while read f; do echo "osc=$(dirname "$f")|0"; done
find /media /mnt -maxdepth 5 \( -name oscam.conf -o -name ncam.conf \) 2>/dev/null | head -8 | while read f; do echo "osc=$(dirname "$f")|0"; done
S=/etc/enigma2/settings
B=/usr/lib/enigma2/python/Plugins/SystemPlugins/FastScan
if opkg list-installed 2>/dev/null | grep -qi fastscan || [ -d $B ]; then echo "fs_ma=1"; elif opkg list 2>/dev/null | grep -qi '^enigma2-plugin-systemplugins-fastscan'; then echo "fs_feed=1"; fi
grep -qE '^config\.Nims\.[0-9]+\..*(=235$|\.235\.)' $S 2>/dev/null && echo "s235=1"
if [ -d $B ] && ! grep -qiE "^config.(misc.fastscan|plugins.FastScan).auto=false" $S 2>/dev/null; then echo "fastscan=1"; fi`)
	if err != nil && o == "" {
		return nil, errors.New("přijímač na příkazy neodpovídá")
	}
	m := map[string]any{"cz": false, "sk": false, "nazvy": false}
	dirs := []map[string]any{}
	osc := []map[string]any{}
	bylo := map[string]int{}
	sc := bufio.NewScanner(strings.NewReader(o))
	for sc.Scan() {
		k, v, ok := strings.Cut(sc.Text(), "=")
		if !ok {
			continue
		}
		switch k {
		case "model", "image":
			m[k] = v
		case "cz", "sk", "nazvy", "hdd", "fastscan", "fs_ma", "fs_feed", "s235":
			m[k] = true
		case "osc":
			d, b, _ := strings.Cut(v, "|")
			d = strings.TrimRight(d, "/")
			if d == "" {
				continue
			}
			if i, ok := bylo[d]; ok {
				if b == "1" {
					osc[i]["bezi"] = true
				}
				continue
			}
			bylo[d] = len(osc)
			osc = append(osc, map[string]any{"cesta": d, "bezi": b == "1"})
		case "dir":
			p := strings.Split(v, "|")
			if len(p) < 5 {
				continue
			}
			n, _ := strconv.Atoi(p[1])
			fr, _ := strconv.Atoi(p[2])
			z, _ := strconv.Atoi(p[3])
			w, h := 0, 0
			if b := strings.Fields(p[4]); len(b) == 8 {
				a, _ := strconv.Atoi(b[2])
				c, _ := strconv.Atoi(b[3])
				w = a*256 + c
				a, _ = strconv.Atoi(b[6])
				c, _ = strconv.Atoi(b[7])
				h = a*256 + c
			}
			dirs = append(dirs, map[string]any{"cesta": p[0], "pocet": n, "volnoMB": fr / 1024, "zaloh": z, "sirka": w, "vyska": h})
		}
	}
	m["dirs"] = dirs
	sort.SliceStable(osc, func(i, j int) bool { return osc[i]["bezi"].(bool) && !osc[j]["bezi"].(bool) })
	m["oscamy"] = osc
	fsInfo(m)
	return m, nil
}

// ── nabídka piconů z GitHubu ─────────────────────────────────────────────
type asset struct {
	Name string `json:"name"`
	URL  string `json:"browser_download_url"`
	Size int64  `json:"size"`
}

var reAsset = regexp.MustCompile(`^enigma2-plugin-picons-srp-full\.([0-9]+x[0-9]+-[0-9]+x[0-9]+)\.(.+?)_(.+)_all\.ipk$`)

// Velikosti, které picons/picons nevydává. Jsou sestavené ze stejných zdrojů, seznam je na ladan.cz.
var hostovaneURL = "https://ladan.cz/picony/index.json"

func hostovane() (string, []asset) {
	q, _ := http.NewRequest("GET", hostovaneURL, nil)
	q.Header.Set("User-Agent", ua)
	r, err := (&http.Client{Timeout: 15 * time.Second}).Do(q)
	if err != nil {
		return "", nil
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return "", nil
	}
	var d struct {
		Vydani string  `json:"vydani"`
		Assets []asset `json:"assets"`
	}
	if json.NewDecoder(r.Body).Decode(&d) != nil {
		return "", nil
	}
	return d.Vydani, d.Assets
}

// vydani vrátí nabídku z GitHubu i z ladan.cz. Výpadek jednoho zdroje nevadí, pokud funguje druhý.
func vydani() (string, []asset, error) {
	tag, as, err := vydaniGitHub()
	t, h := hostovane()
	if err != nil && len(h) == 0 {
		return "", nil, err
	}
	if err != nil {
		tag = t
	}
	return tag, append(as, h...), nil
}

func vydaniGitHub() (string, []asset, error) {
	q, _ := http.NewRequest("GET", "https://api.github.com/repos/picons/picons/releases/latest", nil)
	q.Header.Set("User-Agent", ua)
	r, err := (&http.Client{Timeout: 30 * time.Second}).Do(q)
	if err != nil {
		return "", nil, errors.New("nepodařilo se spojit s GitHubem, zkontroluj internet v počítači")
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return "", nil, fmt.Errorf("GitHub odpověděl chybou %d, zkus to za chvíli", r.StatusCode)
	}
	var d struct {
		Tag    string  `json:"tag_name"`
		Assets []asset `json:"assets"`
	}
	if err := json.NewDecoder(r.Body).Decode(&d); err != nil {
		return "", nil, err
	}
	return d.Tag, d.Assets, nil
}

// ── přejmenování ─────────────────────────────────────────────────────────
var reNazev = regexp.MustCompile(`^[\p{L}\p{N} +._-]{1,40}$`)

func skriptNazvy(cz, sk string) string {
	return `#!/bin/sh
# Po každém Fast Scanu vrátí přehledům názvy CANAL+ (spouští cron). Odebrání: program Canal+ a picony, Vrátit zpět.
E=` + etc() + `
Z=0
n() {
  f="$E/$1"; [ -f "$f" ] || return 0
  if ! head -n1 "$f" | grep -q "^#NAME $2\$"; then sed -i "1s|^#NAME .*|#NAME $2|" "$f"; Z=1; fi
  if [ -f "$E/bouquets.tv" ] && ! grep "$1" "$E/bouquets.tv" | grep -q "ORDER BY bouquet:$2\$"; then
    sed -i "/$1/s|ORDER BY bouquet.*|ORDER BY bouquet:$2|" "$E/bouquets.tv"; Z=1
  fi
}
n userbouquet.SkylinkCzechRepublic.tv "` + cz + `"
n userbouquet.SkylinkSlovakRepublic.tv "` + sk + `"
[ $Z = 1 ] && wget -q -O /dev/null "http://127.0.0.1/web/servicelistreload?mode=2"
exit 0
`
}

const cronHledej = `C=; for d in /etc/cron/crontabs /var/spool/cron/crontabs; do [ -d "$d" ] && C="$d/root" && break; done`

func zapisSoubor(cesta, obsah string) error {
	satMu.Lock()
	k := sat
	satMu.Unlock()
	if k == nil {
		return errors.New("přijímač není připojený")
	}
	s, err := k.NewSession()
	if err != nil {
		return err
	}
	defer s.Close()
	s.Stdin = strings.NewReader(obsah)
	return s.Run("mkdir -p " + path.Dir(cesta) + " && cat > " + cesta + " && chmod 755 " + cesta)
}

func prejmenuj(cz, sk string, p *Prubeh) error {
	p.krok("Přejmenovávám přehledy…", 5)
	if !reNazev.MatchString(cz) || !reNazev.MatchString(sk) {
		return errors.New("název přehledu může obsahovat jen písmena, číslice, mezery a znaky + . _ -")
	}
	if err := zapisSoubor(skript, skriptNazvy(cz, sk)); err != nil {
		return fmt.Errorf("skript se nepodařilo nahrát: %v", err)
	}
	if o, err := prikaz(skript); err != nil {
		return fmt.Errorf("přejmenování selhalo: %s", strings.TrimSpace(o))
	}
	p.zapis("Přehledy jsou přejmenované na " + cz + " a " + sk + ".")
	if os.Getenv("SAT_ETC") != "" {
		return nil
	}
	o, _ := prikaz(cronHledej + `
[ -n "$C" ] && pidof crond >/dev/null || { echo BEZCRON; exit 0; }
touch "$C"; grep -v canalplus-nazvy "$C" > "$C.new"; echo '*/5 * * * * /bin/sh ` + skript + `' >> "$C.new"; chmod 600 "$C.new"; mv "$C.new" "$C"; echo OK`)
	if strings.Contains(o, "BEZCRON") {
		p.zapis("Pozor: přijímač nemá spuštěný cron, po příštím Fast Scanu se názvy vrátí na Skylink. Program pak spusť znovu.")
	} else {
		p.zapis("Po každém Fast Scanu přijímač názvy do 5 minut opraví sám.")
	}
	return nil
}

func vratNazvy() (string, error) {
	e := etc()
	vrat := func(soubor, nazev string) string {
		return `f="` + e + `/` + soubor + `"; if [ -f "$f" ]; then sed -i "1s|^#NAME .*|#NAME ` + nazev + `|" "$f"; sed -i "/` + soubor + `/s|ORDER BY bouquet.*|ORDER BY bouquet:` + nazev + `|" "` + e + `/bouquets.tv"; fi
`
	}
	o, err := prikaz(cronHledej + `
if [ -n "$C" ] && [ -f "$C" ]; then grep -v canalplus-nazvy "$C" > "$C.new"; chmod 600 "$C.new"; mv "$C.new" "$C"; fi
rm -f ` + skript + "\n" + vrat("userbouquet.SkylinkCzechRepublic.tv", "Skylink Czech Republic") + vrat("userbouquet.SkylinkSlovakRepublic.tv", "Skylink Slovak Republic") + `wget -q -O /dev/null "http://127.0.0.1/web/servicelistreload?mode=2"; echo HOTOVO`)
	if err != nil || !strings.Contains(o, "HOTOVO") {
		return "", errors.New("vrácení se nepovedlo: " + strings.TrimSpace(o))
	}
	return "Názvy jsou zpět na Skylink a automatická oprava je vypnutá.", nil
}

// ── picony ───────────────────────────────────────────────────────────────
var reDir = regexp.MustCompile(`^/[A-Za-z0-9_./-]+$`)
var reKlic = regexp.MustCompile(`^1_0_[0-9A-F]+_([0-9A-F]+_[0-9A-F]+_[0-9A-F]+_[0-9A-F]+)_0_0_0\.png$`)
var reSluzba = regexp.MustCompile(`(?m)^#SERVICE [0-9]+:0:[0-9A-Fa-f]+:([0-9A-Fa-f]+):([0-9A-Fa-f]+):([0-9A-Fa-f]+):([0-9A-Fa-f]+):`)

func stahni(a asset, p *Prubeh) (string, error) {
	f, err := os.CreateTemp("", "picony-*.ipk")
	if err != nil {
		return "", err
	}
	defer f.Close()
	q, _ := http.NewRequest("GET", a.URL, nil)
	q.Header.Set("User-Agent", ua)
	r, err := (&http.Client{Timeout: 15 * time.Minute}).Do(q)
	if err != nil {
		os.Remove(f.Name())
		return "", errors.New("stahování piconů selhalo, zkontroluj internet")
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		os.Remove(f.Name())
		return "", fmt.Errorf("stahování piconů selhalo (chyba %d)", r.StatusCode)
	}
	b := make([]byte, 256*1024)
	var n int64
	for {
		c, e := r.Body.Read(b)
		if c > 0 {
			if _, w := f.Write(b[:c]); w != nil {
				os.Remove(f.Name())
				return "", w
			}
			n += int64(c)
			if a.Size > 0 {
				p.krok(fmt.Sprintf("Stahuji picony… %d MB", n/1048576), 10+int(30*n/a.Size))
			}
		}
		if e == io.EOF {
			break
		}
		if e != nil {
			os.Remove(f.Name())
			return "", errors.New("stahování piconů se přerušilo")
		}
	}
	return f.Name(), nil
}

// dataIpk najde v balíku .ipk (formát ar) soubor data.tar.gz a otevře z něj tar.
func dataIpk(soubor string) (*tar.Reader, func(), error) {
	f, err := os.Open(soubor)
	if err != nil {
		return nil, nil, err
	}
	hl := make([]byte, 8)
	if _, err := io.ReadFull(f, hl); err != nil || string(hl) != "!<arch>\n" {
		f.Close()
		return nil, nil, errors.New("stažený balík piconů je poškozený")
	}
	for {
		h := make([]byte, 60)
		if _, err := io.ReadFull(f, h); err != nil {
			f.Close()
			return nil, nil, errors.New("v balíku piconů chybí data")
		}
		jm := strings.TrimRight(strings.TrimSpace(string(h[:16])), "/")
		vel, _ := strconv.ParseInt(strings.TrimSpace(string(h[48:58])), 10, 64)
		if jm == "data.tar.gz" {
			z, err := gzip.NewReader(io.LimitReader(f, vel))
			if err != nil {
				f.Close()
				return nil, nil, err
			}
			return tar.NewReader(z), func() { z.Close(); f.Close() }, nil
		}
		if _, err := f.Seek(vel+vel%2, io.SeekCurrent); err != nil {
			f.Close()
			return nil, nil, err
		}
	}
}

// potrebaKB spočítá, kolik místa balík na přijímači zabere.
func potrebaKB(ipk string, rozbalit bool) (int64, error) {
	t, zav, err := dataIpk(ipk)
	if err != nil {
		return 0, err
	}
	defer zav()
	vel, odkazy, c := map[string]int64{}, []string{}, int64(0)
	for {
		h, e := t.Next()
		if e == io.EOF {
			break
		}
		if e != nil {
			return 0, e
		}
		jm := strings.TrimPrefix(h.Name, "./picon/")
		switch h.Typeflag {
		case tar.TypeReg:
			vel[jm] = h.Size
			c += h.Size
		case tar.TypeSymlink:
			odkazy = append(odkazy, path.Join(path.Dir(jm), h.Linkname))
		}
	}
	if rozbalit {
		for _, o := range odkazy {
			c += vel[o]
		}
	}
	return c / 1024, nil
}

var reTyp = regexp.MustCompile(`^1_0_([0-9A-F]+)_([0-9A-F]+_[0-9A-F]+_[0-9A-F]+_[0-9A-F]+)_0_0_0\.png$`)

// zastinene vybere staré picony jiného typu služby, než má balík. Enigma2 hledá nejdřív přesný typ (HD 19, 16, rádio 2…)
// a až potom typ 1, který má balík – starý soubor by tak nový picon zakryl (hlášení 10. 11. 2026: půl světlých, půl černých).
func zastinene(seznam string, klice map[string]bool) []string {
	var out []string
	for _, jm := range strings.Split(seznam, "\n") {
		jm = strings.TrimSpace(jm)
		if m := reTyp.FindStringSubmatch(jm); m != nil && m[1] != "1" && klice[m[2]] {
			out = append(out, jm)
		}
	}
	return out
}

// odklidZastinene přesune zakrývající picony do složky <picon>.zastinene (Vrátit je vrátí). Drží se jen poslední odklizení.
func odklidZastinene(dir string, klice map[string]bool) (int, error) {
	o, err := prikaz("ls -1 " + dir)
	if err != nil {
		return 0, errors.New("složku piconů nejde přečíst")
	}
	pryc := zastinene(o, klice)
	if len(pryc) == 0 {
		return 0, nil
	}
	satMu.Lock()
	k := sat
	satMu.Unlock()
	s, err := k.NewSession()
	if err != nil {
		return 0, errors.New("spojení s přijímačem se přerušilo")
	}
	defer s.Close()
	s.Stdin = strings.NewReader(strings.Join(pryc, "\n") + "\n")
	z := dir + ".zastinene"
	out, err := s.CombinedOutput(`cd ` + dir + ` && rm -rf ` + z + ` && mkdir -p ` + z + ` && xargs sh -c 'mv -f "$@" ` + z + `/' _ && echo HOTOVO`)
	if err != nil || !strings.Contains(string(out), "HOTOVO") {
		return 0, errors.New("staré picony nejde odklidit: " + strings.TrimSpace(string(out)))
	}
	return len(pryc), nil
}

// Vrací počet zapsaných, klíče zapsaných piconů typu 1 a pro ně soubor loga v balíku (kam vede odkaz).
func nahrajPicony(ipk, dir, styl string, moje map[string]bool, rozbalit bool, p *Prubeh) (int, map[string]bool, map[string]string, error) {
	klice, logoBaliku := map[string]bool{}, map[string]string{}
	// první průchod: skutečné soubory loga (na ně ukazují odkazy) a počet položek
	loga := map[string][]byte{}
	if rozbalit {
		t, zav, err := dataIpk(ipk)
		if err != nil {
			return 0, nil, nil, err
		}
		for {
			h, e := t.Next()
			if e == io.EOF {
				break
			}
			if e != nil {
				zav()
				return 0, nil, nil, e
			}
			if h.Typeflag == tar.TypeReg {
				b, _ := io.ReadAll(t)
				jm := strings.TrimPrefix(h.Name, "./picon/")
				if b, e = podloz(styl, jm, b); e != nil {
					zav()
					return 0, nil, nil, e
				}
				loga[jm] = b
			}
		}
		zav()
	}
	satMu.Lock()
	k := sat
	satMu.Unlock()
	s, err := k.NewSession()
	if err != nil {
		return 0, nil, nil, errors.New("spojení s přijímačem se přerušilo")
	}
	defer s.Close()
	vstup, err := s.StdinPipe()
	if err != nil {
		return 0, nil, nil, err
	}
	var vystup bytes.Buffer
	s.Stderr, s.Stdout = &vystup, &vystup
	if err := s.Start("mkdir -p " + dir + " && tar xf - -C " + dir); err != nil {
		return 0, nil, nil, err
	}
	w := tar.NewWriter(vstup)
	t, zav, err := dataIpk(ipk)
	if err != nil {
		vstup.Close()
		return 0, nil, nil, err
	}
	defer zav()
	n, zapsano := 0, 0
	for {
		h, e := t.Next()
		if e == io.EOF {
			break
		}
		if e != nil {
			vstup.Close()
			return 0, nil, nil, errors.New("balík piconů nejde přečíst")
		}
		jm := strings.TrimPrefix(h.Name, "./picon/")
		if jm == h.Name || jm == "" { // ./ a ./picon/
			continue
		}
		n++
		if n%500 == 0 {
			p.krok(fmt.Sprintf("Nahrávám picony do přijímače… %d", n), 45+int(50*min(n, 30000)/30000))
		}
		chci := true
		if m := reKlic.FindStringSubmatch(jm); moje != nil {
			chci = m != nil && moje[m[1]]
		}
		var data []byte
		nove := &tar.Header{Name: jm, Mode: 0o644, Uid: 0, Gid: 0, ModTime: h.ModTime}
		switch h.Typeflag {
		case tar.TypeDir:
			if rozbalit {
				continue
			}
			nove.Typeflag, nove.Mode = tar.TypeDir, 0o755
		case tar.TypeSymlink:
			if rozbalit {
				cil := path.Join(path.Dir(jm), h.Linkname)
				var ok bool
				if data, ok = loga[cil]; !ok {
					continue
				}
				nove.Typeflag, nove.Size = tar.TypeReg, int64(len(data))
			} else {
				nove.Typeflag, nove.Linkname = tar.TypeSymlink, h.Linkname
			}
		case tar.TypeReg:
			if rozbalit && strings.HasPrefix(jm, "logos/") {
				continue
			}
			if data, err = io.ReadAll(t); err != nil {
				vstup.Close()
				return 0, nil, nil, err
			}
			if data, err = podloz(styl, jm, data); err != nil {
				vstup.Close()
				return 0, nil, nil, err
			}
			nove.Typeflag, nove.Size = tar.TypeReg, int64(len(data))
		default:
			continue
		}
		if !chci {
			continue
		}
		if e := w.WriteHeader(nove); e != nil {
			vstup.Close()
			return 0, nil, nil, errors.New("přenos do přijímače se přerušil: " + strings.TrimSpace(vystup.String()))
		}
		if len(data) > 0 {
			if _, e := w.Write(data); e != nil {
				vstup.Close()
				return 0, nil, nil, errors.New("přenos do přijímače se přerušil: " + strings.TrimSpace(vystup.String()))
			}
		}
		if strings.HasSuffix(jm, ".png") && !strings.HasPrefix(jm, "logos/") {
			zapsano++
			if m := reTyp.FindStringSubmatch(jm); m != nil && m[1] == "1" {
				klice[m[2]] = true
				if h.Typeflag == tar.TypeSymlink {
					logoBaliku[m[2]] = h.Linkname
				} else {
					logoBaliku[m[2]] = jm
				}
			}
		}
	}
	w.Close()
	vstup.Close()
	if err := s.Wait(); err != nil {
		return 0, nil, nil, errors.New("přijímač soubory neuložil: " + strings.TrimSpace(vystup.String()))
	}
	return zapsano, klice, logoBaliku, nil
}

func picony(v Volby, p *Prubeh) error {
	if !reDir.MatchString(v.Dir) || strings.Contains(v.Dir, "..") {
		return errors.New("neplatná složka piconů")
	}
	p.krok("Zjišťuji nejnovější picony…", 8)
	tag, as, err := vydani()
	if err != nil {
		return err
	}
	var a *asset
	for i := range as {
		if m := reAsset.FindStringSubmatch(as[i].Name); m != nil && m[1] == v.Rozliseni && m[2] == zdrojStylu(v.Styl) {
			a = &as[i]
		}
	}
	if a == nil {
		return errors.New("vybraný styl v aktuálním vydání není, vyber jiný")
	}
	ipk, err := stahni(*a, p)
	if err != nil {
		return err
	}
	defer os.Remove(ipk)
	if v.Zaloha {
		p.krok("Zálohuji současné picony… (může to trvat několik minut)", 42)
		o, _ := prikaz(`d=` + v.Dir + `; [ -d "$d" ] || { echo ZADNA; exit 0; }
ls -1 "$d".zaloha-*.tar.gz >/dev/null 2>&1 && { echo UZ; exit 0; }
par=$(dirname "$d"); u=$(du -sk "$d" | cut -f1); f=$(df -k "$par" | tail -1 | awk '{print $(NF-2)}')
[ "$f" -gt $((u + u / 5 + 51200)) ] || { echo MALOMISTA; exit 0; }
tar czf "$d.zaloha-$(date +%Y%m%d-%H%M).tar.gz" -C "$par" "$(basename "$d")" && echo OK`)
		switch {
		case strings.Contains(o, "MALOMISTA"):
			return errors.New("na přijímači není dost místa na zálohu. Odškrtni zálohu, nebo uvolni místo")
		case strings.Contains(o, "UZ"):
			p.zapis("Záloha původních piconů už existuje, nová se nedělá.")
		case strings.Contains(o, "ZADNA"):
		case strings.Contains(o, "OK"):
			p.zapis("Původní picony jsou zazálohované.")
		default:
			return fmt.Errorf("záloha se nepovedla: %s", strings.TrimSpace(o))
		}
	}
	var moje map[string]bool
	rozbalit := false
	if v.Rozsah == "moje" {
		// NALADENE_V1 (17. 11. 2026, uživatel: „programy se dají řadit podle satelitu“): všechny naladěné kanály (lamedb/lamedb5)
		// + kanály z přehledů – ne jen přehledy, jinak by kanály procházené podle satelitu nebo poskytovatele picony neměly
		o, err := prikaz("cat " + etc() + "/*.tv " + etc() + "/*.radio 2>/dev/null")
		if err != nil && o == "" {
			return errors.New("seznam kanálů nejde načíst")
		}
		moje = map[string]bool{}
		klic := func(a, b, c, d string) string {
			return hexKlic(a) + "_" + hexKlic(b) + "_" + hexKlic(c) + "_" + hexKlic(d)
		}
		for _, m := range reSluzba.FindAllStringSubmatch(o, -1) {
			if m[1] != "0" {
				moje[klic(m[1], m[2], m[3], m[4])] = true
			}
		}
		vPrehledech := len(moje)
		ld, _ := prikaz("cat " + etc() + "/lamedb 2>/dev/null")
		for k := range nazvyLamedb(ld) {
			if !strings.Contains(k, "|") {
				moje[k] = true
			}
		}
		ld5, _ := prikaz("cat " + etc() + "/lamedb5 2>/dev/null")
		for _, m := range reLamedb5.FindAllStringSubmatch(ld5, -1) { // s:SID:NS:TSID:ONID:typ:…
			moje[klic(m[1], m[3], m[4], m[2])] = true
		}
		rozbalit = true
		p.zapis(fmt.Sprintf("Naladěných kanálů je %d (z toho v přehledech %d).", len(moje), vPrehledech))
	} else {
		mo, _ := prikaz("cat /proc/mounts")
		nej, typ := "", ""
		for _, r := range strings.Split(mo, "\n") {
			f := strings.Fields(r)
			if len(f) >= 3 && len(f[1]) > len(nej) && (v.Dir == f[1] || f[1] == "/" || strings.HasPrefix(v.Dir, f[1]+"/")) {
				nej, typ = f[1], f[2]
			}
		}
		if typ == "vfat" || typ == "exfat" || typ == "msdos" || typ == "fuseblk" || typ == "ntfs" {
			rozbalit = true // tyto souborové systémy neumí symbolické odkazy
		}
	}
	if moje == nil {
		if kb, e := potrebaKB(ipk, rozbalit); e == nil {
			o, _ := prikaz(`d=` + v.Dir + `; while [ ! -d "$d" ]; do d=$(dirname "$d"); done; f=$(df -k "$d" | tail -1 | awk '{print $(NF-2)}'); u=0; [ -d "` + v.Dir + `" ] && u=$(du -sk "` + v.Dir + `" | cut -f1); echo $((f + u))`)
			if f, e := strconv.ParseInt(strings.TrimSpace(o), 10, 64); e == nil && f > 0 && kb+10240 > f {
				return fmt.Errorf("tato velikost se do přijímače nevejde (potřeba %d MB, k dispozici %d MB). Vyber menší velikost, nebo jen picony z mých přehledů", kb/1024, f/1024)
			}
		}
	}
	p.krok("Nahrávám picony do přijímače…", 45)
	n, klice, logoBaliku, err := nahrajPicony(ipk, v.Dir, v.Styl, moje, rozbalit, p)
	if err != nil {
		return err
	}
	p.zapis(fmt.Sprintf("Nahráno %d piconů z vydání %s. Ostatní zůstaly beze změny.", n, tag))
	d, err := doplnLoga(ipk, v, moje, klice) // vestavěná loga přidá do klice
	if err != nil {
		return err
	}
	if d > 0 {
		p.zapis(fmt.Sprintf("Doplněno %d piconů nových kanálů CANAL+, které v balíku chybí.", d))
	}
	p.krok("Vytvářím picony s názvem pro kanály bez loga…", 96)
	nz, nazvy, err := doplnNazvy(v, klice, logoBaliku)
	if err != nil {
		return err
	}
	if nz > 0 {
		p.zapis(fmt.Sprintf("%d kanálů zatím logo nemá (nebo měly logo stanice, která dřív vysílala pod stejným číslem) – dostaly picon s názvem kanálu. Až logo vyjde, program ho při dalším spuštění nahradí.", nz))
	}
	// až nakonec: staré picony jiného typu zakrývají i vestavěná loga a picony s názvem (CANAL+ Drama × Comedy Central)
	p.krok("Hledám staré picony, které by nové zakryly…", 98)
	vse := map[string]bool{}
	for k := range klice {
		vse[k] = true
	}
	for _, k := range nazvy {
		vse[k] = true
	}
	z, err := odklidZastinene(v.Dir, vse)
	if err != nil {
		return err
	}
	if z > 0 {
		p.zapis(fmt.Sprintf("Odklizeno %d starých piconů, které nové zakrývaly (jsou ve složce %s.zastinene, Vrátit zpět je vrátí).", z, v.Dir))
	}
	return nil
}

// doplnLoga přidá picony kanálů, které projekt picons/picons zatím nemá (9. 11. 2026). Co už v balíku je, se nepřidává,
// takže až je projekt doplní, použije se jeho verze.
func doplnLoga(ipk string, v Volby, moje map[string]bool, klice map[string]bool) (int, error) {
	t, zav, err := dataIpk(ipk)
	if err != nil {
		return 0, err
	}
	defer zav()
	vBaliku := map[string]bool{}
	for {
		h, e := t.Next()
		if e == io.EOF {
			break
		}
		if e != nil {
			return 0, errors.New("balík piconů nejde přečíst")
		}
		vBaliku[strings.TrimPrefix(h.Name, "./picon/")] = true
	}
	soubory := logaKDoplneni(v, vBaliku, moje)
	if len(soubory) == 0 {
		return 0, nil
	}
	for jm := range soubory { // vlastní logo má přednost před piconem s názvem
		if m := reTyp.FindStringSubmatch(jm); m != nil {
			klice[m[2]] = true
		}
	}
	var buf bytes.Buffer
	w := tar.NewWriter(&buf)
	for jm, data := range soubory {
		if e := w.WriteHeader(&tar.Header{Name: jm, Mode: 0o644, Size: int64(len(data)), Typeflag: tar.TypeReg, ModTime: time.Now()}); e != nil {
			return 0, e
		}
		if _, e := w.Write(data); e != nil {
			return 0, e
		}
	}
	w.Close()
	satMu.Lock()
	k := sat
	satMu.Unlock()
	s, err := k.NewSession()
	if err != nil {
		return 0, errors.New("spojení s přijímačem se přerušilo")
	}
	defer s.Close()
	s.Stdin = &buf
	if o, e := s.CombinedOutput("mkdir -p " + v.Dir + " && tar xf - -C " + v.Dir); e != nil {
		return 0, errors.New("přijímač soubory neuložil: " + strings.TrimSpace(string(o)))
	}
	return len(soubory), nil
}

// logaKDoplneni vybere z vestavěných log ta pro zvolený styl a velikost, která v balíku nejsou a kanál uživatel chce.
func logaKDoplneni(v Volby, vBaliku, moje map[string]bool) map[string][]byte {
	pozadi := "transparent"
	if strings.HasSuffix(v.Styl, "reflection") {
		pozadi = "reflection"
	}
	slozka := "loga/" + strings.SplitN(v.Rozliseni, "-", 2)[0] + "/" + pozadi
	polozky, err := loga.ReadDir(slozka)
	if err != nil { // pro tuto velikost vestavěná loga nejsou
		return nil
	}
	out := map[string][]byte{}
	for _, e := range polozky {
		jm := e.Name()
		m := reKlic.FindStringSubmatch(jm)
		if m == nil || vBaliku[jm] || (moje != nil && !moje[m[1]]) {
			continue
		}
		if b, err := loga.ReadFile(slozka + "/" + jm); err == nil {
			if b, err = podloz(v.Styl, jm, b); err == nil {
				out[jm] = b
			}
		}
	}
	return out
}

func vratPicony(dir string) (string, error) {
	if !reDir.MatchString(dir) || strings.Contains(dir, "..") {
		return "", errors.New("neplatná složka piconů")
	}
	// odklizené zakrývající picony (odklidZastinene) zpět, pak původní záloha; stačí jedno z obojího
	o, err := prikaz(`d=` + dir + `; z="$d.zastinene"; b=$(ls -1t "$d".zaloha-*.tar.gz 2>/dev/null | tail -1); [ -n "$b" ] || [ -d "$z" ] || { echo ZADNA; exit 0; }
if [ -d "$z" ]; then mkdir -p "$d" && ls -1 "$z" | (cd "$z" && xargs sh -c 'mv -f "$@" '"$d"'/' _) && rmdir "$z" || { echo CHYBA_ZASTINENE; exit 1; }; fi
if [ -n "$b" ]; then tar xzf "$b" -C "$(dirname "$d")" || exit 1; fi
echo HOTOVO`)
	if strings.Contains(o, "ZADNA") {
		return "", errors.New("pro tuto složku žádná záloha není")
	}
	if err != nil || !strings.Contains(o, "HOTOVO") {
		return "", errors.New("obnova se nepovedla: " + strings.TrimSpace(o))
	}
	return "Původní picony jsou obnovené. Nově přidané picony kanálů, které dřív žádný neměly, ve složce zůstaly.", nil
}

// ── Fast Scan ────────────────────────────────────────────────────────────
var spani = time.Sleep

const fsCas = `stat -c %Y /etc/enigma2/userbouquet.SkylinkCzechRepublic.tv /etc/enigma2/userbouquet.SkylinkSlovakRepublic.tv 2>/dev/null; true`

var reLamedb5 = regexp.MustCompile(`(?m)^s:([0-9a-fA-F]+):([0-9a-fA-F]+):([0-9a-fA-F]+):([0-9a-fA-F]+):`)

func casPrehledu() int64 {
	c := fsCas
	if fsSoubor != "" && reSoubor.MatchString(fsSoubor) {
		c = "stat -c %Y '/etc/enigma2/" + fsSoubor + "' 2>/dev/null; true"
	}
	o, _ := prikaz(c)
	var m int64
	for _, x := range strings.Fields(o) {
		if n, e := strconv.ParseInt(x, 10, 64); e == nil && n > m {
			m = n
		}
	}
	return m
}

func api(c string) string {
	o, _ := prikaz(`wget -q -O - "http://127.0.0.1` + c + `"`)
	return o
}

// fastScan: openATV spouští Fast Scan sám 90 s po přechodu do pohotovosti. Přijímač se uspí, počká se na nový přehled a probudí se, pokud byl zapnutý.
func fastScan(p *Prubeh) {
	if strings.Contains(api("/web/timerlist"), "<e2state>2") {
		p.zapis("Přijímač právě nahrává, Fast Scan jsem přeskočil.")
		return
	}
	p.krok("Spouštím Fast Scan, přijímač se na pár minut uspí…", 2)
	zapnuty := !regexp.MustCompile(`"instandby":\s*true`).MatchString(api("/api/powerstate"))
	pred := casPrehledu()
	if !zapnuty {
		api("/api/powerstate?newstate=4")
		spani(15 * time.Second)
	}
	api("/api/powerstate?newstate=5")
	hotovo, probuzen := false, false
	reSpi := regexp.MustCompile(`"instandby":\s*true`)
	for t := 0; t < 600; t += 15 {
		spani(15 * time.Second)
		// FS_PROBUZENI_V1: plugin sken spouští 90 s po usnutí a probuzením ho zruší – pak nemá smysl čekat
		if casPrehledu() <= pred && !reSpi.MatchString(api("/api/powerstate")) {
			probuzen = true
			break
		}
		p.krok(fmt.Sprintf("Probíhá Fast Scan… %d s (obvykle 2 až 4 minuty)", t+15), 2+t/100)
		if casPrehledu() > pred {
			hotovo = true
			break
		}
	}
	if hotovo {
		spani(20 * time.Second) // dopsání seznamu kanálů
		p.zapis("Fast Scan proběhl, seznam kanálů je čerstvý.")
	} else if probuzen {
		p.zapis("Pozor: přijímač se během čekání na Fast Scan probudil (dálkový ovladač nebo časovač), sken se nespustil. Pokračuji se současným seznamem kanálů.")
		return
	} else {
		p.zapis("Pozor: Fast Scan do 10 minut neproběhl, pokračuji se současným seznamem kanálů.")
	}
	if zapnuty {
		api("/api/powerstate?newstate=4")
	}
}

// instalujFS doinstaluje plugin a nastaví poskytovatele a tuner s 23,5°E. Nastavení se zapisuje při zastaveném GUI, jinak by ho Enigma2 při ukončení přepsala.
// Starší openATV čte last_configuration, novější config.plugins.FastScan.*; zapisuje se obojí.
func instalujFS(provider string, p *Prubeh) error {
	cislo, jmeno := "30", "Skylink Czech Republic"
	if provider == "sk" {
		cislo, jmeno = "31", "Skylink Slovak Republic"
	}
	if strings.Contains(api("/web/timerlist"), "<e2state>2") {
		return errors.New("přijímač právě nahrává, Fast Scan doinstaluj až po skončení nahrávání")
	}
	o, _ := prikaz(`grep -E '^config\.Nims\.[0-9]+\..*(=235$|\.235\.)' /etc/enigma2/settings | head -1 | cut -d. -f3`)
	tuner := strings.TrimSpace(o)
	if !regexp.MustCompile(`^[0-9]+$`).MatchString(tuner) {
		return errors.New("v přijímači není nastavená družice 23,5°E, Fast Scan pro CANAL+ by nefungoval")
	}
	p.krok("Instaluji Fast Scan…", 1)
	o, _ = prikaz("opkg update >/dev/null 2>&1; opkg install enigma2-plugin-systemplugins-fastscan 2>&1; opkg list-installed | grep -ci fastscan")
	if !strings.HasSuffix(strings.TrimSpace(o), "1") {
		return errors.New("Fast Scan se nepodařilo nainstalovat: " + zkrat(o))
	}
	p.zapis("Fast Scan je nainstalovaný.")
	p.krok("Restartuji GUI přijímače…", 2)
	prikaz(`init 4; sleep 8; S=/etc/enigma2/settings
sed -i '/^config.misc.fastscan.last_configuration=/d;/^config.plugins.FastScan.provider=/d;/^config.plugins.FastScan.tuner=/d' $S
echo "config.misc.fastscan.last_configuration=('` + tuner + `', '` + jmeno + `', True, True, False, False)" >> $S
echo "config.plugins.FastScan.provider=` + cislo + `" >> $S
echo "config.plugins.FastScan.tuner=` + tuner + `" >> $S
init 3`)
	for t := 0; t < 240; t += 10 {
		spani(10 * time.Second)
		if strings.Contains(api("/web/about"), "e2about") {
			spani(15 * time.Second)
			p.zapis(fmt.Sprintf("Fast Scan je nastavený na %s, tuner %s.", jmeno, tuner))
			return nil
		}
	}
	return errors.New("GUI přijímače po restartu nenaběhlo do 4 minut, zkontroluj přijímač")
}

func zkrat(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 300 {
		s = s[len(s)-300:]
	}
	return s
}

// ── oscam.srvid ──────────────────────────────────────────────────────────
func souborSrvid(dir string) (string, error) {
	if !reDir.MatchString(dir) || strings.Contains(dir, "..") {
		return "", errors.New("neplatná složka OSCamu")
	}
	o, _ := prikaz(`[ -d "` + dir + `" ] || echo CHYBI; [ -f "` + dir + `/ncam.conf" ] && [ ! -f "` + dir + `/oscam.conf" ] && echo NCAM; true`)
	if strings.Contains(o, "CHYBI") {
		return "", errors.New("složka OSCamu " + dir + " v přijímači není")
	}
	if strings.Contains(o, "NCAM") {
		return dir + "/ncam.srvid", nil
	}
	return dir + "/oscam.srvid", nil
}

func restartSoftcam(p *Prubeh) string {
	if os.Getenv("SAT_ETC") != "" {
		return ""
	}
	o, _ := prikaz(`if [ -x /etc/init.d/softcam ]; then /etc/init.d/softcam restart >/dev/null 2>&1; sleep 3; echo RESTART; else echo NIC; fi`)
	if strings.Contains(o, "RESTART") {
		return " OSCam je restartovaný."
	}
	return " Nová jména se načtou po restartu OSCamu."
}

// naSrvid2 převede oscam.srvid (CAID,CAID:SID|Poskytovatel|Název|Typ|Popis) na formát oscam.srvid2 (SID:CAID,CAID|Název|Typ|Popis|Poskytovatel).
func naSrvid2(d []byte) []byte {
	var o bytes.Buffer
	for _, r := range strings.Split(strings.TrimRight(string(d), "\r\n"), "\n") {
		r = strings.TrimRight(r, "\r")
		if strings.HasPrefix(r, "#") || strings.TrimSpace(r) == "" {
			o.WriteString(r + "\n")
			continue
		}
		m := reSrvid.FindStringSubmatch(r)
		if m == nil {
			continue
		}
		f := append(strings.Split(m[3], "|"), "", "", "", "")
		fmt.Fprintf(&o, "%s:%s|%s|%s|%s|%s\n", m[2], m[1], f[1], f[2], f[3], f[0])
	}
	return o.Bytes()
}

var reSrvid = regexp.MustCompile(`^([0-9A-Fa-f@,]+):([0-9A-Fa-f]+)\|(.*)$`)

// ulozSrvid uloží soubor; původní verzi zazálohuje jen poprvé.
func ulozSrvid(f string, data []byte) error {
	satMu.Lock()
	k := sat
	satMu.Unlock()
	if k == nil {
		return errors.New("přijímač není připojený")
	}
	s, err := k.NewSession()
	if err != nil {
		return errors.New("spojení s přijímačem se přerušilo")
	}
	defer s.Close()
	s.Stdin = bytes.NewReader(data)
	o, err := s.CombinedOutput(`f="` + f + `"; if [ -f "$f" ] && [ ! -f "$f.pred-canalplus" ]; then cp -p "$f" "$f.pred-canalplus"; fi; cat > "$f.novy" && mv "$f.novy" "$f"`)
	if err != nil {
		return errors.New("soubor " + path.Base(f) + " se nepodařilo uložit: " + zkrat(string(o)))
	}
	return nil
}

func nahrajSrvid(dir string, p *Prubeh) error {
	f, err := souborSrvid(dir)
	if err != nil {
		return err
	}
	p.krok("Stahuji jména kanálů pro OSCam…", 96)
	q, _ := http.NewRequest("GET", srvidURL, nil)
	q.Header.Set("User-Agent", ua)
	r, err := (&http.Client{Timeout: 60 * time.Second}).Do(q)
	if err != nil {
		return errors.New("soubor srvid se nepodařilo stáhnout, zkontroluj internet")
	}
	defer r.Body.Close()
	data, err := io.ReadAll(io.LimitReader(r.Body, 8*1048576))
	if err != nil || r.StatusCode != 200 || bytes.Count(data, []byte("\n")) < 500 || !bytes.Contains(data, []byte("|Canal+|")) {
		return errors.New("stažený soubor srvid nevypadá správně, přijímač jsem nezměnil")
	}
	if err := ulozSrvid(f, data); err != nil {
		return err
	}
	// kdo používá srvid2 (má přednost před srvid), dostane nová jména i tam; .pred-canalplus = verze 0.1.4 ho jen odsunula
	s2 := f + "2"
	if o, _ := prikaz(`[ -f "` + s2 + `" ] || [ -f "` + s2 + `.pred-canalplus" ] && echo ANO`); strings.Contains(o, "ANO") {
		if err := ulozSrvid(s2, naSrvid2(data)); err != nil {
			return err
		}
		p.zapis("Nová jména jsou uložená i v " + s2 + ".")
	}
	p.zapis("Jména kanálů jsou uložená v " + f + "." + restartSoftcam(p))
	return nil
}

func vratSrvid(dir string, p *Prubeh) (string, error) {
	f, err := souborSrvid(dir)
	if err != nil {
		return "", err
	}
	o, _ := prikaz(`f="` + f + `"; if [ -f "$f.pred-canalplus" ]; then cp -p "$f.pred-canalplus" "$f" && echo HOTOVO; else echo ZADNA; fi; s2="${f}2"; if [ -f "$s2.pred-canalplus" ]; then cp -p "$s2.pred-canalplus" "$s2"; fi`)
	if !strings.Contains(o, "HOTOVO") {
		return "", errors.New("záloha souboru srvid v této složce není")
	}
	return "Původní soubor srvid je vrácený." + restartSoftcam(p), nil
}

type Volby struct {
	Srvid        bool
	OscamDir     string
	InstalovatFS bool
	ProviderFS   string
	FastScan     bool
	FS           FsVolby
	Nazvy        bool
	Cz, Sk       string
	Picony       bool
	Rozliseni    string
	Styl         string
	Rozsah       string
	Dir          string
	Zaloha       bool
}

func otevriProhlizec(u string) {
	var c *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		c = exec.Command("rundll32", "url.dll,FileProtocolHandler", u)
	case "darwin":
		c = exec.Command("open", u)
	default:
		c = exec.Command("xdg-open", u)
	}
	_ = c.Start()
}

func main() {
	if u := os.Getenv("SAT_PICONY"); u != "" { // jen pro zkoušky
		hostovaneURL = u
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		fmt.Println("Program nejde spustit:", err)
		return
	}
	b := make([]byte, 16)
	rand.Read(b)
	token := hex.EncodeToString(b)
	adresa := "http://" + l.Addr().String()
	p := &Prubeh{}
	stran, _ := web.ReadFile("web/index.html")
	smi := func(w http.ResponseWriter, r *http.Request) bool { // jiné weby v prohlížeči nesmí program ovládat
		if r.Host != l.Addr().String() || r.URL.Query().Get("t") != token {
			w.WriteHeader(403)
			return false
		}
		return true
	}
	jsn := func(w http.ResponseWriter, v any) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(v)
	}
	cti := func(r *http.Request, v any) error { return json.NewDecoder(io.LimitReader(r.Body, 8192)).Decode(v) }
	m := http.NewServeMux()
	m.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" || r.Host != l.Addr().String() {
			w.WriteHeader(404)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(bytes.ReplaceAll(bytes.ReplaceAll(stran, []byte("@TOKEN@"), []byte(token)), []byte("@VERZE@"), []byte(verze)))
	})
	m.HandleFunc("/hledat", func(w http.ResponseWriter, r *http.Request) {
		if smi(w, r) {
			jsn(w, najdi())
		}
	})
	m.HandleFunc("/pripojit", func(w http.ResponseWriter, r *http.Request) {
		if !smi(w, r) || r.Method != "POST" {
			return
		}
		var q struct{ IP, Heslo string }
		if cti(r, &q) != nil {
			w.WriteHeader(400)
			return
		}
		ip := net.ParseIP(strings.TrimSpace(q.IP))
		if ip == nil || ip.To4() == nil || !ip.IsPrivate() {
			jsn(w, map[string]any{"chyba": "Zadej platnou IP adresu přijímače v domácí síti."})
			return
		}
		term.zavri()
		if err := pripoj(ip.String(), q.Heslo); err != nil {
			jsn(w, map[string]any{"chyba": err.Error()})
			return
		}
		edReset()
		i, err := info()
		if err != nil {
			jsn(w, map[string]any{"chyba": err.Error()})
			return
		}
		jsn(w, i)
	})
	m.HandleFunc("/styly", func(w http.ResponseWriter, r *http.Request) {
		if !smi(w, r) {
			return
		}
		tag, as, err := vydani()
		if err != nil {
			jsn(w, map[string]any{"chyba": err.Error()})
			return
		}
		roz, sty, var_ := map[string]bool{}, map[string]bool{}, map[string]map[string]bool{}
		for _, a := range as {
			if x := reAsset.FindStringSubmatch(a.Name); x != nil {
				roz[x[1]], sty[x[2]] = true, true
				if var_[x[1]] == nil {
					var_[x[1]] = map[string]bool{}
				}
				var_[x[1]][x[2]] = true
			}
		}
		k := func(s map[string]bool) []string {
			o := []string{}
			for x := range s {
				o = append(o, x)
			}
			sort.Strings(o)
			return o
		}
		pridejBilou(sty, var_)
		varianty := map[string][]string{}
		for x, s := range var_ {
			varianty[x] = k(s)
		}
		jsn(w, map[string]any{"vydani": tag, "rozliseni": k(roz), "styly": k(sty), "varianty": varianty})
	})
	m.HandleFunc("/stav", func(w http.ResponseWriter, r *http.Request) {
		if smi(w, r) {
			p.mu.Lock()
			defer p.mu.Unlock()
			jsn(w, map[string]any{"krok": p.Krok, "pct": p.Pct, "bezi": p.Bezi, "hotovo": p.Hotovo, "chyba": p.Chyba, "log": p.Log})
		}
	})
	m.HandleFunc("/info", func(w http.ResponseWriter, r *http.Request) {
		if smi(w, r) {
			i, err := info()
			if err != nil {
				jsn(w, map[string]any{"chyba": err.Error()})
				return
			}
			jsn(w, i)
		}
	})
	m.HandleFunc("/spustit", func(w http.ResponseWriter, r *http.Request) {
		if !smi(w, r) || r.Method != "POST" {
			return
		}
		var v Volby
		if cti(r, &v) != nil {
			w.WriteHeader(400)
			return
		}
		p.mu.Lock()
		if p.Bezi {
			p.mu.Unlock()
			jsn(w, map[string]any{"chyba": "Úprava už běží."})
			return
		}
		p.Bezi, p.Hotovo, p.Chyba, p.Pct, p.Krok, p.Log = true, false, "", 0, "Začínám…", nil
		p.mu.Unlock()
		go func() {
			err := error(nil)
			if v.InstalovatFS {
				err = instalujFS(v.ProviderFS, p)
			}
			fsSoubor = ""
			if err == nil && v.InstalovatFS {
				fastScan(p)
			} else if err == nil && v.FastScan {
				for _, z := range v.FS.Zeme { // FS_VYBER_V1: každá zaškrtnutá země zvlášť a v pořadí, jako ruční Fast Scan v přijímači
					f := v.FS
					f.Posk = z
					if err = fsNastav(f, p); err != nil {
						break
					}
					fastScan(p)
				}
				if err == nil && len(v.FS.Zeme) > 1 { // FS_PORADI_V1: přehledy zemí nahoru ve zvoleném pořadí
					var tv, ra []string
					for _, z := range v.FS.Zeme {
						tv = append(tv, "userbouquet."+strings.ReplaceAll(z, " ", "")+".tv")
						ra = append(ra, "userbouquet."+strings.ReplaceAll(z, " ", "")+".radio")
					}
					if e := fsNahoru("tv", tv); e != nil {
						p.zapis("Pořadí přehledů se nepodařilo upravit: " + e.Error())
					} else {
						fsNahoru("radio", ra)
						o := []string{}
						for _, z := range v.FS.Zeme {
							o = append(o, fsJmeno(z))
						}
						p.zapis("Přehledy nahoře v pořadí: " + strings.Join(o, ", ") + ".")
					}
				}
			}
			if err == nil && v.Nazvy {
				err = prejmenuj(v.Cz, v.Sk, p)
			}
			if err == nil && v.Picony {
				err = picony(v, p)
			}
			if err == nil && v.Srvid {
				err = nahrajSrvid(v.OscamDir, p)
			}
			p.mu.Lock()
			p.Bezi = false
			if err != nil {
				p.Chyba = err.Error()
			} else {
				p.Hotovo, p.Pct, p.Krok = true, 100, "Hotovo"
			}
			p.mu.Unlock()
		}()
		jsn(w, map[string]any{})
	})
	m.HandleFunc("/zpet", func(w http.ResponseWriter, r *http.Request) {
		if !smi(w, r) || r.Method != "POST" {
			return
		}
		var q struct{ Co, Dir string }
		if cti(r, &q) != nil {
			w.WriteHeader(400)
			return
		}
		var t string
		var err error
		if q.Co == "nazvy" {
			t, err = vratNazvy()
		} else if q.Co == "srvid" {
			t, err = vratSrvid(q.Dir, p)
		} else {
			t, err = vratPicony(q.Dir)
		}
		if err != nil {
			jsn(w, map[string]any{"chyba": err.Error()})
			return
		}
		jsn(w, map[string]any{"zprava": t})
	})
	pridejEditor(m, smi, jsn, cti)
	pridejTerminal(m, smi, jsn, cti)
	m.HandleFunc("/web/", func(w http.ResponseWriter, r *http.Request) { // xterm.js a styl – jen soubory z programu
		jm := strings.TrimPrefix(r.URL.Path, "/web/")
		if r.Host != l.Addr().String() || strings.Contains(jm, "/") || jm == "index.html" {
			w.WriteHeader(404)
			return
		}
		b, err := web.ReadFile("web/" + jm)
		if err != nil {
			w.WriteHeader(404)
			return
		}
		if strings.HasSuffix(jm, ".css") {
			w.Header().Set("Content-Type", "text/css; charset=utf-8")
		} else if strings.HasSuffix(jm, ".js") {
			w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		} else {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		}
		w.Write(b)
	})
	fmt.Println("Program bezi. Pokud se okno neotevrelo, otevri v prohlizeci:")
	fmt.Println(adresa)
	fmt.Println("Az budes hotovy, toto okno zavri.")
	if os.Getenv("SAT_BEZ_OKNA") == "" {
		otevriProhlizec(adresa)
	}
	_ = http.Serve(l, m)
}
