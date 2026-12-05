package tsv

import (
	"errors"
	"io"
	"testing"
)

func TestReaderFixture(t *testing.T) {
	r, err := Open("../../testdata/fixtures/title.basics.tsv.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()
	if len(r.Header) != 9 || r.Header[0] != "tconst" {
		t.Fatalf("header = %v", r.Header)
	}
	n := 0
	var quoted string
	for {
		f, err := r.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if len(f) != 9 {
			t.Fatalf("line %d: %d fields", r.Line(), len(f))
		}
		if f[0] == "tt5555558" {
			quoted = f[2]
		}
		n++
	}
	if n != 11 {
		t.Fatalf("rows = %d", n)
	}
	if quoted != `Spécial "Noël"` {
		t.Fatalf("quotes must be literal, got %q", quoted)
	}
}

func TestHelpers(t *testing.T) {
	if Str(Null) != nil || Int(Null) != nil || Float(Null) != nil || List(Null) != nil {
		t.Fatal(`\N must map to nil`)
	}
	if Int("1999") != int64(1999) || Float("8.7") != 8.7 {
		t.Fatal("parse")
	}
	if l := List("a,b"); len(l) != 2 || l[1] != "b" {
		t.Fatal(l)
	}
	if id, ok := ID("tt0133093", "tt"); !ok || id != 133093 {
		t.Fatal(id)
	}
	if _, ok := ID("nm1", "tt"); ok {
		t.Fatal("prefix")
	}
}
