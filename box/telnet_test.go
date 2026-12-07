package box

import (
	"bufio"
	"net"
	"strings"
	"testing"
)

// simulace telnetu čerstvého image: vyjednávání, login bez hesla, chpasswd (nebo jeho chybění → passwd)
func falesnyTelnet(t *testing.T, chpasswd bool, prikazy *[]string, hotovo chan struct{}) string {
	return falesnyTelnetH(t, chpasswd, false, prikazy, hotovo)
}

// sHeslem: telnet chce heslo root (root heslo má)
func falesnyTelnetH(t *testing.T, chpasswd, sHeslem bool, prikazy *[]string, hotovo chan struct{}) string {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		c, err := l.Accept()
		if err != nil {
			return
		}
		defer close(hotovo)
		defer c.Close()
		defer l.Close()
		c.Write([]byte{255, 251, 1, 255, 251, 3, 255, 253, 24}) // WILL ECHO, WILL SGA, DO TTYPE
		c.Write([]byte("\r\nopenATV 7.5 gbue4k\r\n\r\ngbue4k login: "))
		r := bufio.NewReader(c)
		radek := func() string {
			for {
				s, err := r.ReadString('\n')
				if err != nil {
					return ""
				}
				s = strings.TrimLeft(s, "\xff\xfb\xfc\xfd\xfe\x01\x03\x18")
				if s = strings.TrimSpace(s); s != "" {
					return s
				}
			}
		}
		if radek() != "root" {
			return
		}
		if sHeslem {
			c.Write([]byte("Password: "))
			if radek() != "tajne" {
				c.Write([]byte("\r\nLogin incorrect\r\ngbue4k login: "))
				return
			}
		}
		c.Write([]byte("root@gbue4k:~# "))
		for {
			s := radek()
			if s == "" {
				return
			}
			*prikazy = append(*prikazy, s)
			switch {
			case strings.Contains(s, "chpasswd"):
				if chpasswd {
					c.Write([]byte(s + "\r\nHESLO_OK_42\r\nroot@gbue4k:~# "))
				} else {
					c.Write([]byte(s + "\r\nHESLO_CHYBA_42\r\nroot@gbue4k:~# "))
				}
			case s == "passwd root":
				c.Write([]byte("Changing password for root\r\nNew password: "))
				radek()
				c.Write([]byte("\r\nRetype password: "))
				radek()
				c.Write([]byte("\r\npasswd: password for root changed by root\r\nroot@gbue4k:~# "))
			case strings.HasPrefix(s, "echo HOTOVO"):
				c.Write([]byte(s + "\r\nHOTOVO_42\r\nroot@gbue4k:~# "))
			case s == "exit":
				return
			}
		}
	}()
	return l.Addr().String()
}

func TestHesloTelnet(t *testing.T) {
	for _, ch := range []bool{true, false} {
		var p []string
		hotovo := make(chan struct{})
		a := falesnyTelnet(t, ch, &p, hotovo)
		host, port, _ := net.SplitHostPort(a)
		puv := telnetPort
		telnetPort = port
		err := NastavHesloTelnet(host, "", "Nove.Heslo1")
		telnetPort = puv
		if err != nil {
			t.Fatal(ch, err, p)
		}
		<-hotovo
		s := strings.Join(p, "|")
		if !strings.Contains(s, "root:Nove.Heslo1") || ch == strings.Contains(s, "passwd root") || !strings.HasSuffix(s, "exit") {
			t.Fatal(ch, s)
		}
	}
	if NastavHesloTelnet("127.0.0.1", "", "s mezerou") == nil || NastavHesloTelnet("127.0.0.1", "", "a'b") == nil {
		t.Fatal("neplatné heslo má selhat")
	}
}

func TestTelnetBezHesla(t *testing.T) {
	for _, sh := range []bool{false, true} {
		var p []string
		hotovo := make(chan struct{})
		a := falesnyTelnetH(t, true, sh, &p, hotovo)
		host, port, _ := net.SplitHostPort(a)
		puv := telnetPort
		telnetPort = port
		bez := TelnetBezHesla(host)
		telnetPort = puv
		if bez == sh {
			t.Fatalf("s heslem %v: TelnetBezHesla = %v", sh, bez)
		}
	}
	telnetPort = "1"
	if TelnetBezHesla("127.0.0.1") {
		t.Fatal("zavřený telnet")
	}
	telnetPort = "23"
}
