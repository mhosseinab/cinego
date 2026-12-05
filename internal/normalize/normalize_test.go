package normalize

import "testing"

func TestFold(t *testing.T) {
	cases := map[string]string{
		"Les Misérables":    "les miserables",
		"  The   MATRIX!! ": "the matrix",
		"Spécial \"Noël\"":  "special noel",
		"الرِّسالة":         "الرساله",
		"الرسالة":           "الرساله",
		"جدايي":             "جدایی",
		"جدایی":             "جدایی",
		"Матрица":           "матрица",
		"أحمد":              "احمد",
		"":                  "",
	}
	for in, want := range cases {
		if got := Fold(in); got != want {
			t.Errorf("Fold(%q) = %q, want %q", in, got, want)
		}
	}
}

// The ASCII fast path must agree with the general path on every ASCII input.
func TestFoldASCIIMatchesUnicode(t *testing.T) {
	inputs := []string{"", "  ", "The Matrix", "Star Wars: Episode IV - A New Hope", "WALL·E"[:4],
		"Se7en", "M*A*S*H", "  leading and trailing  ", "a--b__c", "100% Love!!", "\t\x01x\x7fY"}
	for c := 0; c < 0x80; c++ {
		inputs = append(inputs, "x"+string(rune(c))+"Y")
	}
	for _, in := range inputs {
		fast, ok := foldASCII(in)
		if !ok {
			t.Fatalf("%q reported non-ASCII", in)
		}
		if slow := foldUnicode(in); fast != slow {
			t.Errorf("Fold(%q): fast %q, slow %q", in, fast, slow)
		}
	}
	if _, ok := foldASCII("café"); ok {
		t.Error("non-ASCII must fall back")
	}
}

func BenchmarkFold(b *testing.B) {
	for _, in := range []string{"The Lord of the Rings: The Return of the King", "Le Fabuleux Destin d'Amélie Poulain"} {
		b.Run(in[:8], func(b *testing.B) {
			for b.Loop() {
				Fold(in)
			}
		})
	}
}
