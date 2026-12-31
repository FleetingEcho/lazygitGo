package i18n

// How the commit lists say when a commit was made. Each row is Simplified
// Chinese, Traditional Chinese, Japanese, Korean, Spanish, French.
func addCommitTimeWords(all catalogSet) {
	for english, translated := range map[string][6]string{
		"Show time as":                    {"时间显示为", "時間顯示為", "時刻の表示形式", "시간 표시 형식", "Mostrar la hora como", "Afficher l’heure sous la forme"},
		"Show full dates in commit lists": {"在提交列表中显示完整日期", "在提交清單中顯示完整日期", "コミット一覧に日時を表示", "커밋 목록에 전체 날짜 표시", "Mostrar fechas completas en las listas de commits", "Afficher les dates complètes dans les listes de commits"},
		"The date and time of each commit instead of how long ago it was made. A commit's right-click menu can switch this too.": {
			"显示每个提交的日期和时间，而不是多久之前。也可以在提交的右键菜单中切换。",
			"顯示每個提交的日期和時間，而不是多久之前。也可以在提交的右鍵選單中切換。",
			"どれくらい前かではなく、各コミットの日時を表示します。コミットの右クリックメニューでも切り替えられます。",
			"얼마나 전인지 대신 각 커밋의 날짜와 시간을 표시합니다. 커밋의 오른쪽 클릭 메뉴에서도 바꿀 수 있습니다.",
			"La fecha y la hora de cada commit en lugar de cuánto hace que se creó. También se cambia en el menú contextual de un commit.",
			"La date et l’heure de chaque commit au lieu de son ancienneté. Ce choix se trouve aussi dans le menu contextuel d’un commit."},
	} {
		for i, language := range [...]string{"zh-Hans", "zh-Hant", "ja", "ko", "es", "fr"} {
			all[language][english] = translated[i]
		}
	}
}

func init() { register(addCommitTimeWords) }
