package i18n

// addMissing adds words, in the order zh-Hans, zh-Hant, ja, es, fr and ko, and
// keeps the ones the catalogs already have.
func addMissing(words map[string][6]string) {
	for key, values := range words {
		for i, lang := range [...]string{"zh-Hans", "zh-Hant", "ja", "es", "fr", "ko"} {
			if _, known := Translations[lang][key]; !known {
				Translations[lang][key] = values[i]
			}
		}
	}
}

// The words of the commit toolbar.
func init() {
	addMissing(map[string][6]string{
		"More": {
			"更多",
			"更多",
			"その他",
			"Más",
			"Plus",
			"더 보기",
		},
		// The upper end of a scale that starts at "Less".
		"More (scale)": {
			"多",
			"多",
			"多",
			"Más",
			"Plus",
			"많음",
		},
	})
}
