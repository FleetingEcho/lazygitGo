package i18n

// Deleting single records in the command log.
func addLogDeleteWords(all catalogSet) {
	addMissing(all, map[string][6]string{
		"Delete command record":             {"删除命令记录", "刪除命令記錄", "コマンドの記録を削除", "Eliminar el registro del comando", "Supprimer l’entrée de la commande", "명령 기록 삭제"},
		"Delete this command from the log":  {"从日志中删除此命令", "從日誌中刪除此命令", "このコマンドをログから削除", "Eliminar este comando del registro", "Supprimer cette commande du journal", "로그에서 이 명령 삭제"},
		"Delete notification":               {"删除此通知", "刪除此通知", "この通知を削除", "Eliminar esta notificación", "Supprimer cette notification", "알림 삭제"},
		"Delete hook run":                   {"删除钩子运行记录", "刪除鉤子執行記錄", "フックの実行記録を削除", "Eliminar la ejecución del hook", "Supprimer l’exécution du hook", "훅 실행 기록 삭제"},
		"Delete this run from the history":  {"从历史中删除此次运行", "從歷史中刪除此次執行", "この実行を履歴から削除", "Eliminar esta ejecución del historial", "Supprimer cette exécution de l’historique", "기록에서 이 실행 삭제"},
		"Clear hook history":                {"清空钩子历史", "清空鉤子歷史", "フックの履歴を消去", "Borrar el historial de hooks", "Effacer l’historique des hooks", "훅 기록 지우기"},
		"Clear the hook history?":           {"清空钩子历史？", "清空鉤子歷史？", "フックの履歴を消去しますか？", "¿Borrar el historial de hooks?", "Effacer l’historique des hooks ?", "훅 기록을 지울까요?"},
		"Could not delete the hook history": {"无法删除钩子历史", "無法刪除鉤子歷史", "フックの履歴を削除できませんでした", "No se pudo eliminar el historial de hooks", "Impossible de supprimer l’historique des hooks", "훅 기록을 삭제할 수 없습니다"},
		"Every recorded run of the hooks is removed, in all repositories. This cannot be undone.": {"将删除所有仓库中的全部钩子运行记录。此操作无法撤销。", "將刪除所有儲存庫中的全部鉤子執行記錄。此操作無法復原。", "すべてのリポジトリのフック実行記録が削除されます。この操作は元に戻せません。", "Se eliminan todas las ejecuciones de hooks registradas, en todos los repositorios. Esta acción no se puede deshacer.", "Toutes les exécutions de hooks enregistrées sont supprimées, dans tous les dépôts. Cette action est irréversible.", "모든 저장소의 훅 실행 기록이 전부 삭제됩니다. 이 작업은 되돌릴 수 없습니다."},
	})
}

func init() { register(addLogDeleteWords) }
