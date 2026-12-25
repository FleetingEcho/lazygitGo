package i18n

// Completions, spelling and export of the Markdown editor.
func addMarkdownWritingWords(all catalogSet) {
	for language, words := range map[string]map[string]string{
		"zh-Hans": {
			"READMEs look as they do on GitHub": "README 显示得和 GitHub 一样",
			"Centered logos, badges, rows of avatars, GIFs and GitHub videos show in the Markdown preview. Videos of the web load by themselves; a setting turns that off.": "Markdown 预览能显示居中的 logo、徽章、成排的头像、GIF 和 GitHub 视频。网络视频会自动加载，可以在设置里关闭。",

			"Write Markdown with more help": "写 Markdown 更省力",
			"Type [[ to link a file and @ to name a person or a day. Misspelled words are marked, and a document exports as one HTML page.": "输入 [[ 链接文件，输入 @ 提到人名或日期。拼错的单词会标出来，文档还能导出为一个 HTML 页面。",

			"Mentions":                      "提及",
			"Markdown files":                "Markdown 文件",
			"Tomorrow":                      "明天",
			"No Markdown file is called %s": "没有名为 %s 的 Markdown 文件",
			"Export as HTML":                "导出为 HTML",
			"Exported as HTML":              "已导出为 HTML",
			"Could not export the document": "无法导出文档",
			"Check spelling in Markdown":    "检查 Markdown 拼写",
			"Load web videos in Markdown":   "加载 Markdown 里的网络视频",
			"Loads the videos and sounds a Markdown file has on the web, such as GitHub's, as they come into view. When off, each loads when you press it.": "Markdown 文件里的网络视频和音频（例如 GitHub 上的）滚动到时自动加载。关闭后，点击才加载。",
			"Marks misspelled words in the Markdown editor with the system's dictionaries, where the system has them.":                                      "在 Markdown 编辑器中，用系统词典标出拼错的单词（需要系统带有词典）。",
		},
		"zh-Hant": {
			"READMEs look as they do on GitHub": "README 顯示得和 GitHub 一樣",
			"Centered logos, badges, rows of avatars, GIFs and GitHub videos show in the Markdown preview. Videos of the web load by themselves; a setting turns that off.": "Markdown 預覽能顯示置中的 logo、徽章、成排的頭像、GIF 和 GitHub 影片。網路影片會自動載入，可以在設定裡關閉。",

			"Write Markdown with more help": "寫 Markdown 更省力",
			"Type [[ to link a file and @ to name a person or a day. Misspelled words are marked, and a document exports as one HTML page.": "輸入 [[ 連結檔案，輸入 @ 提及人名或日期。拼錯的單字會標出來，文件還能匯出為一個 HTML 頁面。",

			"Mentions":                      "提及",
			"Markdown files":                "Markdown 檔案",
			"Tomorrow":                      "明天",
			"No Markdown file is called %s": "沒有名為 %s 的 Markdown 檔案",
			"Export as HTML":                "匯出為 HTML",
			"Exported as HTML":              "已匯出為 HTML",
			"Could not export the document": "無法匯出文件",
			"Check spelling in Markdown":    "檢查 Markdown 拼字",
			"Load web videos in Markdown":   "載入 Markdown 裡的網路影片",
			"Loads the videos and sounds a Markdown file has on the web, such as GitHub's, as they come into view. When off, each loads when you press it.": "Markdown 檔案裡的網路影片和音訊（例如 GitHub 上的）捲動到時自動載入。關閉後，按下才載入。",
			"Marks misspelled words in the Markdown editor with the system's dictionaries, where the system has them.":                                      "在 Markdown 編輯器中，用系統字典標出拼錯的單字（需要系統附有字典）。",
		},
		"ja": {
			"READMEs look as they do on GitHub": "README を GitHub と同じ見た目で",
			"Centered logos, badges, rows of avatars, GIFs and GitHub videos show in the Markdown preview. Videos of the web load by themselves; a setting turns that off.": "中央揃えのロゴ、バッジ、並んだアバター、GIF、GitHub の動画が Markdown プレビューに表示されます。Web 動画は自動で読み込まれ、設定でオフにできます。",

			"Write Markdown with more help": "Markdown がもっと書きやすく",
			"Type [[ to link a file and @ to name a person or a day. Misspelled words are marked, and a document exports as one HTML page.": "[[ でファイルへのリンク、@ で人名や日付を入力できます。つづりの誤りに印が付き、文書を 1 つの HTML ページに書き出せます。",

			"Mentions":                      "メンション",
			"Markdown files":                "Markdown ファイル",
			"Tomorrow":                      "明日",
			"No Markdown file is called %s": "%s という Markdown ファイルはありません",
			"Export as HTML":                "HTML として書き出す",
			"Exported as HTML":              "HTML として書き出しました",
			"Could not export the document": "ドキュメントを書き出せませんでした",
			"Check spelling in Markdown":    "Markdown のスペルチェック",
			"Load web videos in Markdown":   "Markdown の Web 動画を読み込む",
			"Loads the videos and sounds a Markdown file has on the web, such as GitHub's, as they come into view. When off, each loads when you press it.": "Markdown ファイルにある Web 上の動画と音声（GitHub のものなど）を、表示されたときに読み込みます。オフにすると、押したときに読み込みます。",
			"Marks misspelled words in the Markdown editor with the system's dictionaries, where the system has them.":                                      "Markdown エディターで、システムの辞書を使ってつづりの誤りに印を付けます（システムに辞書がある場合）。",
		},
		"ko": {
			"READMEs look as they do on GitHub": "GitHub처럼 보이는 README",
			"Centered logos, badges, rows of avatars, GIFs and GitHub videos show in the Markdown preview. Videos of the web load by themselves; a setting turns that off.": "가운데 정렬된 로고, 배지, 줄지은 아바타, GIF, GitHub 동영상이 Markdown 미리보기에 표시됩니다. 웹 동영상은 자동으로 불러오며 설정에서 끌 수 있습니다.",

			"Write Markdown with more help": "더 편해진 Markdown 작성",
			"Type [[ to link a file and @ to name a person or a day. Misspelled words are marked, and a document exports as one HTML page.": "[[로 파일을 링크하고 @로 사람이나 날짜를 넣으세요. 철자가 틀린 단어를 표시하고, 문서를 HTML 페이지 하나로 내보냅니다.",

			"Mentions":                      "멘션",
			"Markdown files":                "Markdown 파일",
			"Tomorrow":                      "내일",
			"No Markdown file is called %s": "이름이 %s인 Markdown 파일이 없습니다",
			"Export as HTML":                "HTML로 내보내기",
			"Exported as HTML":              "HTML로 내보냈습니다",
			"Could not export the document": "문서를 내보낼 수 없습니다",
			"Check spelling in Markdown":    "Markdown 맞춤법 검사",
			"Load web videos in Markdown":   "Markdown의 웹 동영상 불러오기",
			"Loads the videos and sounds a Markdown file has on the web, such as GitHub's, as they come into view. When off, each loads when you press it.": "Markdown 파일에 있는 웹 동영상과 소리(GitHub의 것 등)를 화면에 보일 때 불러옵니다. 끄면 누를 때 불러옵니다.",
			"Marks misspelled words in the Markdown editor with the system's dictionaries, where the system has them.":                                      "Markdown 편집기에서 시스템 사전으로 철자가 틀린 단어를 표시합니다(시스템에 사전이 있는 경우).",
		},
		"es": {
			"READMEs look as they do on GitHub": "Los README se ven como en GitHub",
			"Centered logos, badges, rows of avatars, GIFs and GitHub videos show in the Markdown preview. Videos of the web load by themselves; a setting turns that off.": "La vista previa de Markdown muestra logotipos centrados, insignias, filas de avatares, GIF y vídeos de GitHub. Los vídeos web se cargan solos; se puede desactivar en los ajustes.",

			"Write Markdown with more help": "Escribe Markdown con más ayuda",
			"Type [[ to link a file and @ to name a person or a day. Misspelled words are marked, and a document exports as one HTML page.": "Escribe [[ para enlazar un archivo y @ para nombrar a una persona o un día. Se marcan las palabras mal escritas y el documento se exporta como una sola página HTML.",

			"Mentions":                      "Menciones",
			"Markdown files":                "Archivos Markdown",
			"Tomorrow":                      "Mañana",
			"No Markdown file is called %s": "Ningún archivo Markdown se llama %s",
			"Export as HTML":                "Exportar como HTML",
			"Exported as HTML":              "Exportado como HTML",
			"Could not export the document": "No se pudo exportar el documento",
			"Check spelling in Markdown":    "Revisar la ortografía en Markdown",
			"Load web videos in Markdown":   "Cargar los vídeos web en Markdown",
			"Loads the videos and sounds a Markdown file has on the web, such as GitHub's, as they come into view. When off, each loads when you press it.": "Carga los vídeos y sonidos que un archivo Markdown tiene en la web, como los de GitHub, al aparecer en pantalla. Si está desactivado, cada uno se carga al pulsarlo.",
			"Marks misspelled words in the Markdown editor with the system's dictionaries, where the system has them.":                                      "Marca las palabras mal escritas en el editor de Markdown con los diccionarios del sistema, si el sistema los tiene.",
		},
		"fr": {
			"READMEs look as they do on GitHub": "Les README s’affichent comme sur GitHub",
			"Centered logos, badges, rows of avatars, GIFs and GitHub videos show in the Markdown preview. Videos of the web load by themselves; a setting turns that off.": "L’aperçu Markdown montre les logos centrés, les badges, les rangées d’avatars, les GIF et les vidéos GitHub. Les vidéos du web se chargent seules ; un réglage permet de l’éviter.",

			"Write Markdown with more help": "Écrivez en Markdown avec plus d’aide",
			"Type [[ to link a file and @ to name a person or a day. Misspelled words are marked, and a document exports as one HTML page.": "Tapez [[ pour lier un fichier et @ pour nommer une personne ou un jour. Les mots mal orthographiés sont signalés et le document s’exporte en une seule page HTML.",

			"Mentions":                      "Mentions",
			"Markdown files":                "Fichiers Markdown",
			"Tomorrow":                      "Demain",
			"No Markdown file is called %s": "Aucun fichier Markdown ne s’appelle %s",
			"Export as HTML":                "Exporter en HTML",
			"Exported as HTML":              "Exporté en HTML",
			"Could not export the document": "Impossible d’exporter le document",
			"Check spelling in Markdown":    "Vérifier l’orthographe en Markdown",
			"Load web videos in Markdown":   "Charger les vidéos du web en Markdown",
			"Loads the videos and sounds a Markdown file has on the web, such as GitHub's, as they come into view. When off, each loads when you press it.": "Charge les vidéos et les sons du web d’un fichier Markdown, comme ceux de GitHub, quand ils apparaissent à l’écran. Si désactivé, chacun se charge quand vous appuyez dessus.",
			"Marks misspelled words in the Markdown editor with the system's dictionaries, where the system has them.":                                      "Signale les mots mal orthographiés dans l’éditeur Markdown avec les dictionnaires du système, s’il en a.",
		},
	} {
		for source, translated := range words {
			all[language][source] = translated
		}
	}
}

func init() { register(addMarkdownWritingWords) }
