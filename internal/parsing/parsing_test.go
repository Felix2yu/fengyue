package parsing

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseNumber(t *testing.T) {
	cases := map[string]string{
		"/media/ABC-123/ABC-123.mkv":       "ABC-123",
		"DEF456.mp4":                       "DEF-456",
		"release 12345-678 [1080p].mkv":    "12345-678",
		"no-number-here.mkv":               "",
		"/data/GH789/gh789-C cracking.mkv": "GH-789",
	}
	for input, want := range cases {
		if got := ParseNumber(input); got != want {
			t.Errorf("ParseNumber(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestNormalizeNumber(t *testing.T) {
	cases := map[string]string{
		"  abp-123  ":      "ABP-123",
		"ABC123":           "ABC-123",
		"FC2-PPV-123456":   "FC2-PPV-123456",
		"123456":           "123456",
		"":                 "",
		"   ":              "",
		"not-a-number":     "",
		"hello-world-foo":  "",
		"abc":              "",
		"a":                "",
		"no-number-here!!": "",
	}
	for input, want := range cases {
		if got := NormalizeNumber(input); got != want {
			t.Errorf("NormalizeNumber(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestDetectContentTypeAndMosaic(t *testing.T) {
	if got := DetectContentType("ABC-123", "/视频/国产/ABC-123.mp4"); got != "chinese" {
		t.Errorf("content type = %s", got)
	}
	if got := DetectContentType("FC2-12345", ""); got != "uncensored" {
		t.Errorf("content type = %s", got)
	}
	if got := DetectContentType("ABC-123", ""); got != "unknown" {
		t.Errorf("content type = %s", got)
	}
	if got := detectMosaic("ABC-123 [无码][破解].mkv"); got != "crack" {
		t.Errorf("mosaic = %s", got)
	}
	if got := detectMosaic("ABC-123 [流出].mkv"); got != "leak" {
		t.Errorf("mosaic = %s", got)
	}
}

func TestParsePathWithExternalSubtitle(t *testing.T) {
	dir := t.TempDir()
	video := filepath.Join(dir, "ABC-123 [1080p][无码].mkv")
	sub := filepath.Join(dir, "ABC-123.chs.srt")
	if err := os.WriteFile(video, []byte("v"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sub, []byte("s"), 0o644); err != nil {
		t.Fatal(err)
	}
	info := ParsePath(video, []string{".srt", ".ass"})
	if info.Number != "ABC-123" {
		t.Fatalf("number = %s", info.Number)
	}
	if info.Definition != "1080p" {
		t.Fatalf("definition = %s", info.Definition)
	}
	if info.Mosaic != "uncensored" {
		t.Fatalf("mosaic = %s", info.Mosaic)
	}
	if !info.HasSubtitle {
		t.Fatal("external subtitle not detected")
	}
}

func TestSanitizeSegment(t *testing.T) {
	if got := SanitizeSegment("  title. "); got != "title" {
		t.Errorf("sanitize = %q", got)
	}
	if got := SanitizeSegment("   "); got != "Unknown" {
		t.Errorf("sanitize = %q", got)
	}
}
