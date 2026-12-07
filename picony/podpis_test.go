package picony

import (
	"encoding/hex"
	"strings"
	"testing"
	"time"
)

func TestPodpis(t *testing.T) {
	puvID, puvSk := klicID, klicSkryty
	defer func() { klicID, klicSkryty = puvID, puvSk }()
	klicID, klicSkryty = "", ""
	if podepsany("a.ipk", time.Now()) != "" {
		t.Fatal("bez klíče nemá být odkaz")
	}
	k := []byte("0123456789abcdef0123456789abcdef")
	s := make([]byte, len(k))
	for i := range k {
		s[i] = k[i] ^ maska[i%len(maska)]
	}
	klicID, klicSkryty = "1", hex.EncodeToString(s)
	u := podepsany("enigma2-plugin-picons-srp-full.70x53-62x45.light.on.transparent_2026-11-09--00-41-44_all.ipk", time.Unix(1764340000, 0))
	// stejný výpočet jako PHP: hash_hmac('sha256', "<f>|1764340000", klíč)
	if !strings.HasPrefix(u, "https://ladan.cz/picony/stahnout.php?f=enigma2-plugin-picons-srp-full.70x53") || !strings.Contains(u, "&t=1764340000&k=1&s=") {
		t.Fatal(u)
	}
	t.Log(u)
}

// s klíčem ze sestavení (-ldflags): vypíše podpis pro pevný čas – porovná ho sestavit/kontrola s PHP
func TestPodpisSestaveni(t *testing.T) {
	if klicID == "" {
		t.Skip("bez klíče")
	}
	t.Log(podepsany("x.ipk", time.Unix(1764340000, 0)))
}
