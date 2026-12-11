package i18n

// jj support: the Settings switch and the marks of jj commits in History.
var jjTranslations = map[string]map[string]string{
	"zh-Hans": {
		"A jj operation":    "jj 操作",
		"jj operation log":  "jj 操作日志",
		"Copy operation ID": "复制操作 ID",
		"operation ID":      "操作 ID",
		"jj reads this repository. Git actions that change history or the working copy are turned off.": "此仓库由 jj 读取。会更改历史或工作副本的 Git 操作已关闭。",
		"Read jj repositories with jj": "使用 jj 读取 jj 仓库",
		"In a colocated jj repository, History shows the jj log and Reflog shows the jj operation log. Git actions that change history or the working copy are turned off. Fetch and tag actions are available. The change applies to repositories that you open after it.": "在共置的 jj 仓库中，历史显示 jj 日志，引用日志显示 jj 操作日志。会更改历史或工作副本的 Git 操作将被关闭。仍可获取远程更新和操作标签。此更改适用于之后打开的仓库。",
		"(no description set)": "（未设置描述）",
		"jj change ID":         "jj 变更 ID",
		"Working copy":         "工作副本",
		"Empty":                "空",
		"Immutable":            "不可变",
	},
	"zh-Hant": {
		"A jj operation":    "jj 操作",
		"jj operation log":  "jj 操作日誌",
		"Copy operation ID": "複製操作 ID",
		"operation ID":      "操作 ID",
		"jj reads this repository. Git actions that change history or the working copy are turned off.": "此儲存庫由 jj 讀取。會變更歷史或工作副本的 Git 操作已關閉。",
		"Read jj repositories with jj": "使用 jj 讀取 jj 儲存庫",
		"In a colocated jj repository, History shows the jj log and Reflog shows the jj operation log. Git actions that change history or the working copy are turned off. Fetch and tag actions are available. The change applies to repositories that you open after it.": "在共置的 jj 儲存庫中，歷史顯示 jj 日誌，參照日誌顯示 jj 操作日誌。會變更歷史或工作副本的 Git 操作將被關閉。仍可擷取遠端更新及操作標籤。此變更適用於之後開啟的儲存庫。",
		"(no description set)": "（未設定描述）",
		"jj change ID":         "jj 變更 ID",
		"Working copy":         "工作副本",
		"Empty":                "空",
		"Immutable":            "不可變",
	},
	"ja": {
		"A jj operation":    "jj の操作",
		"jj operation log":  "jj 操作ログ",
		"Copy operation ID": "操作 ID をコピー",
		"operation ID":      "操作 ID",
		"jj reads this repository. Git actions that change history or the working copy are turned off.": "このリポジトリは jj で読み込まれています。履歴や作業コピーを変更する Git 操作は無効です。",
		"Read jj repositories with jj": "jj リポジトリを jj で読み込む",
		"In a colocated jj repository, History shows the jj log and Reflog shows the jj operation log. Git actions that change history or the working copy are turned off. Fetch and tag actions are available. The change applies to repositories that you open after it.": "共存配置の jj リポジトリでは、履歴に jj のログ、Reflog に jj の操作ログを表示します。履歴や作業コピーを変更する Git 操作は無効になります。フェッチとタグの操作は引き続き使えます。変更は、この後に開くリポジトリに適用されます。",
		"(no description set)": "（説明なし）",
		"jj change ID":         "jj の変更 ID",
		"Working copy":         "作業コピー",
		"Empty":                "空",
		"Immutable":            "変更不可",
	},
	"es": {
		"A jj operation":    "Una operación de jj",
		"jj operation log":  "Registro de operaciones de jj",
		"Copy operation ID": "Copiar ID de operación",
		"operation ID":      "ID de operación",
		"jj reads this repository. Git actions that change history or the working copy are turned off.": "jj lee este repositorio. Las acciones de Git que cambian el historial o la copia de trabajo están desactivadas.",
		"Read jj repositories with jj": "Leer los repositorios jj con jj",
		"In a colocated jj repository, History shows the jj log and Reflog shows the jj operation log. Git actions that change history or the working copy are turned off. Fetch and tag actions are available. The change applies to repositories that you open after it.": "En un repositorio jj colocalizado, Historial muestra el registro de jj y Reflog muestra el registro de operaciones de jj. Las acciones de Git que cambian el historial o la copia de trabajo se desactivan. Se puede ejecutar fetch y trabajar con etiquetas. El cambio se aplica a los repositorios que abra después.",
		"(no description set)": "(sin descripción)",
		"jj change ID":         "ID de cambio de jj",
		"Working copy":         "Copia de trabajo",
		"Empty":                "Vacío",
		"Immutable":            "Inmutable",
	},
	"fr": {
		"A jj operation":    "Une opération jj",
		"jj operation log":  "Journal des opérations jj",
		"Copy operation ID": "Copier l’identifiant de l’opération",
		"operation ID":      "identifiant de l’opération",
		"jj reads this repository. Git actions that change history or the working copy are turned off.": "jj lit ce dépôt. Les actions Git qui modifient l'historique ou la copie de travail sont désactivées.",
		"Read jj repositories with jj": "Lire les dépôts jj avec jj",
		"In a colocated jj repository, History shows the jj log and Reflog shows the jj operation log. Git actions that change history or the working copy are turned off. Fetch and tag actions are available. The change applies to repositories that you open after it.": "Dans un dépôt jj colocalisé, l'historique affiche le journal jj et le reflog affiche le journal des opérations jj. Les actions Git qui modifient l'historique ou la copie de travail sont désactivées. La récupération et les opérations sur les étiquettes restent disponibles. Le changement s'applique aux dépôts ouverts ensuite.",
		"(no description set)": "(aucune description)",
		"jj change ID":         "ID de changement jj",
		"Working copy":         "Copie de travail",
		"Empty":                "Vide",
		"Immutable":            "Immuable",
	},
}

func init() {
	for language, additions := range jjTranslations {
		catalog := Translations[language]
		for english, translated := range additions {
			catalog[english] = translated
		}
	}
}
