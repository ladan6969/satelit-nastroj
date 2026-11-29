package image

import (
	"os"
	"testing"

	"satelit-nastroj/box"
)

func TestZivyOprav(t *testing.T) {
	if os.Getenv("SAT_TEST_IP") == "" || os.Getenv("SAT_OPRAV") == "" {
		t.Skip()
	}
	if err := box.Pripoj(os.Getenv("SAT_TEST_IP"), os.Getenv("SAT_TEST_HESLO")); err != nil {
		t.Fatal(err)
	}
	p, _ := InfoPrijimace()
	if len(p.Nepripojene) == 0 {
		t.Skip("nic nepřipojeného")
	}
	txt, err := OpravDisk(p.Nepripojene[0].Dev)
	t.Log(txt, err)
	p, _ = InfoPrijimace()
	t.Logf("po: disky %+v nepřipojené %+v", p.Disky, p.Nepripojene)
}
