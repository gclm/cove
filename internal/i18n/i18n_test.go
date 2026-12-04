package i18n

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestCatalogKeyParity(t *testing.T) {
	readKeys := func(name string) map[string]string {
		raw, err := localeFiles.ReadFile("locales/" + name)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		var m map[string]string
		if err := json.Unmarshal(raw, &m); err != nil {
			t.Fatalf("unmarshal %s: %v", name, err)
		}
		return m
	}

	en := readKeys("en.json")
	zh := readKeys("zh-Hans.json")

	for k := range en {
		if strings.HasPrefix(k, "@") {
			continue
		}
		if _, ok := zh[k]; !ok {
			t.Errorf("key %q present in en.json but missing in zh-Hans.json", k)
		}
	}
	for k := range zh {
		if strings.HasPrefix(k, "@") {
			continue
		}
		if _, ok := en[k]; !ok {
			t.Errorf("key %q present in zh-Hans.json but missing in en.json", k)
		}
	}
}

func TestNormalizeAndFormat(t *testing.T) {
	if got := Normalize("zh_CN.UTF-8"); got != "zh-Hans" {
		t.Fatalf("expected zh-Hans for zh_CN.UTF-8, got %q", got)
	}
	if got := Normalize("en-US"); got != "en" {
		t.Fatalf("expected en for en-US, got %q", got)
	}
	if got := Normalize(""); got != "en" {
		t.Fatalf("expected en fallback for empty tag, got %q", got)
	}

	if got := Tf("en", "tab.diffCount", map[string]any{"count": 3}); got != "Diff 3" {
		t.Fatalf("unexpected en formatted diffCount: %q", got)
	}
	if got := Tf("zh-Hans", "menu.splitAriaPrefix", map[string]any{"dir": "下"}); got != "移至拆分 下" {
		t.Fatalf("unexpected zh-Hans formatted splitAriaPrefix: %q", got)
	}
	if got := T("zh-Hans", "menu.moveToSplit"); got != "将标签页移至拆分" {
		t.Fatalf("unexpected zh-Hans menu.moveToSplit: %q", got)
	}
}
