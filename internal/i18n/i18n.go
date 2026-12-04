// Package i18n embeds Cove's ARB/ICU message catalogs and integrates them
// with MyGo's CLDR-backed i18n runtime (github.com/egoist/mygo/i18n).
package i18n

import (
	"embed"
	"io/fs"

	mygoi18n "github.com/egoist/mygo/i18n"
	_ "github.com/egoist/mygo/locales/zh-Hans"
)

//go:embed locales/*.json
var localeFiles embed.FS

// Supported lists the BCP 47 locales bundled with Cove.
var Supported = []string{"en", "zh-Hans"}

var catalog *mygoi18n.Catalog

func init() {
	sub, err := fs.Sub(localeFiles, "locales")
	if err != nil {
		panic("cove/internal/i18n: sub locales: " + err.Error())
	}
	cat, err := mygoi18n.NewCatalog(sub, "en")
	if err != nil {
		panic("cove/internal/i18n: load catalog: " + err.Error())
	}
	catalog = cat
	mygoi18n.Register(cat)
}

// Normalize resolves any BCP 47 / POSIX locale tag (such as "zh-CN", "zh_CN.UTF-8",
// or "en-US") to one of Cove's Supported locales using CLDR matching.
func Normalize(tag string) string {
	norm := mygoi18n.Normalize(tag)
	if norm == "" {
		return "en"
	}
	if matched := mygoi18n.Match([]string{norm}, Supported); matched != "" {
		return matched
	}
	return "en"
}

// T formats a message with no placeholders in the given locale.
func T(locale, key string) string {
	return catalog.Format(Normalize(locale), key, nil)
}

// Tf formats an ICU MessageFormat message with placeholder arguments in locale.
func Tf(locale, key string, args map[string]any) string {
	return catalog.Format(Normalize(locale), key, args)
}

// NextLocale cycles between Cove's bundled languages.
func NextLocale(current string) string {
	if Normalize(current) == "zh-Hans" {
		return "en"
	}
	return "zh-Hans"
}

// ShortLabel returns the compact button indicator for the active locale.
func ShortLabel(locale string) string {
	if Normalize(locale) == "zh-Hans" {
		return "中文"
	}
	return "EN"
}
