package softcam

import "testing"

func TestSrvid2(t *testing.T) {
	v := string(naSrvid2([]byte("# hlava\n\n0B00,0624:0302|Canal+|Nat Geo HD|\n0624:100D|Canal+|(18+) Hustler TV CZ|TV|popis\n0500@051910:3392|M7|Prima HD\nblbost\n")))
	c := "# hlava\n\n0302:0B00,0624|Nat Geo HD|||Canal+\n100D:0624|(18+) Hustler TV CZ|TV|popis|Canal+\n3392:0500@051910|Prima HD|||M7\n"
	if v != c {
		t.Fatalf("%q", v)
	}
}
