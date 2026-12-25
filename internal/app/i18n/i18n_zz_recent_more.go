package i18n

// Repositories under More on Home.
func addRecentMoreWords(all catalogSet) {
	for language, words := range map[string]map[string]string{
		"zh-Hans": {"Move to More": "移到“更多”", "Move back to the list": "移回列表"},
		"zh-Hant": {"Move to More": "移到「更多」", "Move back to the list": "移回清單"},
		"ja":      {"Move to More": "「その他」に移動", "Move back to the list": "リストに戻す"},
		"ko":      {"Move to More": "‘더 보기’로 이동", "Move back to the list": "목록으로 되돌리기"},
		"es":      {"Move to More": "Mover a Más", "Move back to the list": "Devolver a la lista"},
		"fr":      {"Move to More": "Déplacer vers Plus", "Move back to the list": "Remettre dans la liste"},
	} {
		for source, translated := range words {
			all[language][source] = translated
		}
	}
}

func init() { register(addRecentMoreWords) }
