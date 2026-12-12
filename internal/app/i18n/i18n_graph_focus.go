package i18n

// The Graph's buttons that fold the commit details and give it the window.
var graphFocusTranslations = map[string]map[string]string{
	"zh-Hans": {
		"Show commit details":                                     "显示提交详情",
		"Hide commit details":                                     "隐藏提交详情",
		"Show the commit details beside the graph":                "在图旁显示提交详情",
		"Fold the commit details away to give the graph the room": "收起提交详情，让提交图有更大空间",
		"Maximize graph":                                          "最大化提交图",
		"Give the graph the whole window":                         "让提交图占满整个窗口",
	},
	"zh-Hant": {
		"Show commit details":                                     "顯示提交詳情",
		"Hide commit details":                                     "隱藏提交詳情",
		"Show the commit details beside the graph":                "在圖旁顯示提交詳情",
		"Fold the commit details away to give the graph the room": "收起提交詳情，讓提交圖有更大空間",
		"Maximize graph":                                          "最大化提交圖",
		"Give the graph the whole window":                         "讓提交圖佔滿整個視窗",
	},
	"ja": {
		"Show commit details":                                     "コミットの詳細を表示",
		"Hide commit details":                                     "コミットの詳細を隠す",
		"Show the commit details beside the graph":                "グラフの横にコミットの詳細を表示",
		"Fold the commit details away to give the graph the room": "コミットの詳細をたたみ、グラフに広さを与える",
		"Maximize graph":                                          "グラフを最大化",
		"Give the graph the whole window":                         "グラフをウィンドウ全体に表示",
	},
	"es": {
		"Show commit details":                                     "Mostrar detalles del commit",
		"Hide commit details":                                     "Ocultar detalles del commit",
		"Show the commit details beside the graph":                "Muestra los detalles del commit junto al grafo",
		"Fold the commit details away to give the graph the room": "Pliega los detalles del commit para dar espacio al grafo",
		"Maximize graph":                                          "Maximizar el grafo",
		"Give the graph the whole window":                         "Da al grafo toda la ventana",
	},
	"fr": {
		"Show commit details":                                     "Afficher les détails du commit",
		"Hide commit details":                                     "Masquer les détails du commit",
		"Show the commit details beside the graph":                "Affiche les détails du commit à côté du graphe",
		"Fold the commit details away to give the graph the room": "Replie les détails du commit pour donner de la place au graphe",
		"Maximize graph":                                          "Agrandir le graphe",
		"Give the graph the whole window":                         "Donne tout l’espace de la fenêtre au graphe",
	},
}

func init() {
	for language, additions := range graphFocusTranslations {
		catalog := Translations[language]
		for english, translated := range additions {
			catalog[english] = translated
		}
	}
}
