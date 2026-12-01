package i18n

// The tooltip of the search index button while the index is being built.
var indexBuildingTipTranslations = map[string]map[string]string{
	"zh-Hans": {
		"Building the code search index. This can take a while, and it is what makes searching the whole codebase fast. Until it is ready, search uses ripgrep.": "正在构建代码搜索索引。可能需要一些时间，它能让整个代码库的搜索变得很快。在它就绪之前，搜索使用 ripgrep。",
		"Double-click to pause indexing.": "双击暂停索引。",
	},
	"zh-Hant": {
		"Building the code search index. This can take a while, and it is what makes searching the whole codebase fast. Until it is ready, search uses ripgrep.": "正在建置程式碼搜尋索引。可能需要一些時間，它能讓整個程式碼庫的搜尋變得很快。在它就緒之前，搜尋使用 ripgrep。",
		"Double-click to pause indexing.": "按兩下暫停索引。",
	},
	"ja": {
		"Building the code search index. This can take a while, and it is what makes searching the whole codebase fast. Until it is ready, search uses ripgrep.": "コード検索インデックスを構築しています。時間がかかることがありますが、コードベース全体の検索を高速にするためのものです。完了するまでは ripgrep で検索します。",
		"Double-click to pause indexing.": "ダブルクリックでインデックス作成を一時停止します。",
	},
	"es": {
		"Building the code search index. This can take a while, and it is what makes searching the whole codebase fast. Until it is ready, search uses ripgrep.": "Construyendo el índice de búsqueda de código. Puede tardar un poco y es lo que hace rápida la búsqueda en todo el código. Hasta que esté listo, la búsqueda usa ripgrep.",
		"Double-click to pause indexing.": "Haz doble clic para pausar la indexación.",
	},
	"fr": {
		"Building the code search index. This can take a while, and it is what makes searching the whole codebase fast. Until it is ready, search uses ripgrep.": "Construction de l'index de recherche de code. Cela peut prendre du temps ; c'est ce qui rend rapide la recherche dans tout le code. Tant qu'il n'est pas prêt, la recherche utilise ripgrep.",
		"Double-click to pause indexing.": "Double-cliquez pour mettre l'indexation en pause.",
	},
}

func init() {
	for language, additions := range indexBuildingTipTranslations {
		catalog := Translations[language]
		for english, translated := range additions {
			catalog[english] = translated
		}
	}
}
