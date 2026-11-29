package picony

import (
	"os"
	"testing"

	"satelit-nastroj/prubeh"
)

// s klíčem ze sestavení: skutečné stažení nejmenšího balíku z ladan.cz přes podepsaný odkaz
func TestZivyStazeniLadan(t *testing.T) {
	if klicID == "" || os.Getenv("SAT_ZIVE") == "" {
		t.Skip("bez klíče nebo SAT_ZIVE")
	}
	_, as := hostovane()
	var a *asset
	for i := range as {
		if a == nil || as[i].Size < a.Size {
			a = &as[i]
		}
	}
	if a == nil {
		t.Fatal("nabídka z ladan.cz je prázdná")
	}
	f, err := stahni(*a, &prubeh.Prubeh{})
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(f)
	st, _ := os.Stat(f)
	if st.Size() != a.Size {
		t.Fatalf("velikost %d, čekám %d", st.Size(), a.Size)
	}
	t.Logf("staženo %s (%d B)", a.Name, st.Size())
}
