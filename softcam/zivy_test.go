package softcam

import (
	"io"
	"net/http"
	"os"
	"strings"
	"testing"

	"satelit-nastroj/picony"
)

// s klíčem ze sestavení: podepsané stažení oscam.srvid z ladan.cz
func TestZivySrvid(t *testing.T) {
	u := picony.PodepsanyOdkaz(srvidSoubor)
	if u == "" || os.Getenv("SAT_ZIVE") == "" {
		t.Skip("bez klíče nebo SAT_ZIVE")
	}
	r, err := http.Get(u)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(r.Body)
	if r.StatusCode != 200 || strings.Count(string(b), "\n") < 500 || !strings.Contains(string(b), "|Canal+|") {
		t.Fatalf("%d %d B", r.StatusCode, len(b))
	}
	t.Logf("srvid %d B", len(b))
}
