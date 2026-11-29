package box

// Čerstvě nahraný image (28. 11. 2026, uživatel: „po prvním nahrání img chybí heslo do ssh a jde jen telnet“):
// root nemá heslo, OpenSSH prázdné heslo odmítne a jde jen telnet. Program se přihlásí přes telnet, nastaví heslo
// a pak se připojí přes SSH.

import (
	"bytes"
	"errors"
	"net"
	"os"
	"regexp"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
)

// TelnetOtevreny: poslouchá přijímač na portu 23?
func TelnetOtevreny(adresa string) bool {
	c, err := net.DialTimeout("tcp", net.JoinHostPort(adresa, telnetPort), 2*time.Second)
	if err != nil {
		return false
	}
	c.Close()
	return true
}

var telnetPort = "23" // proměnná kvůli testu

var reHeslo = regexp.MustCompile(`^[A-Za-z0-9!#%+,.:=?@^_~-]{1,64}$`)

// PlatneHeslo: znaky, které projdou příkazem shellu bez úprav (bez mezer, uvozovek, $ a \).
func PlatneHeslo(h string) bool { return reHeslo.MatchString(h) }

type telnet struct {
	c   net.Conn
	buf bytes.Buffer
}

// cti čte data do bufferu a odpovídá na vyjednávání telnetu (vše odmítne – stačí holý text).
func (t *telnet) cti(timeout time.Duration) error {
	t.c.SetReadDeadline(time.Now().Add(timeout))
	b := make([]byte, 4096)
	n, err := t.c.Read(b)
	if n > 0 {
		b = b[:n]
		for i := 0; i < len(b); i++ {
			if b[i] != 255 || i+1 >= len(b) {
				t.buf.WriteByte(b[i])
				continue
			}
			switch b[i+1] {
			case 251, 252: // WILL/WONT → DONT (výjimka: ECHO a SGA přijmout, jinak některé busyboxy nic nevypíšou)
				if i+2 < len(b) {
					if b[i+2] == 1 || b[i+2] == 3 {
						t.c.Write([]byte{255, 253, b[i+2]})
					} else {
						t.c.Write([]byte{255, 254, b[i+2]})
					}
					i += 2
				}
			case 253, 254: // DO/DONT → WONT
				if i+2 < len(b) {
					t.c.Write([]byte{255, 252, b[i+2]})
					i += 2
				}
			case 250: // podvyjednávání až po IAC SE
				for i < len(b) && !(b[i] == 255 && i+1 < len(b) && b[i+1] == 240) {
					i++
				}
				i++
			default:
				i++
			}
		}
	}
	return err
}

// cekej na některý z textů (vrátí jeho pořadí)
func (t *telnet) cekej(timeout time.Duration, co ...string) (int, error) {
	konec := time.Now().Add(timeout)
	for time.Now().Before(konec) {
		s := t.buf.String()
		for i, x := range co {
			if strings.Contains(s, x) {
				t.buf.Reset()
				return i, nil
			}
		}
		if err := t.cti(time.Until(konec)); err != nil {
			if ne, ok := err.(net.Error); ok && ne.Timeout() {
				break
			}
			return -1, err
		}
	}
	return -1, errors.New("přijímač přes telnet neodpovídá, jak by měl")
}

func (t *telnet) pis(s string) { t.c.Write([]byte(s + "\r\n")) }

// TelnetBezHesla: pustí telnet roota bez hesla? Jen tehdy jde o čerstvý image, kterému se má heslo nastavit.
// Když telnet heslo chce, root heslo má a SSH ho odmítlo, protože bylo zadané špatně (hlášení 28. 11. 2026:
// „pokud zadám špatné heslo, pošle mě to na telnet jako po prvním spuštění“).
func TelnetBezHesla(adresa string) bool {
	c, err := net.DialTimeout("tcp", net.JoinHostPort(adresa, telnetPort), 3*time.Second)
	if err != nil {
		return false
	}
	defer c.Close()
	t := &telnet{c: c}
	i, err := t.cekej(10*time.Second, "login:", "# ", "#")
	if err != nil {
		return false
	}
	if i > 0 { // rovnou shell
		t.pis("exit")
		return true
	}
	t.pis("root")
	j, err := t.cekej(8*time.Second, "assword:", "# ", "#", "incorrect")
	if err != nil {
		return false
	}
	if j == 0 { // heslo chce – nic nezadávat, jen odejít (žádný neúspěšný pokus)
		return false
	}
	if j < 3 {
		t.pis("exit")
		return true
	}
	return false
}

// NastavHesloTelnet přihlásí se přes telnet jako root (bez hesla, nebo se starým) a nastaví heslo root.
func NastavHesloTelnet(adresa, stare, nove string) error {
	if !PlatneHeslo(nove) {
		return errors.New("heslo může mít 1 až 64 znaků: písmena bez háčků, číslice a ! # % + , . : = ? @ ^ _ ~ -")
	}
	c, err := net.DialTimeout("tcp", net.JoinHostPort(adresa, telnetPort), 5*time.Second)
	if err != nil {
		return errors.New("telnet přijímače není dostupný (port 23)")
	}
	defer c.Close()
	t := &telnet{c: c}
	// přihlášení: login → (heslo) → výzva shellu; některé image pustí rovnou do shellu
	i, err := t.cekej(15*time.Second, "login:", "# ", "#")
	if err != nil {
		return err
	}
	if i == 0 {
		t.pis("root")
		j, err := t.cekej(10*time.Second, "assword:", "# ", "#", "incorrect")
		if err != nil {
			return err
		}
		if j == 0 {
			if stare == "" {
				return errors.New("root už heslo má – zadej ho nahoře do pole Heslo a dej Připojit")
			}
			t.pis(stare)
			if k, err := t.cekej(10*time.Second, "# ", "#", "incorrect", "login:"); err != nil || k >= 2 {
				return errors.New("přijímač chce přes telnet heslo a zadané staré heslo nesedí")
			}
		} else if j == 3 {
			return errors.New("přijímač přihlášení přes telnet odmítl")
		}
	}
	// chpasswd má busybox i plné systémy; když chybí, passwd interaktivně
	t.pis(`echo 'root:` + nove + `' | chpasswd >/dev/null 2>&1 && echo HESLO_OK_$((40+2)) || echo HESLO_CHYBA_$((40+2))`)
	k, err := t.cekej(15*time.Second, "HESLO_OK_42", "HESLO_CHYBA_42")
	if err != nil {
		return err
	}
	if k == 1 {
		t.pis("passwd root")
		for n := 0; n < 2; n++ {
			if _, err := t.cekej(10*time.Second, "assword:"); err != nil {
				return errors.New("heslo se přes telnet nepodařilo nastavit")
			}
			t.pis(nove)
		}
		t.pis(`echo HOTOVO_$((40+2))`)
		if _, err := t.cekej(10*time.Second, "HOTOVO_42"); err != nil {
			return errors.New("heslo se přes telnet nepodařilo nastavit")
		}
	}
	t.pis("exit")
	return nil
}

// ZmenHeslo změní heslo root na připojeném přijímači (sekce Přijímač, uživatel 28. 11.: „změnit heslo – zadat staré,
// pak nové 2×“). Staré heslo se ověří novým přihlášením, nové se nastaví přes chpasswd (jinak passwd) a hned se ověří;
// program pak dál používá nové.
func ZmenHeslo(stare, nove string) error {
	adresa, _, ok := Udaje()
	if !ok {
		return errors.New("přijímač není připojený")
	}
	if !PlatneHeslo(nove) {
		return errors.New("heslo může mít 1 až 64 znaků: písmena bez háčků, číslice a ! # % + , . : = ? @ ^ _ ~ -")
	}
	if os.Getenv("SAT_KLIC") == "" { // při zkouškách s klíčem nejde staré heslo ověřit přihlášením
		k, err := Vytoc(adresa, stare)
		if err != nil {
			if errors.Is(err, ErrHeslo) {
				return errors.New("staré heslo nesedí")
			}
			return err
		}
		k.Close()
	}
	o, err := PrikazVstup(`chpasswd 2>&1 || { read -r r; p=${r#root:}; printf '%s\n%s\n' "$p" "$p" | passwd root 2>&1; }; echo E2S_KONEC $?`, strings.NewReader("root:"+nove+"\n"))
	if err != nil && !strings.Contains(o, "E2S_KONEC") {
		return errors.New("heslo nejde změnit: " + Zkrat(o))
	}
	var k *ssh.Client
	for i := 0; i < 3; i++ {
		if k, err = Vytoc(adresa, nove); err == nil {
			break
		}
		time.Sleep(2 * time.Second)
	}
	if err != nil {
		return errors.New("heslo se změnilo, ale přihlášení novým heslem nejde ověřit: " + err.Error())
	}
	k.Close()
	mu.Lock()
	heslo = nove
	mu.Unlock()
	return nil
}
