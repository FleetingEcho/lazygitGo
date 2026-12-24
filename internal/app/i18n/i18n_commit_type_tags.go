package i18n

// The tags of commit types. Each row is Simplified Chinese, Traditional
// Chinese, Japanese, Korean, Spanish, French.
var commitTypeTagTranslations = map[string][6]string{
	"Feature":                   {"功能", "功能", "機能", "기능", "Función", "Fonction"},
	"Fix":                       {"修复", "修復", "修正", "수정", "Corrección", "Correctif"},
	"Refactor":                  {"重构", "重構", "リファクタリング", "리팩터링", "Refactorización", "Refactorisation"},
	"Performance":               {"性能", "效能", "パフォーマンス", "성능", "Rendimiento", "Performance"},
	"Style":                     {"格式", "格式", "スタイル", "스타일", "Estilo", "Style"},
	"Build":                     {"构建", "建置", "ビルド", "빌드", "Compilación", "Build"},
	"CI":                        {"CI", "CI", "CI", "CI", "CI", "CI"},
	"Docs":                      {"文档", "文件", "ドキュメント", "문서", "Documentación", "Documentation"},
	"Chore":                     {"杂项", "雜項", "雑務", "기타 작업", "Mantenimiento", "Maintenance"},
	"Breaking change":           {"不兼容的变更", "不相容的變更", "互換性のない変更", "호환되지 않는 변경", "Cambio incompatible", "Changement incompatible"},
	"Show commit types as tags": {"用标签显示提交类型", "以標籤顯示提交類型", "コミットの種類をタグで表示", "커밋 유형을 태그로 표시", "Mostrar los tipos de commit como etiquetas", "Afficher les types de commit en étiquettes"},
	"The type a commit starts with, such as feat: or fix:, becomes a colored tag in History, the Graph and the push dialog. Turn it off to read commits as they were written.": {"在历史、提交图和推送对话框中，把提交开头的类型（如 feat: 或 fix:）显示为彩色标签。关闭后按原文显示。", "在歷史、提交圖和推送對話框中，將提交開頭的類型（如 feat: 或 fix:）顯示為彩色標籤。關閉後依原文顯示。", "履歴、グラフ、プッシュのダイアログで、feat: や fix: などコミット先頭の種類を色付きのタグで表示します。オフにすると書かれたとおりに表示します。", "기록, 그래프, 푸시 대화 상자에서 feat: 또는 fix:처럼 커밋 앞에 적힌 유형을 색상 태그로 표시합니다. 끄면 작성된 그대로 표시합니다.", "En el historial, el grafo y el diálogo de push, el tipo con el que empieza un commit, como feat: o fix:, se muestra como una etiqueta de color. Desactívalo para leer los commits tal como se escribieron.", "Dans l’historique, le graphe et la fenêtre de push, le type au début d’un commit, comme feat: ou fix:, devient une étiquette colorée. Désactivez cette option pour lire les commits tels qu’ils ont été écrits."},
}

func init() {
	for i, language := range [...]string{"zh-Hans", "zh-Hant", "ja", "ko", "es", "fr"} {
		for english, translated := range commitTypeTagTranslations {
			Translations[language][english] = translated[i]
		}
	}
}
