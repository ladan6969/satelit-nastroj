package image

import (
	"os"
	"testing"

	"satelit-nastroj/box"
)

// SAT_TEST_IP=… SAT_TEST_HESLO=… SAT_PRIPOJ=1 go test -run ZivyPripoj ./image – připojí první nepřipojenou flashku
func TestZivyPripoj(t *testing.T) {
	if os.Getenv("SAT_TEST_IP") == "" || os.Getenv("SAT_PRIPOJ") == "" {
		t.Skip()
	}
	if err := box.Pripoj(os.Getenv("SAT_TEST_IP"), os.Getenv("SAT_TEST_HESLO")); err != nil {
		t.Fatal(err)
	}
	p, _ := InfoPrijimace()
	t.Logf("disky %+v nepřipojené %+v", p.Disky, p.Nepripojene)
	if len(p.Nepripojene) == 0 {
		t.Skip("nic nepřipojeného")
	}
	txt, err := PripojDisk(p.Nepripojene[0].Dev)
	if err != nil {
		t.Fatal(err)
	}
	t.Log(txt)
	p, _ = InfoPrijimace()
	t.Logf("po: disky %+v nepřipojené %+v", p.Disky, p.Nepripojene)
	potreba, disk, _, _, _ := Misto(171<<20, 0)
	t.Logf("místo pro image 171 MB: potřeba %d MB → %q", potreba, disk)
}
