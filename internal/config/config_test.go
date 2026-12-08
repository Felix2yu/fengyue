package config

import (
	"reflect"
	"testing"
)

func TestLoadSplitsSafeDirsBySpaceAndComma(t *testing.T) {
	t.Setenv("FENGYUE_DATA_DIR", "/tmp/fengyue-config-test")
	t.Setenv("FENGYUE_SAFE_DIRS", "/app/data /media,/other")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"/app/data", "/media", "/other"}
	if !reflect.DeepEqual(cfg.SafeDirs, want) {
		t.Fatalf("SafeDirs = %v, want %v", cfg.SafeDirs, want)
	}
}
