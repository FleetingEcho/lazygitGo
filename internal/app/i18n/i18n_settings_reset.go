package i18n

func settingsResetTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {
			"Reset settings to defaults":          "恢复默认设置",
			"Reset every setting to its default?": "将所有设置恢复为默认值？",
			"Custom themes, custom commands, SSH profiles and AI services are removed. Repository files and Git history are not changed.": "自定义主题、自定义命令、SSH 配置和模型服务将被移除。仓库文件和 Git 历史不会改变。",
		},
		"zh-Hant": {
			"Reset settings to defaults":          "將設定還原為預設值",
			"Reset every setting to its default?": "將所有設定還原為預設值？",
			"Custom themes, custom commands, SSH profiles and AI services are removed. Repository files and Git history are not changed.": "自訂主題、自訂命令、SSH 連線設定和模型服務將被移除。儲存庫檔案和 Git 歷史不會改變。",
		},
		"ja": {
			"Reset settings to defaults":          "設定をデフォルトに戻す",
			"Reset every setting to its default?": "すべての設定をデフォルトに戻しますか？",
			"Custom themes, custom commands, SSH profiles and AI services are removed. Repository files and Git history are not changed.": "カスタムテーマ、カスタムコマンド、SSH プロファイル、AI サービスは削除されます。リポジトリのファイルと Git 履歴は変更されません。",
		},
		"es": {
			"Reset settings to defaults":          "Restablecer los valores predeterminados de la configuración",
			"Reset every setting to its default?": "¿Restablecer toda la configuración a sus valores predeterminados?",
			"Custom themes, custom commands, SSH profiles and AI services are removed. Repository files and Git history are not changed.": "Se eliminarán los temas personalizados, los comandos personalizados, los perfiles SSH y los servicios de IA. Los archivos del repositorio y el historial de Git no se modificarán.",
		},
		"fr": {
			"Reset settings to defaults":          "Rétablir les paramètres par défaut",
			"Reset every setting to its default?": "Rétablir tous les paramètres par défaut ?",
			"Custom themes, custom commands, SSH profiles and AI services are removed. Repository files and Git history are not changed.": "Les thèmes personnalisés, les commandes personnalisées, les profils SSH et les services d’IA seront supprimés. Les fichiers du dépôt et l’historique Git ne seront pas modifiés.",
		},
	}
}

func addSettingsResetWords(all catalogSet) {
	for language, additions := range settingsResetTranslations() {
		catalog := all[language]
		for english, translated := range additions {
			if _, exists := catalog[english]; !exists {
				catalog[english] = translated
			}
		}
	}
}

func init() { register(addSettingsResetWords) }
