package i18n

// The pull request page's saved searches.
var requestSearchTranslations = map[string]map[string]string{
	"zh-Hans": {
		"Searches":                   "搜索记录",
		"Pinned and recent searches": "已固定和最近的搜索",
		"No saved searches yet":      "还没有保存的搜索",
		"Pin current search":         "固定当前搜索",
		"Unpin current search":       "取消固定当前搜索",
		"Remove current search":      "移除当前搜索",
		"Clear search history":       "清除搜索记录",
		"Unpin":                      "取消固定",
	},
	"zh-Hant": {
		"Searches":                   "搜尋記錄",
		"Pinned and recent searches": "已釘選和最近的搜尋",
		"No saved searches yet":      "還沒有儲存的搜尋",
		"Pin current search":         "釘選目前搜尋",
		"Unpin current search":       "取消釘選目前搜尋",
		"Remove current search":      "移除目前搜尋",
		"Clear search history":       "清除搜尋記錄",
		"Unpin":                      "取消釘選",
	},
	"ja": {
		"Searches":                   "検索履歴",
		"Pinned and recent searches": "固定した検索と最近の検索",
		"No saved searches yet":      "保存された検索はまだありません",
		"Pin current search":         "現在の検索を固定",
		"Unpin current search":       "現在の検索の固定を解除",
		"Remove current search":      "現在の検索を削除",
		"Clear search history":       "検索履歴を消去",
		"Unpin":                      "固定を解除",
	},
	"es": {
		"Searches":                   "Búsquedas",
		"Pinned and recent searches": "Búsquedas fijadas y recientes",
		"No saved searches yet":      "Aún no hay búsquedas guardadas",
		"Pin current search":         "Fijar la búsqueda actual",
		"Unpin current search":       "Desfijar la búsqueda actual",
		"Remove current search":      "Quitar la búsqueda actual",
		"Clear search history":       "Borrar el historial de búsqueda",
		"Unpin":                      "Desfijar",
	},
	"fr": {
		"Searches":                   "Recherches",
		"Pinned and recent searches": "Recherches épinglées et récentes",
		"No saved searches yet":      "Aucune recherche enregistrée",
		"Pin current search":         "Épingler la recherche actuelle",
		"Unpin current search":       "Désépingler la recherche actuelle",
		"Remove current search":      "Retirer la recherche actuelle",
		"Clear search history":       "Effacer l’historique de recherche",
		"Unpin":                      "Désépingler",
	},
}

func init() {
	for language, additions := range requestSearchTranslations {
		catalog := Translations[language]
		for english, translated := range additions {
			catalog[english] = translated
		}
	}
}
