package box

// KLIC_V1 (29. 11. 2026, uživatel: „při prvním připojení nabídnout uložení SSH klíče do boxu, aby se zapomenuté heslo
// nemuselo znovu řešit“). Program má v počítači vlastní klíč ed25519 (složka nastavení uživatele, E2Studio/klic_ed25519);
// po uložení do přijímače (~root/.ssh/authorized_keys) se připojí i bez hesla. Klíč se zkouší při každém připojení před heslem.

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"golang.org/x/crypto/ssh"
)

var klicMu sync.Mutex

// klicCesta: soubor klíče v počítači (SAT_KLIC_PC jen pro zkoušky)
func klicCesta() string {
	if f := os.Getenv("SAT_KLIC_PC"); f != "" {
		return f
	}
	d, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(d, "E2Studio", "klic_ed25519")
}

// klicPC: klíč programu v tomto počítači; vytvor = když chybí, vyrobit nový
func klicPC(vytvor bool) (ssh.Signer, error) {
	klicMu.Lock()
	defer klicMu.Unlock()
	f := klicCesta()
	if f == "" {
		return nil, errors.New("v počítači nejde najít složku pro nastavení programu")
	}
	if b, err := os.ReadFile(f); err == nil {
		return ssh.ParsePrivateKey(b)
	}
	if !vytvor {
		return nil, os.ErrNotExist
	}
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	blok, err := ssh.MarshalPrivateKey(priv, "e2studio")
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(f), 0o700); err != nil {
		return nil, errors.New("klíč nejde uložit do počítače: " + err.Error())
	}
	if err := os.WriteFile(f, pem.EncodeToMemory(blok), 0o600); err != nil {
		return nil, errors.New("klíč nejde uložit do počítače: " + err.Error())
	}
	return ssh.NewSignerFromKey(priv)
}

// klicTelo: base64 část veřejného klíče (podle ní se hledá v authorized_keys – jen znaky A-Za-z0-9+/=)
func klicTelo(sg ssh.Signer) string {
	r := strings.Fields(string(ssh.MarshalAuthorizedKey(sg.PublicKey())))
	if len(r) < 2 {
		return ""
	}
	return r[1]
}

// soubor authorized_keys roota (domov z /etc/passwd – v OE imagech /home/root)
const klicSkript = `H=$(awk -F: '$1=="root"{print $6; exit}' /etc/passwd); [ -n "$H" ] || H=/home/root; A="$H/.ssh/authorized_keys"
`

// KlicVPrijimaci: je klíč tohoto počítače uložený v připojeném přijímači?
func KlicVPrijimaci() bool {
	sg, err := klicPC(false)
	if err != nil {
		return false
	}
	o, _ := Prikaz(klicSkript + `grep -qF '` + klicTelo(sg) + `' "$A" /etc/dropbear/authorized_keys 2>/dev/null && echo E2S_ANO`)
	return strings.Contains(o, "E2S_ANO")
}

// UlozKlic: uloží klíč tohoto počítače do přijímače a ověří přihlášení jen klíčem
func UlozKlic() error {
	adresa, _, ok := Udaje()
	if !ok {
		return ErrNepripojeno
	}
	sg, err := klicPC(true)
	if err != nil {
		return err
	}
	radek := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(sg.PublicKey()))) + " e2studio"
	o, _ := PrikazVstup(klicSkript+`read -r K; mkdir -p "$H/.ssh" && chmod 700 "$H/.ssh" && touch "$A" && chmod 600 "$A" &&
{ grep -qF '`+klicTelo(sg)+`' "$A" || echo "$K" >> "$A"; } && sync && echo E2S_OK`, strings.NewReader(radek+"\n"))
	if !strings.Contains(o, "E2S_OK") {
		return errors.New("klíč nejde do přijímače uložit: " + Zkrat(o))
	}
	k, err := vytoc(adresa, "", true, false)
	if err != nil {
		return errors.New("klíč je v přijímači uložený, ale přihlášení jen klíčem nefunguje (SSH server přijímače klíče asi nepodporuje) – dál se přihlašuj heslem")
	}
	k.Close()
	return nil
}

// OdeberKlic: smaže klíč tohoto počítače z přijímače (pak zase jen heslo)
func OdeberKlic() error {
	if _, _, ok := Udaje(); !ok {
		return ErrNepripojeno
	}
	sg, err := klicPC(false)
	if err != nil {
		return nil // v počítači žádný klíč není – v přijímači ani nemůže být
	}
	t := klicTelo(sg)
	o, _ := Prikaz(klicSkript + `for f in "$A" /etc/dropbear/authorized_keys; do [ -f "$f" ] || continue; grep -qF '` + t + `' "$f" || continue
grep -vF '` + t + `' "$f" > "$f.e2s"; chmod 600 "$f.e2s"; mv -f "$f.e2s" "$f"; done; sync; echo E2S_OK`)
	if !strings.Contains(o, "E2S_OK") {
		return errors.New("klíč nejde z přijímače odebrat: " + Zkrat(o))
	}
	return nil
}
