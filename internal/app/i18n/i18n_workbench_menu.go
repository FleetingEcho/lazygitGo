package i18n

func init() {
	for language, entries := range map[string]map[string]string{
		"zh-Hans": {"My groups": "我的分组", "Open in": "打开方式", "Selected repositories": "选中的仓库", "Remove the checked repositories from the list": "从列表中移除勾选的仓库", "Leave selecting repositories": "退出仓库多选"},
		"zh-Hant": {"My groups": "我的分組", "Open in": "開啟方式", "Selected repositories": "選取的儲存庫", "Remove the checked repositories from the list": "從清單移除勾選的儲存庫", "Leave selecting repositories": "離開儲存庫多選"},
		"ja":      {"My groups": "マイグループ", "Open in": "開く先", "Selected repositories": "選択したリポジトリ", "Remove the checked repositories from the list": "チェックしたリポジトリを一覧から外す", "Leave selecting repositories": "リポジトリの複数選択をやめる"},
		"ko":      {"My groups": "내 그룹", "Open in": "열기 위치", "Selected repositories": "선택한 저장소", "Remove the checked repositories from the list": "선택한 저장소를 목록에서 제거", "Leave selecting repositories": "저장소 다중 선택 종료"},
		"es":      {"My groups": "Mis grupos", "Open in": "Abrir en", "Selected repositories": "Repositorios seleccionados", "Remove the checked repositories from the list": "Quitar de la lista los repositorios marcados", "Leave selecting repositories": "Salir de la selección de repositorios"},
		"fr":      {"My groups": "Mes groupes", "Open in": "Ouvrir dans", "Selected repositories": "Dépôts sélectionnés", "Remove the checked repositories from the list": "Retirer de la liste les dépôts cochés", "Leave selecting repositories": "Quitter la sélection de dépôts"},
	} {
		for english, localized := range entries {
			if _, exists := Translations[language][english]; !exists {
				Translations[language][english] = localized
			}
		}
	}
}
