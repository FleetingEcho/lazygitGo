package i18n

// What's new on the Markdown editor. Each row is Simplified Chinese,
// Traditional Chinese, Japanese, Korean, Spanish, French.
func addNewsBlockEditorWords(all catalogSet) {
	for english, translated := range map[string][6]string{
		"A better BlockNote Editor for Markdown": {"更好用的 Markdown 编辑器 BlockNote Editor", "更好用的 Markdown 編輯器 BlockNote Editor", "Markdown 用の BlockNote Editor がさらに使いやすく", "더 좋아진 Markdown용 BlockNote Editor", "Un BlockNote Editor mejor para Markdown", "Un meilleur BlockNote Editor pour Markdown"},
		"Notes, tips and warnings now show in their own colors, and shortcodes such as :rocket: as emoji, as on GitHub. Numbered lists keep their first number and count on past code blocks, and README badges stay in one line. Drag across table cells to select them, or paste cells from a spreadsheet.": {"注意、提示、警告等提示块像在 GitHub 上一样，有各自的颜色和图标，:rocket: 这类短码也会显示成表情。有序列表会保留起始编号，中间隔着代码块也能接着往下数；README 里的徽章会排在同一行。表格可以拖动选中多个单元格，也能直接粘贴电子表格里的内容。", "注意、提示、警告等提示區塊像在 GitHub 上一樣，有各自的顏色和圖示，:rocket: 這類短碼也會顯示成表情符號。有序清單會保留起始編號，中間隔著程式碼區塊也能接著往下數；README 裡的徽章會排在同一行。表格可以拖曳選取多個儲存格，也能直接貼上試算表裡的內容。", "注記・ヒント・警告が、GitHub と同じようにそれぞれの色で表示され、:rocket: のようなショートコードは絵文字になります。番号付きリストは最初の番号を保ち、コードブロックを挟んでも続きから数えます。README のバッジは 1 行に並びます。表のセルはドラッグでまとめて選択でき、表計算ソフトからの貼り付けもできます。", "참고, 팁, 경고가 GitHub에서처럼 각각의 색으로 표시되고, :rocket: 같은 단축 코드는 이모지로 보입니다. 번호 목록은 시작 번호를 유지하고 코드 블록 뒤에서도 번호를 이어 가며, README의 배지는 한 줄에 나란히 놓입니다. 표의 셀은 끌어서 여러 개를 선택할 수 있고, 스프레드시트의 셀도 붙여 넣을 수 있습니다.", "Las notas, los consejos y las advertencias se muestran con su propio color y los códigos como :rocket: se ven como emojis, igual que en GitHub. Las listas numeradas conservan su primer número y siguen contando tras un bloque de código, y las insignias de un README quedan en una sola línea. Arrastra sobre las celdas de una tabla para seleccionarlas o pega celdas de una hoja de cálculo.", "Les remarques, astuces et avertissements ont chacun leur couleur et les codes comme :rocket: deviennent des émojis, comme sur GitHub. Les listes numérotées gardent leur premier numéro et continuent après un bloc de code, et les badges d’un README restent sur une ligne. Faites glisser sur les cellules d’un tableau pour les sélectionner, ou collez-y celles d’un tableur."},
	} {
		for i, language := range [...]string{"zh-Hans", "zh-Hant", "ja", "ko", "es", "fr"} {
			all[language][english] = translated[i]
		}
	}
}

func init() { register(addNewsBlockEditorWords) }
