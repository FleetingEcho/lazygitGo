package i18n

// The setting that opens the Graph on every branch.
var graphAllBranchesTranslations = []struct {
	English, ZhHans, ZhHant, Japanese, Spanish, French string
}{
	{"Open the Graph on every branch", "提交图默认显示所有分支", "提交圖預設顯示所有分支", "グラフをすべてのブランチで開く", "Abrir el grafo con todas las ramas", "Ouvrir le graphe sur toutes les branches"},
	{"The Graph shows all branches when it opens, not only the one checked out. History always shows the checked-out branch.",
		"图谱打开时显示所有分支，而不只是当前检出的分支。历史记录始终显示当前检出的分支。",
		"圖譜開啟時顯示所有分支，而不只是目前檢出的分支。歷史記錄一律顯示目前檢出的分支。",
		"グラフは開いたときにチェックアウト中のブランチだけでなく、すべてのブランチを表示します。履歴は常にチェックアウト中のブランチを表示します。",
		"El grafo muestra todas las ramas al abrirse, no solo la que está activa. El historial siempre muestra la rama activa.",
		"Le graphe affiche toutes les branches à l’ouverture, pas seulement celle qui est extraite. L’historique affiche toujours la branche extraite."},
	{"Toggle opening the Graph on every branch", "切换提交图默认是否显示所有分支", "切換提交圖預設是否顯示所有分支", "グラフをすべてのブランチで開くかを切り替え", "Alternar abrir el grafo con todas las ramas", "Basculer l’ouverture du graphe sur toutes les branches"},
	{"Open the Graph on all branches, or on the branch checked out", "打开提交图时显示所有分支，或仅显示当前检出的分支", "開啟提交圖時顯示所有分支，或僅顯示目前檢出的分支", "グラフをすべてのブランチで開くか、チェックアウト中のブランチで開く", "Abre el grafo con todas las ramas o con la rama activa", "Ouvrir le graphe sur toutes les branches ou uniquement sur la branche active"},
}

func init() {
	for _, entry := range graphAllBranchesTranslations {
		Translations["zh-Hans"][entry.English] = entry.ZhHans
		Translations["zh-Hant"][entry.English] = entry.ZhHant
		Translations["ja"][entry.English] = entry.Japanese
		Translations["es"][entry.English] = entry.Spanish
		Translations["fr"][entry.English] = entry.French
	}
}
