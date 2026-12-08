package web

import (
	"io/fs"
	"testing"
)

func TestFSMatchesHasBuild(t *testing.T) {
	built := HasBuild()
	sub, err := FS()
	if err != nil {
		t.Fatal(err)
	}
	found := false
	err = fs.WalkDir(sub, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path == "index.html" {
			found = true
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if found != built {
		t.Fatalf("HasBuild()=%t but index.html found=%t", built, found)
	}
	if !built {
		return
	}
	data, err := fs.ReadFile(sub, "index.html")
	if err != nil || len(data) == 0 {
		t.Fatalf("index.html unreadable: %v", err)
	}
}
