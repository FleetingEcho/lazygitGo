package i18n

// Tabs in several windows. The rows are as in agentToolTranslations.
func windowTranslations() map[string][6]string {
	return map[string][6]string{
		"New window":        {"新窗口", "新視窗", "新しいウィンドウ", "새 창", "Ventana nueva", "Nouvelle fenêtre"},
		"Open a new window": {"打开新窗口", "開啟新視窗", "新しいウィンドウを開く", "새 창 열기", "Abrir una ventana nueva", "Ouvrir une nouvelle fenêtre"},
		"Open another window with the repository picker": {"另开一个窗口，显示仓库选择页", "另開一個視窗，顯示儲存庫選擇頁", "リポジトリ選択画面を別のウィンドウで開く", "저장소 선택 화면이 있는 다른 창 열기", "Abrir otra ventana con el selector de repositorios", "Ouvrir une autre fenêtre avec le sélecteur de dépôts"},
		"Move tab to new window":                         {"移到新窗口", "移到新視窗", "新しいウィンドウに移動", "새 창으로 이동", "Mover a una ventana nueva", "Déplacer vers une nouvelle fenêtre"},
		"Move tab to window":                             {"移到窗口", "移到視窗", "ウィンドウに移動", "창으로 이동", "Mover a la ventana", "Déplacer vers la fenêtre"},
		"Move tab to the next window":                    {"移到下一个窗口", "移到下一個視窗", "次のウィンドウに移動", "다음 창으로 이동", "Mover a la ventana siguiente", "Déplacer vers la fenêtre suivante"},
		"This is the only tab in its window":             {"这是窗口里唯一的标签页", "這是視窗裡唯一的分頁", "このウィンドウのタブはこれだけです", "이 창의 유일한 탭입니다", "Es la única pestaña de su ventana", "C’est le seul onglet de sa fenêtre"},
		"Each window has its own Home":                   {"每个窗口都有自己的主页", "每個視窗都有自己的首頁", "ホームは各ウィンドウにあります", "창마다 자체 홈이 있습니다", "Cada ventana tiene su propio Inicio", "Chaque fenêtre a son propre accueil"},
		"Only one window is open":                        {"只打开了一个窗口", "只開啟了一個視窗", "開いているウィンドウは 1 つだけです", "열린 창이 하나뿐입니다", "Solo hay una ventana abierta", "Une seule fenêtre est ouverte"},
	}
}
