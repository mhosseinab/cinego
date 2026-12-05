package normalize

import "testing"

func TestFold(t *testing.T) {
	cases := map[string]string{
		"Les Misérables":    "les miserables",
		"  The   MATRIX!! ": "the matrix",
		"Spécial \"Noël\"":  "special noel",
		"الرِّسالة":           "الرساله",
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
