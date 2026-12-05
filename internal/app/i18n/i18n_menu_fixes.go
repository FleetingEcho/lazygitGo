package i18n

// The file menu's Blame that opens the built-in editor is told apart from the
// one that blames in place.
var menuFixTranslations = map[string]map[string]string{
	"zh-Hans": {"Blame in built-in editor": "在内置编辑器中查看 Blame"},
	"zh-Hant": {"Blame in built-in editor": "在內建編輯器中檢視 Blame"},
	"ja":      {"Blame in built-in editor": "内蔵エディターで Blame を開く"},
	"es":      {"Blame in built-in editor": "Blame en el editor integrado"},
	"fr":      {"Blame in built-in editor": "Blame dans l'éditeur intégré"},
}

func init() {
	for language, additions := range menuFixTranslations {
		catalog := Translations[language]
		for english, translated := range additions {
			catalog[english] = translated
		}
	}
}
