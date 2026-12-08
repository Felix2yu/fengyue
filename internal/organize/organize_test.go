package organize

import "testing"

func TestRenderOptionalAndMissing(t *testing.T) {
	fields := map[string]string{
		"number": "ABC-123", "title": "Test", "studio": "STUDIO",
		"cd": "", "ext": ".mkv", "sub": "中字",
	}
	got := Render("{studio}/{number}{cd?}{ext}[ - {sub?}]", fields)
	want := "STUDIO/ABC-123.mkv - 中字"
	if got != want {
		t.Fatalf("render = %q, want %q", got, want)
	}
	delete(fields, "studio")
	got = Render("{studio}/{number}{ext}", fields)
	if got != "Unknown/ABC-123.mkv" {
		t.Fatalf("missing placeholder = %q", got)
	}
}

func TestEnsureInside(t *testing.T) {
	root := "/media/library"
	if err := ensureInside(root, "/media/library/ABC/abc.mkv"); err != nil {
		t.Fatal(err)
	}
	if err := ensureInside(root, "/media/other/abc.mkv"); err == nil {
		t.Fatal("escaping path accepted")
	}
}
