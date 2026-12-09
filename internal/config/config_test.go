package config

import (
	"reflect"
	"testing"
)

// 留空表示跟随 CDP 浏览器，Normalize 不能把它固化成某个版本号。
func TestNormalizeKeepsAutoUserAgent(t *testing.T) {
	settings := DefaultSettings()
	if settings.Scraping.UserAgent != "" {
		t.Fatalf("默认配置应留空表示自动跟随，实际 %q", settings.Scraping.UserAgent)
	}
	settings.Scraping.UserAgent = "custom-agent/1.0"
	settings.Normalize()
	if settings.Scraping.UserAgent != "custom-agent/1.0" {
		t.Fatalf("自定义 UA 不应被覆盖，实际 %q", settings.Scraping.UserAgent)
	}
}

// 老版本热配置没有 user_agent 字段，解码后应保持空值（自动跟随），而不是写死旧版本。
func TestDecodeSettingsLegacyUserAgentStaysAuto(t *testing.T) {
	settings, err := DecodeSettings([]byte(`{"scraping":{"timeout_sec":30}}`))
	if err != nil {
		t.Fatal(err)
	}
	if settings.Scraping.UserAgent != "" {
		t.Fatalf("旧配置 UA 应保持为空，实际 %q", settings.Scraping.UserAgent)
	}
}

func TestResolveUserAgent(t *testing.T) {
	t.Cleanup(func() { SetRuntimeUserAgent("") })
	tests := []struct {
		name       string
		configured string
		runtime    string
		want       string
	}{
		{"explicit wins", "custom/1.0", "browser/2.0", "custom/1.0"},
		{"blank follows browser", "", "browser/2.0", "browser/2.0"},
		{"auto follows browser", "auto", "browser/2.0", "browser/2.0"},
		{"auto case insensitive", "AUTO", "browser/2.0", "browser/2.0"},
		{"blank without browser", "", "", DefaultUserAgent},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			SetRuntimeUserAgent(tc.runtime)
			got := ScrapingSettings{UserAgent: tc.configured}.ResolveUserAgent()
			if got != tc.want {
				t.Fatalf("ResolveUserAgent() = %q, want %q", got, tc.want)
			}
		})
	}
}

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
