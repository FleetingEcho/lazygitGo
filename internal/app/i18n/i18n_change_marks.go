package i18n

var changeMarksTranslations = map[string]map[string]string{
	"zh-Hans": {
		"Highlight changed files and folders": "高亮有改动的文件和文件夹",
		"Color the names of uncommitted files, and the folders that hold them, in the Code file tree": "在 Code 文件树中，为未提交的文件及其所在文件夹的名称着色",
	},
	"zh-Hant": {
		"Highlight changed files and folders": "醒目標示有變更的檔案和資料夾",
		"Color the names of uncommitted files, and the folders that hold them, in the Code file tree": "在 Code 檔案樹中，為未提交的檔案及其所在資料夾的名稱著色",
	},
	"ja": {
		"Highlight changed files and folders": "変更されたファイルとフォルダーを強調表示",
		"Color the names of uncommitted files, and the folders that hold them, in the Code file tree": "Code のファイルツリーで、未コミットのファイルとそれを含むフォルダーの名前に色を付けます",
	},
	"es": {
		"Highlight changed files and folders": "Resaltar archivos y carpetas modificados",
		"Color the names of uncommitted files, and the folders that hold them, in the Code file tree": "Colorea en el árbol de archivos de Code los nombres de los archivos sin confirmar y de las carpetas que los contienen",
	},
	"fr": {
		"Highlight changed files and folders": "Mettre en évidence les fichiers et dossiers modifiés",
		"Color the names of uncommitted files, and the folders that hold them, in the Code file tree": "Colore, dans l’arborescence Code, les noms des fichiers non validés et des dossiers qui les contiennent",
	},
}

func init() {
	for language, table := range map[string]map[string]string{
		"zh-Hans": ZhHans, "zh-Hant": zhHant, "ja": japanese, "es": spanish, "fr": french,
	} {
		for key, value := range changeMarksTranslations[language] {
			table[key] = value
		}
	}
}
