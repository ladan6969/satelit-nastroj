package picony

import "testing"

func TestZastinene(t *testing.T) {
	ls := "1_0_19_1002_1E14_FBFF_820000_0_0_0.png\n1_0_16_1002_1E14_FBFF_820000_0_0_0.png\n1_0_1_1002_1E14_FBFF_820000_0_0_0.png\n" +
		"1_0_2_1335_3EF_1_C00000_0_0_0.png\n1_0_19_AAAA_1_1_C00000_0_0_0.png\nlogo.png\n"
	k := map[string]bool{"1002_1E14_FBFF_820000": true, "1335_3EF_1_C00000": true}
	got := zastinene(ls, k)
	want := []string{"1_0_19_1002_1E14_FBFF_820000_0_0_0.png", "1_0_16_1002_1E14_FBFF_820000_0_0_0.png", "1_0_2_1335_3EF_1_C00000_0_0_0.png"}
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v", got)
		}
	}
}
