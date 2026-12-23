package i18n

// The words of the absorb preview. Ones the catalogs already have are kept.
var absorbTranslations = []struct {
	English, ZhHans, ZhHant, Japanese, Korean, Spanish, French string
}{
	{"Absorb staged changes", "吸收暂存的修改", "吸收暫存的修改", "ステージした変更を取り込む", "스테이지한 변경 흡수", "Absorber los cambios preparados", "Absorber les modifications indexées"},
	{"Put each staged change into the commit that last touched those lines, after a preview", "预览后，把每处暂存修改放进最后改过这些行的提交", "預覽後，把每處暫存修改放進最後改過這些行的提交", "プレビュー後、ステージした各変更をその行を最後に変更したコミットに入れます", "미리 본 뒤, 스테이지한 각 변경을 해당 줄을 마지막으로 바꾼 커밋에 넣습니다", "Tras una vista previa, pone cada cambio preparado en el commit que tocó esas líneas por última vez", "Après un aperçu, place chaque modification indexée dans le commit qui a touché ces lignes en dernier"},
	{"Stage the changes to absorb first.", "请先暂存要吸收的修改。", "請先暫存要吸收的修改。", "先に取り込む変更をステージしてください。", "먼저 흡수할 변경을 스테이지하세요.", "Primero prepara los cambios que quieras absorber.", "Indexez d’abord les modifications à absorber."},
	{"No commit here can take the changes. Commits already pushed are left out unless you include them.", "没有可接收这些修改的提交。已推送的提交默认不包含，需要时请勾选。", "沒有可接收這些修改的提交。已推送的提交預設不包含，需要時請勾選。", "変更を取り込めるコミットがありません。プッシュ済みのコミットは、含める指定をしない限り対象外です。", "변경을 넣을 수 있는 커밋이 없습니다. 이미 푸시한 커밋은 포함하도록 선택해야 대상이 됩니다.", "Ningún commit puede recibir los cambios. Los ya enviados se excluyen salvo que los incluyas.", "Aucun commit ne peut recevoir les modifications. Les commits déjà poussés sont exclus sauf si vous les incluez."},
	{"Keep staged", "保留在暂存区", "保留在暫存區", "ステージに残す", "스테이지에 남기기", "Dejar preparado", "Laisser indexé"},
	{"Absorbed %d changes", "已吸收 %d 处修改", "已吸收 %d 處修改", "%d 件の変更を取り込みました", "변경 %d개를 흡수했습니다", "Se absorbieron %d cambios", "%d modifications absorbées"},
	{"Each change goes into the commit that last touched those lines. Files on disk are not changed, and Undo takes it back.", "每处修改会放进最后改过这些行的提交。磁盘上的文件不会改变，可以用撤销还原。", "每處修改會放進最後改過這些行的提交。磁碟上的檔案不會改變，可以用復原還原。", "各変更は、その行を最後に変更したコミットに入ります。ディスク上のファイルは変わらず、元に戻せます。", "각 변경은 해당 줄을 마지막으로 바꾼 커밋에 들어갑니다. 디스크의 파일은 바뀌지 않으며 실행 취소할 수 있습니다.", "Cada cambio va al commit que tocó esas líneas por última vez. Los archivos en disco no cambian y puedes deshacerlo.", "Chaque modification va dans le commit qui a touché ces lignes en dernier. Les fichiers sur disque ne changent pas et vous pouvez annuler."},
	{"Include pushed commits (needs a force push)", "包含已推送的提交（之后需要强制推送）", "包含已推送的提交（之後需要強制推送）", "プッシュ済みのコミットも含める（強制プッシュが必要）", "푸시한 커밋 포함(강제 푸시 필요)", "Incluir commits enviados (requiere push forzado)", "Inclure les commits poussés (nécessite un push forcé)"},
	{"These branches keep pointing at the old commits: %s", "这些分支仍指向旧提交：%s", "這些分支仍指向舊提交：%s", "これらのブランチは古いコミットを指したままになります：%s", "이 브랜치들은 계속 이전 커밋을 가리킵니다: %s", "Estas ramas seguirán apuntando a los commits antiguos: %s", "Ces branches continueront de pointer sur les anciens commits : %s"},
	{"Stay staged (new, deleted, renamed or binary files): %s", "保留在暂存区（新增、删除、重命名或二进制文件）：%s", "保留在暫存區（新增、刪除、重新命名或二進位檔案）：%s", "ステージに残ります（新規・削除・名前変更・バイナリ）：%s", "스테이지에 남습니다(새 파일, 삭제, 이름 변경, 바이너리): %s", "Quedan preparados (archivos nuevos, borrados, renombrados o binarios): %s", "Restent indexés (fichiers nouveaux, supprimés, renommés ou binaires) : %s"},
	{"%d of %d changes go into %d commits", "%[2]d 处修改中的 %[1]d 处将放进 %[3]d 个提交", "%[2]d 處修改中的 %[1]d 處將放進 %[3]d 個提交", "%[2]d 件中 %[1]d 件の変更を %[3]d 個のコミットに入れます", "변경 %[2]d개 중 %[1]d개를 커밋 %[3]d개에 넣습니다", "%d de %d cambios van a %d commits", "%d modifications sur %d vont dans %d commits"},
	{"Absorb", "吸收", "吸收", "取り込む", "흡수", "Absorber", "Absorber"},
	{"Where %s goes", "%s 放到哪里", "%s 放到哪裡", "%s の移動先", "%s을(를) 넣을 곳", "Destino de %s", "Destination de %s"},
}

func init() {
	for _, entry := range absorbTranslations {
		if _, ok := Translations["zh-Hans"][entry.English]; !ok {
			Translations["zh-Hans"][entry.English] = entry.ZhHans
		}
		if _, ok := Translations["zh-Hant"][entry.English]; !ok {
			Translations["zh-Hant"][entry.English] = entry.ZhHant
		}
		if _, ok := Translations["ja"][entry.English]; !ok {
			Translations["ja"][entry.English] = entry.Japanese
		}
		if _, ok := Translations["ko"][entry.English]; !ok {
			Translations["ko"][entry.English] = entry.Korean
		}
		if _, ok := Translations["es"][entry.English]; !ok {
			Translations["es"][entry.English] = entry.Spanish
		}
		if _, ok := Translations["fr"][entry.English]; !ok {
			Translations["fr"][entry.English] = entry.French
		}
	}
}
