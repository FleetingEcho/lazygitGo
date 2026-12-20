package i18n

func init() {
	for language, entries := range map[string]map[string]string{
		"zh-Hans": {"Clear the custom period and use the time range again": "清除自定义时间段，重新使用时间范围", "Author picture size": "作者头像大小", "Size of the author's picture in commit, branch and stash lists and the user banner": "提交、分支、Stash 列表和用户横幅中作者头像的大小"},
		"zh-Hant": {"Clear the custom period and use the time range again": "清除自訂時間段，重新使用時間範圍", "Author picture size": "作者頭像大小", "Size of the author's picture in commit, branch and stash lists and the user banner": "提交、分支、Stash 列表和使用者橫幅中作者頭像的大小"},
		"ja":      {"Clear the custom period and use the time range again": "カスタム期間を解除し、時間範囲を再び使います", "Author picture size": "作者アイコンのサイズ", "Size of the author's picture in commit, branch and stash lists and the user banner": "コミット・ブランチ・スタッシュの一覧とユーザーバナーにある作者アイコンの大きさ"},
		"ko":      {"Clear the custom period and use the time range again": "사용자 지정 기간을 지우고 시간 범위를 다시 사용합니다", "Author picture size": "작성자 사진 크기", "Size of the author's picture in commit, branch and stash lists and the user banner": "커밋, 브랜치, 스태시 목록과 사용자 배너에 표시되는 작성자 사진의 크기"},
		"es":      {"Clear the custom period and use the time range again": "Borra el período personalizado y vuelve a usar el rango de tiempo", "Author picture size": "Tamaño de la foto del autor", "Size of the author's picture in commit, branch and stash lists and the user banner": "Tamaño de la foto del autor en las listas de commits, ramas y stash y en el banner de usuario"},
		"fr":      {"Clear the custom period and use the time range again": "Efface la période personnalisée et réutilise la plage de temps", "Author picture size": "Taille de la photo de l'auteur", "Size of the author's picture in commit, branch and stash lists and the user banner": "Taille de la photo de l'auteur dans les listes de commits, branches et stash et dans la bannière utilisateur"},
	} {
		for english, localized := range entries {
			if _, exists := Translations[language][english]; !exists {
				Translations[language][english] = localized
			}
		}
	}
}
