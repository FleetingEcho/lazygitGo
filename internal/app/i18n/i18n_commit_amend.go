package i18n

// The tick that amends the last commit, a pasted message, the words in the
// header and the highlight of the current branch. Each row is Simplified Chinese,
// Traditional Chinese, Japanese, Korean, Spanish, French.
func commitAmendTranslations() map[string][6]string {
	return map[string][6]string{
		"Amend":             {"修改", "修改", "修正", "수정", "Enmendar", "Amender"},
		"Amend last commit": {"修改上次提交", "修改上次提交", "直前のコミットを修正", "마지막 커밋 수정", "Enmendar el último commit", "Amender le dernier commit"},
		"Change the last commit: its message is filled in, and staged changes are added to it": {"修改上一次提交：自动填入原来的提交信息，已暂存的更改会并入该提交", "修改上一次提交：自動填入原本的提交訊息，已暫存的變更會併入該提交", "直前のコミットを変更します。元のメッセージが入力され、ステージ済みの変更が追加されます", "마지막 커밋을 바꿉니다. 원래 메시지가 채워지고 스테이징된 변경 사항이 추가됩니다", "Cambia el último commit: se rellena su mensaje y se le añaden los cambios preparados", "Modifie le dernier commit : son message est repris et les changements indexés y sont ajoutés"},
		"Could not read the last commit's message":                                             {"无法读取上次提交的信息", "無法讀取上次提交的訊息", "直前のコミットのメッセージを読み取れませんでした", "마지막 커밋의 메시지를 읽을 수 없습니다", "No se pudo leer el mensaje del último commit", "Impossible de lire le message du dernier commit"},
		"The last commit would stay as it is":                                                  {"上次提交没有需要修改的内容", "上次提交沒有需要修改的內容", "直前のコミットに変更はありません", "마지막 커밋에 바뀌는 내용이 없습니다", "El último commit quedaría igual", "Le dernier commit resterait inchangé"},
		"Change its message or stage a file, then amend again.":                                {"请先修改提交信息或暂存文件，再重试。", "請先修改提交訊息或暫存檔案，再重試。", "メッセージを変更するかファイルをステージしてから、もう一度お試しください。", "메시지를 바꾸거나 파일을 스테이징한 뒤 다시 시도하세요.", "Cambia el mensaje o prepara un archivo y vuelve a intentarlo.", "Modifiez le message ou indexez un fichier, puis réessayez."},
		"The last commit is no longer the one you were editing":                                {"上次提交已经变了，不再是你正在修改的那一个", "上次提交已經變了，不再是您正在修改的那一個", "直前のコミットが、編集中のものから変わりました", "마지막 커밋이 편집 중이던 커밋과 달라졌습니다", "El último commit ya no es el que estabas editando", "Le dernier commit n’est plus celui que vous modifiiez"},
		"Your draft is back, and the message you edited was added to its description.":         {"草稿已恢复，你编辑过的信息已加到草稿的描述后面。", "草稿已還原，您編輯過的訊息已加到草稿的描述後面。", "下書きを元に戻し、編集したメッセージをその説明の後ろに追加しました。", "초안을 되돌리고, 편집한 메시지를 초안의 설명 뒤에 추가했습니다.", "Tu borrador ha vuelto y el mensaje que editaste se ha añadido a su descripción.", "Votre brouillon est revenu et le message modifié a été ajouté à sa description."},
		"Highlight current branch (%s)":                                                        {"高亮当前分支（%s）", "醒目顯示目前分支（%s）", "現在のブランチをハイライト（%s）", "현재 브랜치 강조(%s)", "Resaltar la rama actual (%s)", "Mettre en évidence la branche actuelle (%s)"},
		"The last commit is already on a remote. Amending replaces it, so the branch will need a force push, and anyone who has the old commit will be affected.": {"上次提交已经在远程仓库中。修改会用新的提交替换它，之后需要强制推送，已拉取旧提交的人也会受影响。", "上次提交已經在遠端儲存庫中。修改會以新的提交取代它，之後需要強制推送，已拉取舊提交的人也會受影響。", "直前のコミットはすでにリモートにあります。修正すると新しいコミットに置き換わるため、強制プッシュが必要になり、元のコミットを取得済みの人にも影響します。", "마지막 커밋은 이미 원격에 있습니다. 수정하면 새 커밋으로 바뀌므로 강제 푸시가 필요하며, 이전 커밋을 받은 사람에게도 영향을 줍니다.", "El último commit ya está en un remoto. Enmendarlo lo reemplaza, así que la rama necesitará un push forzado y afectará a quien tenga el commit anterior.", "Le dernier commit est déjà sur un dépôt distant. L’amender le remplace : la branche devra être poussée de force, et ceux qui ont l’ancien commit seront touchés."},
		"Not pushed yet": {"尚未推送", "尚未推送", "未プッシュ", "아직 푸시하지 않음", "Aún sin enviar", "Pas encore poussé"},
		"Not pushed yet: no remote branch has this commit":                     {"尚未推送：所有远程分支上都没有这个提交", "尚未推送：所有遠端分支上都沒有這個提交", "未プッシュ：このコミットはどのリモートブランチにもありません", "아직 푸시하지 않음: 어떤 원격 브랜치에도 이 커밋이 없습니다", "Aún sin enviar: ninguna rama remota tiene este commit", "Pas encore poussé : aucune branche distante n’a ce commit"},
		"Every commit of this branch is on a remote.":                          {"本分支的提交都已在远程仓库中。", "本分支的提交都已在遠端儲存庫中。", "このブランチのコミットはすべてリモートにあります。", "이 브랜치의 모든 커밋이 원격에 있습니다.", "Todos los commits de esta rama están en un remoto.", "Tous les commits de cette branche sont sur un dépôt distant."},
		"There is no remote branch to compare with yet.":                       {"还没有可供比较的远程分支。", "還沒有可供比較的遠端分支。", "比較できるリモートブランチがまだありません。", "비교할 원격 브랜치가 아직 없습니다.", "Aún no hay ninguna rama remota con la que comparar.", "Il n’y a pas encore de branche distante à comparer."},
		"This branch has no commits of its own.":                               {"本分支没有自己的提交。", "本分支沒有自己的提交。", "このブランチ独自のコミットはありません。", "이 브랜치만의 커밋이 없습니다.", "Esta rama no tiene commits propios.", "Cette branche n’a pas de commits qui lui soient propres."},
		"%s commits not pushed":                                                {"%s 个提交尚未推送", "%s 個提交尚未推送", "未プッシュのコミット：%s 件", "푸시하지 않은 커밋 %s개", "Commits sin enviar: %s", "Commits non poussés : %s"},
		"%s commits since %s":                                                  {"%s 个提交，自 %s 之后", "%s 個提交，自 %s 之後", "コミット %s 件（%s 以降）", "커밋 %s개(%s 이후)", "%s commits desde %s", "%s commits depuis %s"},
		"Highlight unpushed commits":                                           {"高亮未推送的提交", "醒目顯示未推送的提交", "未プッシュのコミットをハイライト", "푸시하지 않은 커밋 강조", "Resaltar los commits sin enviar", "Surligner les commits non poussés"},
		"Highlight unpushed commits (%s)":                                      {"高亮未推送的提交（%s）", "醒目顯示未推送的提交（%s）", "未プッシュのコミットをハイライト（%s）", "푸시하지 않은 커밋 강조(%s)", "Resaltar los commits sin enviar (%s)", "Surligner les commits non poussés (%s)"},
		"Highlight this branch's changes":                                      {"高亮本分支的改动", "醒目顯示本分支的變更", "このブランチの変更をハイライト", "이 브랜치의 변경 강조", "Resaltar los cambios de esta rama", "Surligner les changements de cette branche"},
		"Highlight this branch's changes (%s)":                                 {"高亮本分支的改动（%s）", "醒目顯示本分支的變更（%s）", "このブランチの変更をハイライト（%s）", "이 브랜치의 변경 강조(%s)", "Resaltar los cambios de esta rama (%s)", "Surligner les changements de cette branche (%s)"},
		"Commits of the current branch that no remote branch has":              {"当前分支中，所有远程分支上都没有的提交", "目前分支中，所有遠端分支上都沒有的提交", "現在のブランチのうち、どのリモートブランチにもないコミット", "현재 브랜치에서 어떤 원격 브랜치에도 없는 커밋", "Commits de la rama actual que ninguna rama remota tiene", "Commits de la branche actuelle qu’aucune branche distante n’a"},
		"Pushed or not, everything the current branch has that %s does not":    {"当前分支有、而 %s 没有的所有提交，不论是否已推送", "目前分支有、而 %s 沒有的所有提交，不論是否已推送", "現在のブランチにあって %s にないすべてのコミット（プッシュ済みかどうかを問わず）", "푸시 여부와 관계없이 현재 브랜치에는 있고 %s에는 없는 모든 커밋", "Todo lo que tiene la rama actual y no tiene %s, enviado o no", "Tout ce que la branche actuelle a et que %s n’a pas, poussé ou non"},
		"Go to where this branch started":                                      {"跳到分叉点", "跳到分叉點", "分岐点へ移動", "분기 지점으로 이동", "Ir a donde empezó esta rama", "Aller au point de départ de cette branche"},
		"The commit of %s this branch grew from":                               {"本分支从 %s 分出来的那个提交", "本分支從 %s 分出來的那個提交", "このブランチが %s から分岐したコミット", "이 브랜치가 %s에서 갈라져 나온 커밋", "El commit de %s del que salió esta rama", "Le commit de %s d’où part cette branche"},
		"Mark commits not pushed yet":                                          {"标记尚未推送的提交", "標記尚未推送的提交", "未プッシュのコミットに印を付ける", "아직 푸시하지 않은 커밋 표시", "Marcar los commits aún sin enviar", "Marquer les commits pas encore poussés"},
		"In the Graph, an arrow beside each commit that no remote branch has.": {"在提交图中，所有远程分支上都没有的提交旁会显示一个箭头。", "在提交圖中，所有遠端分支上都沒有的提交旁會顯示一個箭頭。", "グラフで、どのリモートブランチにもないコミットの横に矢印を表示します。", "그래프에서 어떤 원격 브랜치에도 없는 커밋 옆에 화살표를 표시합니다.", "En el Grafo, una flecha junto a cada commit que ninguna rama remota tiene.", "Dans le Graphe, une flèche à côté de chaque commit qu’aucune branche distante n’a."},
		"Highlight the chosen commit":                                          {"高亮选中的提交", "醒目顯示選取的提交", "選択したコミットをハイライト", "선택한 커밋 강조", "Resaltar el commit elegido", "Surligner le commit choisi"},
		"Highlight the current branch":                                         {"高亮当前分支", "醒目顯示目前分支", "現在のブランチをハイライト", "현재 브랜치 강조", "Resaltar la rama actual", "Surligner la branche actuelle"},
		"Chosen commit":                                                        {"选中提交", "選取提交", "選択したコミット", "선택한 커밋", "Commit elegido", "Commit choisi"},
		"Whole":                                                                {"整条分支", "整條分支", "ブランチ全体", "브랜치 전체", "Toda", "Entière"},
		"Own changes":                                                          {"分支改动", "分支變更", "独自の変更", "자체 변경", "Sus cambios", "Ses ajouts"},
		"Back to top":                                                          {"回到顶部", "回到頂端", "先頭に戻る", "맨 위로", "Volver arriba", "Retour en haut"},
		"Back to the top of the list":                                          {"回到列表顶部", "回到清單頂端", "リストの先頭に戻る", "목록 맨 위로 이동", "Volver al principio de la lista", "Revenir en haut de la liste"},
		"vs %s":                                                                {"相对 %s", "相對 %s", "%s との比較", "%s 기준", "respecto a %s", "par rapport à %s"},
		"Compare with another branch":                                          {"与其他分支比较", "與其他分支比較", "別のブランチと比較", "다른 브랜치와 비교", "Comparar con otra rama", "Comparer avec une autre branche"},
		"Click to compare with another branch.":                                {"点击可换一个分支比较。", "點選可換一個分支比較。", "クリックすると別のブランチと比較できます。", "클릭하면 다른 브랜치와 비교할 수 있습니다.", "Haz clic para comparar con otra rama.", "Cliquez pour comparer avec une autre branche."},
		"Drag to reorder. The panel opens on the first tab.":                   {"拖动可调整顺序，面板打开时显示第一个标签页。", "拖曳可調整順序，面板開啟時顯示第一個分頁。", "ドラッグで並べ替えます。パネルは先頭のタブで開きます。", "끌어서 순서를 바꿉니다. 패널은 첫 번째 탭으로 열립니다.", "Arrastra para reordenar. El panel se abre en la primera pestaña.", "Faites glisser pour réorganiser. Le panneau s’ouvre sur le premier onglet."},
		"Skip hooks":                                                           {"跳过钩子", "略過鉤子", "フックをスキップ", "훅 건너뛰기", "Omitir hooks", "Ignorer les hooks"},
		"Show the description and options":                                     {"显示描述和选项", "顯示描述和選項", "説明とオプションを表示", "설명 및 옵션 표시", "Mostrar la descripción y las opciones", "Afficher la description et les options"},
		"Hide the description and options":                                     {"收起描述和选项", "收合描述和選項", "説明とオプションを隠す", "설명 및 옵션 숨기기", "Ocultar la descripción y las opciones", "Masquer la description et les options"},
		"Show words on Fetch, Pull and Push":                                   {"在“抓取”“拉取”“推送”按钮上显示文字", "在「擷取」「拉取」「推送」按鈕上顯示文字", "フェッチ・プル・プッシュのボタンに文字を表示", "페치, 풀, 푸시 버튼에 글자 표시", "Mostrar texto en Fetch, Pull y Push", "Afficher le texte sur Récupérer, Pull et Pousser"},
		"The words beside the icons in the header. They are left out while the window is too narrow for them.": {"在顶栏图标旁显示文字。窗口宽度不足时会自动隐藏。", "在頂端列圖示旁顯示文字。視窗寬度不足時會自動隱藏。", "ヘッダーのアイコンの横に文字を表示します。ウィンドウの幅が足りないときは自動的に隠れます。", "헤더 아이콘 옆에 글자를 표시합니다. 창이 좁으면 자동으로 숨겨집니다.", "El texto junto a los iconos de la cabecera. Se oculta cuando la ventana es demasiado estrecha.", "Le texte à côté des icônes de l’en-tête. Il est masqué quand la fenêtre est trop étroite."},
		"Fix the last commit in place": {"直接修改上次提交", "直接修改上次提交", "直前のコミットをその場で修正", "마지막 커밋을 바로 수정", "Corrige el último commit al momento", "Corrigez le dernier commit sur place"},
		"Open the arrow beside the commit message and tick Amend last commit: the old message is filled in, ready to edit. A message of several lines can now be pasted too, and its lines after the first become the description.": {"点击提交信息左侧的箭头，勾选“修改上次提交”，原来的信息会自动填入，可直接编辑。现在也可以粘贴多行提交信息，第一行之后的内容会自动成为描述。", "點選提交訊息左側的箭頭，勾選「修改上次提交」，原本的訊息會自動填入，可直接編輯。現在也可以貼上多行提交訊息，第一行之後的內容會自動成為描述。", "コミットメッセージの左の矢印を開いて「直前のコミットを修正」にチェックを入れると、元のメッセージが入力され、そのまま編集できます。複数行のメッセージも貼り付けられ、2 行目以降は説明になります。", "커밋 메시지 왼쪽의 화살표를 열고 ‘마지막 커밋 수정’을 선택하면 원래 메시지가 채워져 바로 편집할 수 있습니다. 여러 줄 메시지도 붙여넣을 수 있으며, 첫 줄 다음은 설명이 됩니다.", "Abre la flecha junto al mensaje y marca Enmendar el último commit: se rellena el mensaje anterior, listo para editar. También puedes pegar un mensaje de varias líneas; lo que sigue a la primera pasa a la descripción.", "Ouvrez la flèche à côté du message et cochez Amender le dernier commit : l’ancien message est repris, prêt à être modifié. Vous pouvez aussi coller un message de plusieurs lignes ; la suite de la première devient la description."},
	}
}

func addCommitAmendWords(all catalogSet) {
	for i, language := range [...]string{"zh-Hans", "zh-Hant", "ja", "ko", "es", "fr"} {
		for english, translated := range commitAmendTranslations() {
			all[language][english] = translated[i]
		}
	}
}

func init() { register(addCommitAmendWords) }
