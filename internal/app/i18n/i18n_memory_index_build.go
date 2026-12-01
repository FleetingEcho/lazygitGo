package i18n

// The part of the memory details panel that only shows while a tab is building
// its code search index.
var memoryIndexBuildTranslations = map[string]map[string]string{
	"zh-Hans": {
		"Search index build (temporary)": "搜索索引构建（临时）",
		"Held by the build":              "构建占用",
		"What building this tab's code search index holds on top of what the tab held before it began. Estimated from the Go heap.": "构建此标签页代码搜索索引时，在构建开始前已占用内存之外额外占用的内存。根据 Go 堆估算。",
		"Files processed": "已处理文件",
		"Shown only while the index is being built. When it finishes this memory is freed and given back to the system, and this section disappears.": "仅在构建索引期间显示。构建结束后，这部分内存会被释放并归还系统，此区域随之消失。",
	},
	"zh-Hant": {
		"Search index build (temporary)": "搜尋索引建置（暫時）",
		"Held by the build":              "建置佔用",
		"What building this tab's code search index holds on top of what the tab held before it began. Estimated from the Go heap.": "建置此分頁程式碼搜尋索引時，在建置開始前已佔用記憶體之外額外佔用的記憶體。依 Go 堆積估算。",
		"Files processed": "已處理檔案",
		"Shown only while the index is being built. When it finishes this memory is freed and given back to the system, and this section disappears.": "僅在建置索引期間顯示。建置結束後，這部分記憶體會被釋放並歸還系統，此區域隨之消失。",
	},
	"ja": {
		"Search index build (temporary)": "検索インデックスの構築（一時的）",
		"Held by the build":              "構築が保持",
		"What building this tab's code search index holds on top of what the tab held before it began. Estimated from the Go heap.": "このタブのコード検索インデックスの構築が、開始前にタブが保持していたメモリに加えて保持している量です。Go ヒープから推定しています。",
		"Files processed": "処理済みファイル",
		"Shown only while the index is being built. When it finishes this memory is freed and given back to the system, and this section disappears.": "インデックスの構築中だけ表示されます。完了するとこのメモリは解放されてシステムに返され、この欄は消えます。",
	},
	"es": {
		"Search index build (temporary)": "Construcción del índice de búsqueda (temporal)",
		"Held by the build":              "Retenida por la construcción",
		"What building this tab's code search index holds on top of what the tab held before it began. Estimated from the Go heap.": "Lo que retiene la construcción del índice de búsqueda de código de esta pestaña, además de lo que la pestaña retenía antes de empezar. Estimado a partir del heap de Go.",
		"Files processed": "Archivos procesados",
		"Shown only while the index is being built. When it finishes this memory is freed and given back to the system, and this section disappears.": "Solo se muestra mientras se construye el índice. Al terminar, esta memoria se libera y se devuelve al sistema, y esta sección desaparece.",
	},
	"fr": {
		"Search index build (temporary)": "Construction de l'index de recherche (temporaire)",
		"Held by the build":              "Détenue par la construction",
		"What building this tab's code search index holds on top of what the tab held before it began. Estimated from the Go heap.": "Ce que la construction de l'index de recherche de code de cet onglet détient en plus de ce que l'onglet détenait avant de commencer. Estimé à partir du tas Go.",
		"Files processed": "Fichiers traités",
		"Shown only while the index is being built. When it finishes this memory is freed and given back to the system, and this section disappears.": "Affichée uniquement pendant la construction de l'index. À la fin, cette mémoire est libérée et rendue au système, et cette section disparaît.",
	},
}

func init() {
	for language, additions := range memoryIndexBuildTranslations {
		catalog := Translations[language]
		for english, translated := range additions {
			catalog[english] = translated
		}
	}
}
