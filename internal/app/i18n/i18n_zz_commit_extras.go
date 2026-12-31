package i18n

// Signing commits off, commit templates, spelling in commit messages and
// .gitignore templates.
func addCommitExtraWords(all catalogSet) {
	addMissing(all, map[string][6]string{
		"Sign off": {"添加签署", "加上簽署", "サインオフ", "Añadir firma Signed-off-by", "Ajouter Signed-off-by", "서명 줄 추가"},
		"Add a Signed-off-by line with your name and email to the commits of this repository, as --signoff does": {
			"在此仓库的提交中加入带有你姓名和邮箱的 Signed-off-by 行，等同于 --signoff",
			"在此儲存庫的提交中加入帶有你姓名和電子郵件的 Signed-off-by 行，等同於 --signoff",
			"このリポジトリのコミットに、名前とメールアドレスの入った Signed-off-by 行を追加します（--signoff と同じ）",
			"Añade a los commits de este repositorio una línea Signed-off-by con tu nombre y correo, como hace --signoff",
			"Ajoute aux commits de ce dépôt une ligne Signed-off-by avec votre nom et votre e-mail, comme --signoff",
			"이 저장소의 커밋에 이름과 이메일이 담긴 Signed-off-by 줄을 추가합니다(--signoff와 같음)"},
		"Could not save the sign-off choice": {"无法保存签署设置", "無法儲存簽署設定", "サインオフの設定を保存できませんでした", "No se pudo guardar la opción de firma", "Impossible d’enregistrer le choix de Signed-off-by", "서명 줄 설정을 저장할 수 없습니다"},
		"Could not read the commit template": {"无法读取提交模板", "無法讀取提交範本", "コミットテンプレートを読み取れませんでした", "No se pudo leer la plantilla de commit", "Impossible de lire le modèle de commit", "커밋 템플릿을 읽을 수 없습니다"},

		"Check spelling in commit messages": {"检查提交信息的拼写", "檢查提交訊息的拼字", "コミットメッセージのスペルチェック", "Revisar la ortografía de los mensajes de commit", "Vérifier l’orthographe des messages de commit", "커밋 메시지 맞춤법 검사"},
		"Marks misspelled words in commit messages with the system's dictionaries, where the system has them. Right-click the message for suggestions.": {
			"使用系统词典标出提交信息中拼写有误的词（需系统提供词典）。右键点击提交信息可查看建议。",
			"使用系統字典標出提交訊息中拼字有誤的詞（需系統提供字典）。在提交訊息上按右鍵可查看建議。",
			"システムの辞書がある場合、コミットメッセージのスペルミスに印を付けます。候補はメッセージの右クリックで表示されます。",
			"Marca las palabras mal escritas de los mensajes de commit con los diccionarios del sistema, si los tiene. Haz clic derecho en el mensaje para ver sugerencias.",
			"Signale les mots mal orthographiés des messages de commit avec les dictionnaires du système, s’il en a. Un clic droit sur le message donne des suggestions.",
			"시스템에 사전이 있으면 커밋 메시지에서 철자가 틀린 단어를 표시합니다. 메시지를 마우스 오른쪽 버튼으로 클릭하면 제안이 나옵니다."},
		"Check spelling":                           {"检查拼写", "檢查拼字", "スペルチェック", "Revisar la ortografía", "Vérifier l’orthographe", "맞춤법 검사"},
		"Spelling: %s":                             {"拼写：%s", "拼字：%s", "スペル: %s", "Ortografía: %s", "Orthographe : %s", "맞춤법: %s"},
		"No suggestions":                           {"没有建议", "沒有建議", "候補はありません", "Sin sugerencias", "Aucune suggestion", "제안 없음"},
		"Add to the dictionary":                    {"添加到词典", "加入字典", "辞書に追加", "Añadir al diccionario", "Ajouter au dictionnaire", "사전에 추가"},
		"Ignore until the app closes":              {"忽略，直到应用关闭", "忽略，直到應用程式關閉", "アプリを閉じるまで無視", "Ignorar hasta cerrar la aplicación", "Ignorer jusqu’à la fermeture de l’application", "앱을 닫을 때까지 무시"},
		"Could not add the word to the dictionary": {"无法将该词添加到词典", "無法將該詞加入字典", "単語を辞書に追加できませんでした", "No se pudo añadir la palabra al diccionario", "Impossible d’ajouter le mot au dictionnaire", "단어를 사전에 추가할 수 없습니다"},

		"Add .gitignore templates":  {"添加 .gitignore 模板", "加入 .gitignore 範本", ".gitignore テンプレートを追加", "Añadir plantillas de .gitignore", "Ajouter des modèles .gitignore", ".gitignore 템플릿 추가"},
		"Add .gitignore templates…": {"添加 .gitignore 模板…", "加入 .gitignore 範本…", ".gitignore テンプレートを追加…", "Añadir plantillas de .gitignore…", "Ajouter des modèles .gitignore…", ".gitignore 템플릿 추가…"},
		"Add ready ignore rules for a language, an editor or a system to .gitignore": {
			"将某种语言、编辑器或系统的现成忽略规则加入 .gitignore",
			"將某種語言、編輯器或系統的現成忽略規則加入 .gitignore",
			"言語、エディター、OS 向けの用意された無視ルールを .gitignore に追加します",
			"Añade a .gitignore reglas ya preparadas para un lenguaje, un editor o un sistema",
			"Ajoute à .gitignore des règles prêtes à l’emploi pour un langage, un éditeur ou un système",
			"언어, 편집기 또는 시스템용으로 준비된 무시 규칙을 .gitignore에 추가합니다"},
		"Search templates":      {"搜索模板", "搜尋範本", "テンプレートを検索", "Buscar plantillas", "Rechercher des modèles", "템플릿 검색"},
		"No templates found":    {"未找到模板", "找不到範本", "テンプレートが見つかりません", "No se encontraron plantillas", "Aucun modèle trouvé", "템플릿을 찾을 수 없습니다"},
		"Add":                   {"添加", "加入", "追加", "Añadir", "Ajouter", "추가"},
		"Already in .gitignore": {"已在 .gitignore 中", "已在 .gitignore 中", ".gitignore に追加済み", "Ya está en .gitignore", "Déjà dans .gitignore", "이미 .gitignore에 있음"},
		"Rules the file already has are not repeated. Files Git tracks stay tracked.": {
			"文件中已有的规则不会重复添加。Git 已跟踪的文件仍会继续跟踪。",
			"檔案中已有的規則不會重複加入。Git 已追蹤的檔案仍會繼續追蹤。",
			"既にあるルールは重複して追加されません。Git が追跡中のファイルは追跡されたままです。",
			"Las reglas que el archivo ya tiene no se repiten. Los archivos que Git sigue continúan en seguimiento.",
			"Les règles déjà présentes ne sont pas répétées. Les fichiers suivis par Git le restent.",
			"파일에 이미 있는 규칙은 반복하지 않습니다. Git이 추적하는 파일은 계속 추적됩니다."},
		"The files of this repository cannot be changed now": {"目前无法更改此仓库的文件", "目前無法變更此儲存庫的檔案", "現在このリポジトリのファイルは変更できません", "Ahora no se pueden cambiar los archivos de este repositorio", "Les fichiers de ce dépôt ne peuvent pas être modifiés pour le moment", "지금은 이 저장소의 파일을 변경할 수 없습니다"},
	})
}

func init() { register(addCommitExtraWords) }
