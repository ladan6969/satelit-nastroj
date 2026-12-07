package picony

// Vlastní picony kanálů z editoru kanálů (28. 11. 2026, převzato z e2 SAT Editoru – Picons editor). Kopie každého
// vlastního piconu leží v <picon>/.e2studio-vlastni; po nahrání balíku se vrátí na místo, takže je balík ani odklizení
// zastíněných piconů nepřepíše.

import "satelit-nastroj/box"

const Vlastni = ".e2studio-vlastni"

// obnovVlastni vrátí vlastní picony po nahrání balíku (a vytáhne je z .zastinene)
func obnovVlastni(dir string) int {
	o, _ := box.Prikaz(`cd "` + dir + `" 2>/dev/null && [ -d ` + Vlastni + ` ] || exit 0; n=0
for f in ` + Vlastni + `/*.png; do [ -f "$f" ] || continue; b=${f##*/}; cp -f "$f" "$b" && rm -f "` + dir + `.zastinene/$b" && n=$((n+1)); done; echo "N=$n"`)
	return atoi(after(o, "N="))
}

func after(s, p string) string {
	for i := 0; i+len(p) <= len(s); i++ {
		if s[i:i+len(p)] == p {
			return s[i+len(p):]
		}
	}
	return ""
}
