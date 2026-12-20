package i18n

// The code search index button where the index cannot be built (Windows).
var searchIndexUnsupportedTranslations = map[string]map[string]string{
	"zh-Hans": {
		"Code search index is not available": "代码搜索索引不可用",
		"Previous search indexes":            "以前的搜索索引",
		"Search indexes left by an earlier version. This version builds its own indexes, so these are no longer used and can be deleted.": "早期版本留下的搜索索引。此版本会自行建立索引，这些已不再使用，可以删除。",
		"Search needs the code search index. Build it with the index button, then search again.":                                          "搜索需要代码搜索索引。请用索引按钮建立索引，然后再搜索。",
		"This platform cannot build the code search index yet, so search is unavailable.":                                                 "此平台暂时无法建立代码搜索索引，搜索不可用。",
	},
	"zh-Hant": {
		"Code search index is not available": "程式碼搜尋索引無法使用",
		"Previous search indexes":            "先前的搜尋索引",
		"Search indexes left by an earlier version. This version builds its own indexes, so these are no longer used and can be deleted.": "早期版本留下的搜尋索引。此版本會自行建立索引，這些已不再使用，可以刪除。",
		"Search needs the code search index. Build it with the index button, then search again.":                                          "搜尋需要程式碼搜尋索引。請用索引按鈕建立索引，然後再搜尋。",
		"This platform cannot build the code search index yet, so search is unavailable.":                                                 "此平台暫時無法建立程式碼搜尋索引，搜尋無法使用。",
	},
	"ja": {
		"Code search index is not available": "コード検索インデックスは利用できません",
		"Previous search indexes":            "以前の検索インデックス",
		"Search indexes left by an earlier version. This version builds its own indexes, so these are no longer used and can be deleted.": "以前のバージョンが残した検索インデックスです。このバージョンは独自のインデックスを作成するため、これらはもう使われず、削除できます。",
		"Search needs the code search index. Build it with the index button, then search again.":                                          "検索にはコード検索インデックスが必要です。インデックスボタンで作成してから、もう一度検索してください。",
		"This platform cannot build the code search index yet, so search is unavailable.":                                                 "このプラットフォームではまだコード検索インデックスを作成できないため、検索は利用できません。",
	},
	"es": {
		"Code search index is not available": "El índice de búsqueda de código no está disponible",
		"Previous search indexes":            "Índices de búsqueda anteriores",
		"Search indexes left by an earlier version. This version builds its own indexes, so these are no longer used and can be deleted.": "Índices de búsqueda que dejó una versión anterior. Esta versión crea los suyos, así que ya no se usan y se pueden borrar.",
		"Search needs the code search index. Build it with the index button, then search again.":                                          "La búsqueda necesita el índice de búsqueda de código. Créalo con el botón de índice y vuelve a buscar.",
		"This platform cannot build the code search index yet, so search is unavailable.":                                                 "Esta plataforma aún no puede crear el índice de búsqueda de código, así que la búsqueda no está disponible.",
	},
	"fr": {
		"Code search index is not available": "L'index de recherche de code n'est pas disponible",
		"Previous search indexes":            "Anciens index de recherche",
		"Search indexes left by an earlier version. This version builds its own indexes, so these are no longer used and can be deleted.": "Index de recherche laissés par une version précédente. Cette version crée les siens : ceux-ci ne servent plus et peuvent être supprimés.",
		"Search needs the code search index. Build it with the index button, then search again.":                                          "La recherche nécessite l'index de recherche de code. Créez-le avec le bouton d'index, puis relancez la recherche.",
		"This platform cannot build the code search index yet, so search is unavailable.":                                                 "Cette plateforme ne peut pas encore créer l'index de recherche de code, la recherche est donc indisponible.",
	},
}

func init() {
	catalogs := map[string]map[string]string{"zh-Hans": ZhHans, "zh-Hant": zhHant, "ja": japanese, "es": spanish, "fr": french}
	for language, additions := range searchIndexUnsupportedTranslations {
		for english, translated := range additions {
			catalogs[language][english] = translated
		}
	}
}
