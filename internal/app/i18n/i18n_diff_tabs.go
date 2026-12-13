package i18n

// Diff tabs are the files kept open above a diff.
var diffTabTranslations = map[string]map[string]string{
	"zh-Hans": {"Diff tab": "差异标签页", "Open diffs": "打开的差异", "Maximize panel": "最大化面板", "Restore panel": "还原面板", "Show the side panes again": "重新显示侧边面板", "Give this panel the whole window": "让此面板占满整个窗口", "Preview tab. Double-click to keep it open.": "预览标签页。双击可保持打开。", "Kept tab. Double-click to make it a preview again.": "保留的标签页。双击可重新设为预览。"},
	"zh-Hant": {"Diff tab": "差異分頁", "Open diffs": "開啟的差異", "Maximize panel": "最大化面板", "Restore panel": "還原面板", "Show the side panes again": "重新顯示側邊面板", "Give this panel the whole window": "讓此面板佔滿整個視窗", "Preview tab. Double-click to keep it open.": "預覽分頁。按兩下可保持開啟。", "Kept tab. Double-click to make it a preview again.": "保留的分頁。按兩下可重新設為預覽。"},
	"ja":      {"Diff tab": "差分タブ", "Open diffs": "開いている差分", "Maximize panel": "パネルを最大化", "Restore panel": "パネルを元に戻す", "Show the side panes again": "サイドパネルを再表示します", "Give this panel the whole window": "このパネルをウィンドウ全体に広げます", "Preview tab. Double-click to keep it open.": "プレビュータブ。ダブルクリックで開いたままにします。", "Kept tab. Double-click to make it a preview again.": "開いたままのタブ。ダブルクリックでプレビューに戻します。"},
	"es":      {"Diff tab": "Pestaña de diff", "Open diffs": "Diferencias abiertas", "Maximize panel": "Maximizar panel", "Restore panel": "Restaurar panel", "Show the side panes again": "Mostrar de nuevo los paneles laterales", "Give this panel the whole window": "Dar a este panel toda la ventana", "Preview tab. Double-click to keep it open.": "Pestaña de vista previa. Haz doble clic para mantenerla abierta.", "Kept tab. Double-click to make it a preview again.": "Pestaña conservada. Haz doble clic para volver a la vista previa."},
	"fr":      {"Diff tab": "Onglet de diff", "Open diffs": "Différences ouvertes", "Maximize panel": "Agrandir le panneau", "Restore panel": "Restaurer le panneau", "Show the side panes again": "Afficher de nouveau les panneaux latéraux", "Give this panel the whole window": "Donner toute la fenêtre à ce panneau", "Preview tab. Double-click to keep it open.": "Onglet d'aperçu. Double-cliquez pour le garder ouvert.", "Kept tab. Double-click to make it a preview again.": "Onglet conservé. Double-cliquez pour le repasser en aperçu."},
}

func init() {
	for language, additions := range diffTabTranslations {
		catalog := Translations[language]
		for english, translated := range additions {
			catalog[english] = translated
		}
	}
}
