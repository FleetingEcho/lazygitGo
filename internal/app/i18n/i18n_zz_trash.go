package i18n

// Deleting a file or folder in the Editor.
func addTrashWords(all catalogSet) {
	addMissing(all, map[string][6]string{
		"The file goes to your system's trash, where you can get it back.": {
			"文件会移到系统的废纸篓，可以从那里恢复。",
			"檔案會移到系統的垃圾桶，可以從那裡還原。",
			"ファイルはシステムのゴミ箱に移動します。そこから元に戻せます。",
			"El archivo irá a la papelera del sistema, desde donde puedes recuperarlo.",
			"Le fichier ira dans la corbeille du système, d’où vous pourrez le récupérer.",
			"파일이 시스템 휴지통으로 이동하며, 그곳에서 복원할 수 있습니다.",
		},
		"The folder goes to your system's trash with everything in it, ignored files too. You can get it back there.": {
			"文件夹及其中的全部内容（包括被忽略的文件）会移到系统的废纸篓，可以从那里恢复。",
			"資料夾及其中的全部內容（包括被忽略的檔案）會移到系統的垃圾桶，可以從那裡還原。",
			"フォルダーは、無視されているファイルも含めた中身ごとシステムのゴミ箱に移動します。そこから元に戻せます。",
			"La carpeta irá a la papelera del sistema con todo su contenido, incluidos los archivos ignorados. Puedes recuperarla desde allí.",
			"Le dossier ira dans la corbeille du système avec tout son contenu, fichiers ignorés compris. Vous pourrez l’y récupérer.",
			"폴더가 무시된 파일을 포함한 모든 내용과 함께 시스템 휴지통으로 이동합니다. 그곳에서 복원할 수 있습니다.",
		},
		"There is no trash on the server, so it is deleted for good. This cannot be undone.": {
			"服务器上没有废纸篓，因此会永久删除。此操作无法撤销。",
			"伺服器上沒有垃圾桶，因此會永久刪除。此操作無法復原。",
			"サーバーにはゴミ箱がないため、完全に削除されます。この操作は元に戻せません。",
			"En el servidor no hay papelera, así que se eliminará definitivamente. Esta acción no se puede deshacer.",
			"Le serveur n’a pas de corbeille : la suppression est définitive. Cette action est irréversible.",
			"서버에는 휴지통이 없으므로 영구적으로 삭제됩니다. 이 작업은 취소할 수 없습니다.",
		},
		"Could not move it to the trash": {
			"无法移到废纸篓",
			"無法移到垃圾桶",
			"ゴミ箱に移動できませんでした",
			"No se pudo mover a la papelera",
			"Impossible de mettre à la corbeille",
			"휴지통으로 옮기지 못했습니다",
		},
		"%s is still there. Delete it for good?": {
			"%s 仍在原处。要永久删除吗？",
			"%s 仍在原處。要永久刪除嗎？",
			"%s はまだ残っています。完全に削除しますか？",
			"%s sigue en su sitio. ¿Eliminarlo definitivamente?",
			"%s est toujours là. Le supprimer définitivement ?",
			"%s 항목은 그대로 있습니다. 영구적으로 삭제할까요?",
		},
		"Delete for good": {
			"永久删除",
			"永久刪除",
			"完全に削除",
			"Eliminar definitivamente",
			"Supprimer définitivement",
			"영구 삭제",
		},
		"Moved to the trash": {
			"已移到废纸篓",
			"已移到垃圾桶",
			"ゴミ箱に移動しました",
			"Movido a la papelera",
			"Mis à la corbeille",
			"휴지통으로 옮겼습니다",
		},
		"Your local files are safer": {
			"本地文件更安全了",
			"本機檔案更安全了",
			"ローカルのファイルがより安全に",
			"Tus archivos locales están más seguros",
			"Vos fichiers locaux sont mieux protégés",
			"로컬 파일이 더 안전해졌습니다",
		},
		"A pull, a merge or another Git action now stops before it would replace a file that Git ignores, such as your local settings, and tells you its name. Files you delete in the Editor go to your system's trash.": {
			"拉取、合并等 Git 操作如果会替换被 Git 忽略的文件（例如本地配置），现在会先停下，并告诉你是哪个文件。在编辑器里删除的文件会移到系统的废纸篓。",
			"拉取、合併等 Git 操作如果會取代被 Git 忽略的檔案（例如本機設定），現在會先停下，並告訴你是哪個檔案。在編輯器裡刪除的檔案會移到系統的垃圾桶。",
			"プルやマージなどの Git 操作は、Git が無視しているファイル（ローカルの設定など）を置き換えてしまう前に止まり、そのファイル名を知らせるようになりました。エディターで削除したファイルはシステムのゴミ箱に移動します。",
			"Un pull, una fusión u otra acción de Git ahora se detiene antes de reemplazar un archivo que Git ignora, como tu configuración local, y te dice cuál es. Los archivos que eliminas en el editor van a la papelera del sistema.",
			"Un pull, une fusion ou une autre action Git s’arrête désormais avant de remplacer un fichier ignoré par Git, comme vos réglages locaux, et vous indique lequel. Les fichiers supprimés dans l’éditeur vont dans la corbeille du système.",
			"풀, 병합 등의 Git 작업은 이제 Git이 무시하는 파일(예: 로컬 설정)을 바꾸기 전에 멈추고 어떤 파일인지 알려 줍니다. 편집기에서 삭제한 파일은 시스템 휴지통으로 이동합니다.",
		},
		"This cannot be undone.": {
			"此操作无法撤销。",
			"此操作無法復原。",
			"この操作は元に戻せません。",
			"Esta acción no se puede deshacer.",
			"Cette action est irréversible.",
			"이 작업은 취소할 수 없습니다.",
		},
	})
}

func init() { register(addTrashWords) }
