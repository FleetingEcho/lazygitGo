package i18n

func init() {
	for language, entries := range map[string]map[string]string{
		"zh-Hans": {"My groups": "我的分组", "Open in": "打开方式"},
		"zh-Hant": {"My groups": "我的分組", "Open in": "開啟方式"},
		"ja":      {"My groups": "マイグループ", "Open in": "開く先"},
		"ko":      {"My groups": "내 그룹", "Open in": "열기 위치"},
		"es":      {"My groups": "Mis grupos", "Open in": "Abrir en"},
		"fr":      {"My groups": "Mes groupes", "Open in": "Ouvrir dans"},
	} {
		for english, localized := range entries {
			if _, exists := Translations[language][english]; !exists {
				Translations[language][english] = localized
			}
		}
	}
}
