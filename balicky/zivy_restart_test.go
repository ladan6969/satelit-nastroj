package balicky

import (
	"archive/zip"
	"bytes"
	"io"
	"os"
	"strings"
	"testing"

	"satelit-nastroj/box"
	"satelit-nastroj/prubeh"
)

func TestZivyRestartObnova(t *testing.T) {
	if os.Getenv("SAT_TEST_IP") == "" || os.Getenv("SAT_RESTART") == "" {
		t.Skip()
	}
	if err := box.Pripoj(os.Getenv("SAT_TEST_IP"), os.Getenv("SAT_TEST_HESLO")); err != nil {
		t.Fatal(err)
	}
	p := &prubeh.Prubeh{}
	if err := restartujSoftcam(p); err != nil {
		t.Fatal(err, p.Log())
	}
	t.Log(p.Log())
	// záloha → v ZIPu složka přejmenovaná na …/oscam → obnova do oscam-stable
	data, _, err := ZalohaEmu()
	if err != nil {
		t.Fatal(err)
	}
	z, _ := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	for _, f := range z.File {
		r, _ := f.Open()
		x, _ := io.ReadAll(r)
		r.Close()
		jm := strings.Replace(f.Name, "config/oscam-stable/", "config/oscam/", 1)
		o, _ := w.Create(jm)
		o.Write(x)
	}
	w.Close()
	pred, _ := box.Prikaz(`cd /etc/tuxbox/config/oscam-stable && md5sum oscam.conf oscam.server oscam.user`)
	txt, err := ObnovEmu(b.Bytes(), "/etc/tuxbox/config/oscam-stable")
	if err != nil {
		t.Fatal(err)
	}
	t.Log(txt)
	po, _ := box.Prikaz(`cd /etc/tuxbox/config/oscam-stable && md5sum oscam.conf oscam.server oscam.user; ls -d /etc/tuxbox/config/oscam 2>&1`)
	t.Log(po)
	if !strings.HasPrefix(po, strings.TrimSpace(pred)) || !strings.Contains(po, "No such file") {
		t.Fatal("obnova nešla do zvolené složky")
	}
}
