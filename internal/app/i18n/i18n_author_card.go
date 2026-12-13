package i18n

// The card a commit's author opens.
var authorCardTranslations = map[string]map[string]string{
	"zh-Hans": {"Show these commits": "查看这些提交", "Close commit list": "关闭提交列表", "No commits in this period": "此时间段内没有提交", "All history": "全部历史", "Counted over the latest %d commits.": "仅统计最近的 %d 个提交。", "Show details for %s": "查看 %s 的信息", "Author details": "作者信息", "Close author details": "关闭作者信息", "Co-author of this commit": "此提交的共同作者", "Author of this commit": "此提交的作者", "Reading the history…": "正在读取历史…", "Contributor rank": "贡献者排名", "#%d of %d": "第 %d，共 %d 人", "Commits in the last year": "最近一年的提交", "First commit": "首次提交", "Latest commit": "最近提交"},
	"zh-Hant": {"Show these commits": "檢視這些提交", "Close commit list": "關閉提交清單", "No commits in this period": "此時間段內沒有提交", "All history": "全部歷史", "Counted over the latest %d commits.": "僅統計最近的 %d 個提交。", "Show details for %s": "檢視 %s 的資訊", "Author details": "作者資訊", "Close author details": "關閉作者資訊", "Co-author of this commit": "此提交的共同作者", "Author of this commit": "此提交的作者", "Reading the history…": "正在讀取歷史…", "Contributor rank": "貢獻者排名", "#%d of %d": "第 %d，共 %d 人", "Commits in the last year": "最近一年的提交", "First commit": "首次提交", "Latest commit": "最近提交"},
	"ja":      {"Show these commits": "これらのコミットを表示", "Close commit list": "コミット一覧を閉じる", "No commits in this period": "この期間のコミットはありません", "All history": "全履歴", "Counted over the latest %d commits.": "直近の %d 件のコミットを集計しています。", "Show details for %s": "%s の詳細を表示", "Author details": "作者の詳細", "Close author details": "作者の詳細を閉じる", "Co-author of this commit": "このコミットの共同作者", "Author of this commit": "このコミットの作者", "Reading the history…": "履歴を読み込んでいます…", "Contributor rank": "貢献者の順位", "#%d of %d": "%d 位（全 %d 人）", "Commits in the last year": "過去1年のコミット", "First commit": "最初のコミット", "Latest commit": "最新のコミット"},
	"es":      {"Show these commits": "Ver estos commits", "Close commit list": "Cerrar la lista de commits", "No commits in this period": "No hay commits en este periodo", "All history": "Todo el historial", "Counted over the latest %d commits.": "Calculado sobre los últimos %d commits.", "Show details for %s": "Ver los detalles de %s", "Author details": "Detalles del autor", "Close author details": "Cerrar los detalles del autor", "Co-author of this commit": "Coautor de este commit", "Author of this commit": "Autor de este commit", "Reading the history…": "Leyendo el historial…", "Contributor rank": "Puesto entre colaboradores", "#%d of %d": "n.º %d de %d", "Commits in the last year": "Commits del último año", "First commit": "Primer commit", "Latest commit": "Último commit"},
	"fr":      {"Show these commits": "Voir ces commits", "Close commit list": "Fermer la liste des commits", "No commits in this period": "Aucun commit sur cette période", "All history": "Tout l’historique", "Counted over the latest %d commits.": "Calculé sur les %d derniers commits.", "Show details for %s": "Voir les détails de %s", "Author details": "Détails de l’auteur", "Close author details": "Fermer les détails de l’auteur", "Co-author of this commit": "Coauteur de ce commit", "Author of this commit": "Auteur de ce commit", "Reading the history…": "Lecture de l’historique…", "Contributor rank": "Rang parmi les contributeurs", "#%d of %d": "n° %d sur %d", "Commits in the last year": "Commits de l’année écoulée", "First commit": "Premier commit", "Latest commit": "Dernier commit"},
}

func init() {
	for language, additions := range authorCardTranslations {
		catalog := Translations[language]
		for english, translated := range additions {
			catalog[english] = translated
		}
	}
}
