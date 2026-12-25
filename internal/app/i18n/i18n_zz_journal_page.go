package i18n

func init() { register(addJournalPageWords) }

// addJournalPageWords is the text of the Safety Journal page.
func addJournalPageWords(all catalogSet) {
	addMissing(all, map[string][6]string{
		"Only whitespace differs.":       {"只有空白不同。", "只有空白不同。", "空白だけが異なります。", "Solo difieren los espacios.", "Seuls les espaces diffèrent.", "공백만 다릅니다."},
		"Show only some files":           {"筛选文件", "篩選檔案", "ファイルを絞り込む", "Filtrar los archivos", "Filtrer les fichiers", "파일 필터링"},
		"Every file":                     {"全部文件", "全部檔案", "すべてのファイル", "Todos los archivos", "Tous les fichiers", "모든 파일"},
		"Differs from now":               {"与现在不同", "與現在不同", "現在と異なる", "Distinto de ahora", "Différent de maintenant", "현재와 다름"},
		"%d of %d to take back":          {"已选 %d / %d 个取回", "已選 %d / %d 個取回", "%d / %d 件を戻す", "%d de %d para recuperar", "%d sur %d à reprendre", "%d / %d개 되돌리기"},
		"Take back every file shown":     {"取回列出的所有文件", "取回列出的所有檔案", "表示中のファイルをすべて戻す", "Recuperar todos los archivos mostrados", "Reprendre tous les fichiers affichés", "표시된 모든 파일 되돌리기"},
		"Take back this file":            {"取回这个文件", "取回這個檔案", "このファイルを戻す", "Recuperar este archivo", "Reprendre ce fichier", "이 파일 되돌리기"},
		"Files kept":                     {"保存的文件", "儲存的檔案", "保存されたファイル", "Archivos guardados", "Fichiers conservés", "저장된 파일"},
		"Operations":                     {"操作", "操作", "操作", "Operaciones", "Opérations", "작업"},
		"Checkpoints":                    {"检查点", "檢查點", "チェックポイント", "Puntos de control", "Points de contrôle", "체크포인트"},
		"Recovery point":                 {"恢复点", "復原點", "復元ポイント", "Punto de recuperación", "Point de récupération", "복구 지점"},
		"Refresh the journal":            {"刷新安全日志", "重新整理安全日誌", "ジャーナルを更新", "Actualizar el diario", "Actualiser le journal", "저널 새로 고침"},
		"Read the journal again (F5)":    {"重新读取安全日志（F5）", "重新讀取安全日誌（F5）", "ジャーナルを読み直す（F5）", "Volver a leer el diario (F5)", "Relire le journal (F5)", "저널을 다시 읽습니다(F5)"},
		"Search the journal":             {"搜索安全日志", "搜尋安全日誌", "ジャーナルを検索", "Buscar en el diario", "Rechercher dans le journal", "저널 검색"},
		"Filter by name or branch":       {"按名称或分支筛选", "依名稱或分支篩選", "名前またはブランチで絞り込み", "Filtrar por nombre o rama", "Filtrer par nom ou branche", "이름 또는 브랜치로 필터링"},
		"Show in the journal":            {"日志中显示的内容", "日誌中顯示的內容", "ジャーナルに表示する項目", "Mostrar en el diario", "Afficher dans le journal", "저널에 표시할 항목"},
		"Nothing in the journal matches": {"没有匹配的记录", "沒有符合的記錄", "一致する記録はありません", "Nada coincide en el diario", "Rien ne correspond dans le journal", "일치하는 기록이 없습니다"},
		"Create checkpoint…":             {"创建检查点…", "建立檢查點…", "チェックポイントを作成…", "Crear punto de control…", "Créer un point de contrôle…", "체크포인트 만들기…"},
		"The file was changed after the conflict was resolved, so it cannot be restored.":              {"冲突解决后这个文件又改过，所以无法恢复。", "衝突解決後這個檔案又改過，所以無法還原。", "競合の解決後にこのファイルが変更されたため、復元できません。", "El archivo cambió después de resolver el conflicto, así que no se puede restaurar.", "Le fichier a changé après la résolution du conflit : il ne peut pas être restauré.", "충돌을 해결한 뒤 파일이 변경되어 복원할 수 없습니다."},
		"The file and its place in Git go back to the unresolved conflict. Other files do not change.": {"这个文件会回到冲突未解决时的状态，其他文件不变。", "這個檔案會回到衝突未解決時的狀態，其他檔案不變。", "このファイルは競合が未解決の状態に戻ります。ほかのファイルは変わりません。", "El archivo vuelve al conflicto sin resolver. Los demás archivos no cambian.", "Le fichier revient au conflit non résolu. Les autres fichiers ne changent pas.", "이 파일은 충돌이 해결되지 않은 상태로 돌아갑니다. 다른 파일은 바뀌지 않습니다."},
		"Some of these files have changes now, so it cannot all be restored.":                          {"其中有些文件现在有改动，所以无法全部恢复。", "其中有些檔案現在有變更，所以無法全部還原。", "一部のファイルに現在変更があるため、すべては復元できません。", "Algunos de estos archivos tienen cambios ahora, así que no se puede restaurar todo.", "Certains de ces fichiers ont des changements : tout ne peut pas être restauré.", "일부 파일에 현재 변경 사항이 있어 모두 복원할 수 없습니다."},
		"Your branch does not move, and this entry is kept":                                            {"分支不会移动，这条记录也会保留", "分支不會移動，這筆記錄也會保留", "ブランチは動かず、この記録も残ります", "Tu rama no se mueve y esta entrada se conserva", "Votre branche ne bouge pas et cette entrée est conservée", "브랜치는 이동하지 않으며 이 기록도 유지됩니다"},
		"The file is checked again before it is replaced":                                              {"替换前会再次检查这个文件", "取代前會再次檢查這個檔案", "置き換える前にファイルをもう一度確認します", "El archivo se comprueba de nuevo antes de reemplazarlo", "Le fichier est revérifié avant d'être remplacé", "바꾸기 전에 파일을 다시 확인합니다"},
		"Restore it all": {"全部恢复", "全部還原", "すべて復元", "Restaurar todo", "Tout restaurer", "모두 복원"},
		"This removes the journal entry and its Undo action. The files it saved stay in the list as a recovery point.": {"这会删除这条记录及其撤销操作。它保存的文件会作为恢复点留在列表中。", "這會刪除這筆記錄及其復原操作。它儲存的檔案會作為復原點留在清單中。", "この記録と元に戻す操作を削除します。保存されたファイルは復元ポイントとして一覧に残ります。", "Esto elimina la entrada y su acción Deshacer. Los archivos que guardó quedan en la lista como punto de recuperación.", "Cela supprime l'entrée et son annulation. Les fichiers enregistrés restent dans la liste comme point de récupération.", "이 기록과 실행 취소를 삭제합니다. 저장된 파일은 복구 지점으로 목록에 남습니다."},
		"The Safety Journal has its own page": {"安全日志有了自己的页面", "安全日誌有了自己的頁面", "安全ジャーナルが専用ページに", "El Diario de seguridad tiene su propia página", "Le Journal de sécurité a sa propre page", "안전 저널 전용 페이지"},
		"Operations, checkpoints and saved files stand in one timeline. See what would change, then take back single files or everything.": {"操作、检查点和保存的文件排在同一条时间线上。先看会改动什么，再取回单个文件或全部恢复。", "操作、檢查點和儲存的檔案排在同一條時間線上。先看會變更什麼，再取回單一檔案或全部還原。", "操作、チェックポイント、保存されたファイルが一つの時系列に並びます。何が変わるかを確認してから、1 ファイルだけ、またはすべてを戻せます。", "Las operaciones, los puntos de control y los archivos guardados están en una sola línea de tiempo. Mira qué cambiaría y recupera archivos sueltos o todo.", "Opérations, points de contrôle et fichiers enregistrés sont sur une même chronologie. Voyez ce qui changerait, puis reprenez un fichier ou tout.", "작업, 체크포인트, 저장된 파일이 하나의 타임라인에 표시됩니다. 무엇이 바뀌는지 확인한 뒤 파일 하나 또는 전체를 되돌리세요."},
	})
}
