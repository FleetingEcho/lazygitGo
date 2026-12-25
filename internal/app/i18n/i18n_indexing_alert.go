package i18n

// The Search tab's notice while the index is being built.
func indexingAlertTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {
			"Loading the saved code search index. Your search will run as soon as it is ready.": "正在载入已保存的代码搜索索引。就绪后会立即执行你的搜索。",
			"Loading the saved code search index":                                               "正在载入已保存的代码搜索索引",
			"This folder is already indexed. Search is available in a moment.":                  "此文件夹已建立索引，稍候即可搜索。",
			"The search index is not ready yet":                                                 "搜索索引尚未就绪",
			"Indexing usually takes a few seconds, longer for a large repository.":              "建立索引通常只需几秒，大型仓库会更久。",
			"Search is available once it is ready.":                                             "就绪后即可搜索。",
		},
		"zh-Hant": {
			"Loading the saved code search index. Your search will run as soon as it is ready.": "正在載入已儲存的程式碼搜尋索引。就緒後會立即執行你的搜尋。",
			"Loading the saved code search index":                                               "正在載入已儲存的程式碼搜尋索引",
			"This folder is already indexed. Search is available in a moment.":                  "此資料夾已建立索引，稍候即可搜尋。",
			"The search index is not ready yet":                                                 "搜尋索引尚未就緒",
			"Indexing usually takes a few seconds, longer for a large repository.":              "建立索引通常只需幾秒，大型儲存庫會更久。",
			"Search is available once it is ready.":                                             "就緒後即可搜尋。",
		},
		"ja": {
			"Loading the saved code search index. Your search will run as soon as it is ready.": "保存済みのコード検索インデックスを読み込んでいます。準備ができしだい検索を実行します。",
			"Loading the saved code search index":                                               "保存済みのコード検索インデックスを読み込み中",
			"This folder is already indexed. Search is available in a moment.":                  "このフォルダーはインデックス作成済みです。まもなく検索できます。",
			"The search index is not ready yet":                                                 "検索インデックスはまだ準備中です",
			"Indexing usually takes a few seconds, longer for a large repository.":              "インデックス作成は通常数秒で終わりますが、大きなリポジトリではもっとかかります。",
			"Search is available once it is ready.":                                             "準備ができると検索できます。",
		},
		"es": {
			"Loading the saved code search index. Your search will run as soon as it is ready.": "Cargando el índice de búsqueda guardado. Tu búsqueda se ejecutará en cuanto esté listo.",
			"Loading the saved code search index":                                               "Cargando el índice de búsqueda de código guardado",
			"This folder is already indexed. Search is available in a moment.":                  "Esta carpeta ya está indexada. La búsqueda estará disponible en un momento.",
			"The search index is not ready yet":                                                 "El índice de búsqueda aún no está listo",
			"Indexing usually takes a few seconds, longer for a large repository.":              "La indexación suele tardar unos segundos, más en un repositorio grande.",
			"Search is available once it is ready.":                                             "La búsqueda estará disponible cuando esté listo.",
		},
		"fr": {
			"Loading the saved code search index. Your search will run as soon as it is ready.": "Chargement de l’index de recherche enregistré. Votre recherche s’exécutera dès qu’il sera prêt.",
			"Loading the saved code search index":                                               "Chargement de l’index de recherche de code enregistré",
			"This folder is already indexed. Search is available in a moment.":                  "Ce dossier est déjà indexé. La recherche sera disponible dans un instant.",
			"The search index is not ready yet":                                                 "L’index de recherche n’est pas encore prêt",
			"Indexing usually takes a few seconds, longer for a large repository.":              "L’indexation prend en général quelques secondes, plus pour un grand dépôt.",
			"Search is available once it is ready.":                                             "La recherche sera disponible dès qu’il sera prêt.",
		},
		"ko": {
			"Loading the saved code search index. Your search will run as soon as it is ready.": "저장된 코드 검색 인덱스를 불러오는 중입니다. 준비되는 대로 검색을 실행합니다.",
			"Loading the saved code search index":                                               "저장된 코드 검색 색인을 불러오는 중",
			"This folder is already indexed. Search is available in a moment.":                  "이 폴더는 이미 색인되었습니다. 곧 검색할 수 있습니다.",
			"The search index is not ready yet":                                                 "검색 색인이 아직 준비되지 않았습니다",
			"Indexing usually takes a few seconds, longer for a large repository.":              "색인은 보통 몇 초면 되지만, 큰 저장소는 더 걸립니다.",
			"Search is available once it is ready.":                                             "준비되면 검색할 수 있습니다.",
		},
	}
}

func addIndexingAlertWords(all catalogSet) {
	for language, additions := range indexingAlertTranslations() {
		catalog := all[language]
		for english, translated := range additions {
			catalog[english] = translated
		}
	}
}

func init() { register(addIndexingAlertWords) }
