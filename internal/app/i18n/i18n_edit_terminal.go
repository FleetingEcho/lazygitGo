package i18n

// Editing a file in its diff, and sending lines to the terminal.
var editTerminalTranslations = []struct {
	English, ZhHans, ZhHant, Japanese, Spanish, French string
}{
	{"Send to terminal", "发送到终端", "傳送到終端機", "ターミナルに送る", "Enviar al terminal", "Envoyer au terminal"},
	{"Edit in diff", "在差异中编辑", "在差異中編輯", "差分内で編集", "Editar en el diff", "Modifier dans le diff"},
	{"Edit the file here, with its changes marked", "在这里直接编辑文件，改动保持高亮", "在這裡直接編輯檔案，變更保持標示", "変更箇所を表示したまま、ここでファイルを編集します", "Edita el archivo aquí, con sus cambios marcados", "Modifiez le fichier ici, avec ses changements indiqués"},
	{"Save the file", "保存文件", "儲存檔案", "ファイルを保存", "Guardar el archivo", "Enregistrer le fichier"},
	{"Unsaved changes. %s saves.", "有未保存的修改，按 %s 保存。", "有未儲存的修改，按 %s 儲存。", "未保存の変更があります。%s で保存します。", "Cambios sin guardar. %s para guardar.", "Modifications non enregistrées. %s pour enregistrer."},
	{"Saved.", "已保存。", "已儲存。", "保存しました。", "Guardado.", "Enregistré."},
	{"Save your changes before staging?", "暂存前先保存修改吗？", "暫存前先儲存修改嗎？", "ステージする前に変更を保存しますか？", "¿Guardar los cambios antes de preparar?", "Enregistrer les modifications avant d’indexer ?"},
	{"Save and stage", "保存并暂存", "儲存並暫存", "保存してステージ", "Guardar y preparar", "Enregistrer et indexer"},
	{"Stage without them", "不保存，直接暂存", "不儲存，直接暫存", "保存せずにステージ", "Preparar sin ellos", "Indexer sans elles"},
	{"Your unsaved edits are discarded too, and cannot be restored.", "你未保存的修改也会被丢弃，且无法恢复。", "你未儲存的修改也會被捨棄，且無法復原。", "未保存の編集内容も破棄され、元に戻せません。", "Tus cambios sin guardar también se descartan y no se pueden recuperar.", "Vos modifications non enregistrées sont aussi abandonnées et irrécupérables."},
}

func init() {
	for _, entry := range editTerminalTranslations {
		Translations["zh-Hans"][entry.English] = entry.ZhHans
		Translations["zh-Hant"][entry.English] = entry.ZhHant
		Translations["ja"][entry.English] = entry.Japanese
		Translations["es"][entry.English] = entry.Spanish
		Translations["fr"][entry.English] = entry.French
	}
}
