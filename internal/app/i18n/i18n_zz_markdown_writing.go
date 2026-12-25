package i18n

// Completions, spelling and export of the Markdown editor.
func addMarkdownWritingWords(all catalogSet) {
	for language, words := range map[string]map[string]string{
		"zh-Hans": {
			"Mentions":                      "提及",
			"Markdown files":                "Markdown 文件",
			"Tomorrow":                      "明天",
			"No Markdown file is called %s": "没有名为 %s 的 Markdown 文件",
			"Export as HTML":                "导出为 HTML",
			"Exported as HTML":              "已导出为 HTML",
			"Could not export the document": "无法导出文档",
			"Check spelling in Markdown":    "检查 Markdown 拼写",
			"Marks misspelled words in the Markdown editor with the system's dictionaries, where the system has them.": "在 Markdown 编辑器中，用系统词典标出拼错的单词（需要系统带有词典）。",
		},
		"zh-Hant": {
			"Mentions":                      "提及",
			"Markdown files":                "Markdown 檔案",
			"Tomorrow":                      "明天",
			"No Markdown file is called %s": "沒有名為 %s 的 Markdown 檔案",
			"Export as HTML":                "匯出為 HTML",
			"Exported as HTML":              "已匯出為 HTML",
			"Could not export the document": "無法匯出文件",
			"Check spelling in Markdown":    "檢查 Markdown 拼字",
			"Marks misspelled words in the Markdown editor with the system's dictionaries, where the system has them.": "在 Markdown 編輯器中，用系統字典標出拼錯的單字（需要系統附有字典）。",
		},
		"ja": {
			"Mentions":                      "メンション",
			"Markdown files":                "Markdown ファイル",
			"Tomorrow":                      "明日",
			"No Markdown file is called %s": "%s という Markdown ファイルはありません",
			"Export as HTML":                "HTML として書き出す",
			"Exported as HTML":              "HTML として書き出しました",
			"Could not export the document": "ドキュメントを書き出せませんでした",
			"Check spelling in Markdown":    "Markdown のスペルチェック",
			"Marks misspelled words in the Markdown editor with the system's dictionaries, where the system has them.": "Markdown エディターで、システムの辞書を使ってつづりの誤りに印を付けます（システムに辞書がある場合）。",
		},
		"ko": {
			"Mentions":                      "멘션",
			"Markdown files":                "Markdown 파일",
			"Tomorrow":                      "내일",
			"No Markdown file is called %s": "이름이 %s인 Markdown 파일이 없습니다",
			"Export as HTML":                "HTML로 내보내기",
			"Exported as HTML":              "HTML로 내보냈습니다",
			"Could not export the document": "문서를 내보낼 수 없습니다",
			"Check spelling in Markdown":    "Markdown 맞춤법 검사",
			"Marks misspelled words in the Markdown editor with the system's dictionaries, where the system has them.": "Markdown 편집기에서 시스템 사전으로 철자가 틀린 단어를 표시합니다(시스템에 사전이 있는 경우).",
		},
		"es": {
			"Mentions":                      "Menciones",
			"Markdown files":                "Archivos Markdown",
			"Tomorrow":                      "Mañana",
			"No Markdown file is called %s": "Ningún archivo Markdown se llama %s",
			"Export as HTML":                "Exportar como HTML",
			"Exported as HTML":              "Exportado como HTML",
			"Could not export the document": "No se pudo exportar el documento",
			"Check spelling in Markdown":    "Revisar la ortografía en Markdown",
			"Marks misspelled words in the Markdown editor with the system's dictionaries, where the system has them.": "Marca las palabras mal escritas en el editor de Markdown con los diccionarios del sistema, si el sistema los tiene.",
		},
		"fr": {
			"Mentions":                      "Mentions",
			"Markdown files":                "Fichiers Markdown",
			"Tomorrow":                      "Demain",
			"No Markdown file is called %s": "Aucun fichier Markdown ne s’appelle %s",
			"Export as HTML":                "Exporter en HTML",
			"Exported as HTML":              "Exporté en HTML",
			"Could not export the document": "Impossible d’exporter le document",
			"Check spelling in Markdown":    "Vérifier l’orthographe en Markdown",
			"Marks misspelled words in the Markdown editor with the system's dictionaries, where the system has them.": "Signale les mots mal orthographiés dans l’éditeur Markdown avec les dictionnaires du système, s’il en a.",
		},
	} {
		for source, translated := range words {
			all[language][source] = translated
		}
	}
}

func init() { register(addMarkdownWritingWords) }
