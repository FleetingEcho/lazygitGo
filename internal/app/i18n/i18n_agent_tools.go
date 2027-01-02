package i18n

// What coding agents ask and leave in the app: questions, reviews, tours, notes on
// code, and settings. Each row is Simplified Chinese, Traditional Chinese,
// Japanese, Korean, Spanish, French.
func agentToolTranslations() map[string][6]string {
	return map[string][6]string{
		// The card.
		"A coding agent asks":              {"编程 agent 在问你", "程式設計 agent 在問您", "コーディングエージェントからの質問", "코딩 에이전트의 질문", "Un agente de programación pregunta", "Un agent de programmation demande"},
		"A coding agent asks for a review": {"编程 agent 请你审查", "程式設計 agent 請您審查", "コーディングエージェントからのレビュー依頼", "코딩 에이전트의 리뷰 요청", "Un agente de programación pide una revisión", "Un agent de programmation demande une revue"},
		"Tour by a coding agent":           {"编程 agent 的导览", "程式設計 agent 的導覽", "コーディングエージェントによるガイド", "코딩 에이전트의 안내", "Recorrido de un agente de programación", "Visite guidée par un agent de programmation"},
		"%d more":                          {"还有 %d 个", "還有 %d 個", "ほか %d 件", "%d개 더", "%d más", "%d de plus"},
		"Press + beside a line of the diff to leave a note for the agent. Your notes go with your answer.": {"点 diff 行旁的 + 可以给 agent 留言。留言会随你的回答一起发送。", "點 diff 行旁的 + 可以給 agent 留言。留言會隨您的回答一起傳送。", "diff の行の横にある + を押すと、エージェントへのメモを残せます。メモは回答と一緒に送られます。", "diff 줄 옆의 +를 눌러 에이전트에게 메모를 남기세요. 메모는 답변과 함께 전달됩니다.", "Pulsa + junto a una línea del diff para dejar una nota al agente. Tus notas se envían con la respuesta.", "Appuyez sur + à côté d’une ligne du diff pour laisser une note à l’agent. Vos notes partent avec votre réponse."},
		"A coding agent asks you to choose":                                                 {"编程 agent 请你选择", "程式設計 agent 請您選擇", "コーディングエージェントからの選択依頼", "코딩 에이전트의 선택 요청", "Un agente de programación te pide que elijas", "Un agent de programmation vous demande de choisir"},
		"A coding agent is waiting for you":                                                 {"编程 agent 在等你", "程式設計 agent 在等您", "コーディングエージェントが待っています", "코딩 에이전트가 기다리고 있습니다", "Un agente de programación te espera", "Un agent de programmation vous attend"},
		"Choose a commit in the Graph or in History, then hand it over.":                    {"在 Graph 或 History 里选一个提交，然后交给它。", "在 Graph 或 History 裡選一個提交，然後交給它。", "Graph か History でコミットを選び、渡してください。", "Graph 또는 History에서 커밋을 선택한 뒤 넘겨주세요.", "Elige un commit en Graph o en History y entrégalo.", "Choisissez un commit dans Graph ou History, puis transmettez-le."},
		"Choose a file in the Editor, among the changes or in a commit, then hand it over.": {"在编辑器、改动列表或某个提交里选一个文件，然后交给它。", "在編輯器、變更清單或某個提交裡選一個檔案，然後交給它。", "エディター、変更一覧、コミットのいずれかでファイルを選び、渡してください。", "편집기, 변경 목록 또는 커밋에서 파일을 선택한 뒤 넘겨주세요.", "Elige un archivo en el editor, entre los cambios o en un commit, y entrégalo.", "Choisissez un fichier dans l’éditeur, parmi les modifications ou dans un commit, puis transmettez-le."},
		"Select lines in the Editor, then hand them over.":                                  {"在编辑器里选中几行，然后交给它。", "在編輯器裡選取幾行，然後交給它。", "エディターで行を選択し、渡してください。", "편집기에서 줄을 선택한 뒤 넘겨주세요.", "Selecciona líneas en el editor y entrégalas.", "Sélectionnez des lignes dans l’éditeur, puis transmettez-les."},
		"Nothing that fits is chosen yet.":                                                  {"还没有选中符合要求的内容。", "還沒有選取符合要求的內容。", "条件に合うものはまだ選ばれていません。", "아직 알맞은 항목이 선택되지 않았습니다.", "Aún no has elegido nada que sirva.", "Rien de ce qui est demandé n’est encore choisi."},
		"Chosen: %s":                                                                        {"已选：%s", "已選：%s", "選択中: %s", "선택됨: %s", "Elegido: %s", "Choisi : %s"},
		"Hand over":                                                                         {"交给 agent", "交給 agent", "渡す", "넘겨주기", "Entregar", "Transmettre"},
		"Waiting for you":                                                                   {"正在等你", "正在等您", "あなたを待っています", "기다리는 중", "Esperándote", "En attente de votre action"},
		"I will not do this":                                                                {"我不做这个", "我不做這個", "これは行わない", "하지 않겠습니다", "No voy a hacerlo", "Je ne le ferai pas"},
		"Please resolve the conflicts":                                                      {"请解决冲突", "請解決衝突", "競合を解決してください", "충돌을 해결해 주세요", "Resuelve los conflictos", "Veuillez résoudre les conflits"},
		"The agent goes on when no file has a conflict.":                                    {"所有文件都没有冲突后，agent 会继续。", "所有檔案都沒有衝突後，agent 會繼續。", "競合するファイルがなくなると、エージェントが続行します。", "충돌하는 파일이 없어지면 에이전트가 계속합니다.", "El agente continúa cuando ningún archivo tiene conflictos.", "L’agent reprend quand plus aucun fichier n’est en conflit."},
		"Please finish what Git is in the middle of":                                        {"请完成 Git 正在进行的操作", "請完成 Git 正在進行的操作", "Git の進行中の操作を終わらせてください", "Git에서 진행 중인 작업을 마쳐 주세요", "Termina la operación de Git en curso", "Veuillez terminer l’opération Git en cours"},
		"The agent goes on when the merge or rebase has ended.":                             {"合并或变基结束后，agent 会继续。", "合併或變基結束後，agent 會繼續。", "マージまたはリベースが終わると、エージェントが続行します。", "병합이나 리베이스가 끝나면 에이전트가 계속합니다.", "El agente continúa cuando termina el merge o el rebase.", "L’agent reprend quand le merge ou le rebase est terminé."},
		"Please commit":                                                                     {"请提交", "請提交", "コミットしてください", "커밋해 주세요", "Haz el commit", "Veuillez commiter"},
		"The agent goes on when there is a new commit.":                                     {"有新提交后，agent 会继续。", "有新提交後，agent 會繼續。", "新しいコミットができると、エージェントが続行します。", "새 커밋이 생기면 에이전트가 계속합니다.", "El agente continúa cuando hay un commit nuevo.", "L’agent reprend dès qu’il y a un nouveau commit."},
		"Please push the branch":                                                            {"请推送这个分支", "請推送這個分支", "ブランチをプッシュしてください", "브랜치를 푸시해 주세요", "Haz push de la rama", "Veuillez pousser la branche"},
		"The agent goes on when the remote has all commits of the branch.":                  {"分支的提交全部推送到远程后，agent 会继续。", "分支的提交全部推送到遠端後，agent 會繼續。", "ブランチのコミットがすべてリモートに届くと、エージェントが続行します。", "브랜치의 모든 커밋이 원격에 올라가면 에이전트가 계속합니다.", "El agente continúa cuando el remoto tiene todos los commits de la rama.", "L’agent reprend quand le dépôt distant a tous les commits de la branche."},
		"Write an answer":                                                                   {"写下回答", "寫下回答", "回答を入力", "답변 입력", "Escribe una respuesta", "Écrivez une réponse"},
		"Your answer":                                                                       {"你的回答", "您的回答", "あなたの回答", "내 답변", "Tu respuesta", "Votre réponse"},
		"Answer":                                                                            {"回答", "回答", "回答", "답변", "Responder", "Répondre"},
		"Previous":                                                                          {"上一步", "上一步", "前へ", "이전", "Anterior", "Précédent"},
		"Next":                                                                              {"下一步", "下一步", "次へ", "다음", "Siguiente", "Suivant"},
		"Finish":                                                                            {"完成", "完成", "終了", "마침", "Finalizar", "Terminer"},
		"Loading":                                                                           {"正在加载", "正在載入", "読み込み中", "불러오는 중", "Cargando", "Chargement"},
		"This place did not open: %s":                                                       {"这个位置没有打开：%s", "這個位置沒有開啟：%s", "この場所を開けませんでした：%s", "이 위치를 열지 못했습니다: %s", "No se abrió este lugar: %s", "Cet endroit ne s’est pas ouvert : %s"},
		// The notes.
		"Notes on code": {"代码留言", "程式碼留言", "コードのメモ", "코드 메모", "Notas en el código", "Notes sur le code"},
		"What you and coding agents left on lines of code":                             {"你和编程 agent 在代码行上留下的内容", "您和程式設計 agent 在程式碼行上留下的內容", "あなたとコーディングエージェントがコード行に残したメモ", "사용자와 코딩 에이전트가 코드 줄에 남긴 메모", "Lo que tú y los agentes de programación dejaron en líneas de código", "Ce que vous et les agents de programmation avez laissé sur des lignes de code"},
		"Between you and coding agents. Press + beside a line of a diff to write one.": {"你和编程 agent 之间的留言。点 diff 行旁的 + 可以写一条。", "您和程式設計 agent 之間的留言。點 diff 行旁的 + 可以寫一則。", "あなたとコーディングエージェントのやり取りです。diff の行の横にある + で追加できます。", "사용자와 코딩 에이전트 사이의 메모입니다. diff 줄 옆의 +를 눌러 작성하세요.", "Entre tú y los agentes de programación. Pulsa + junto a una línea de un diff para escribir una.", "Entre vous et les agents de programmation. Appuyez sur + à côté d’une ligne de diff pour en écrire une."},
		"There are no notes in this repository.":                                       {"这个仓库没有留言。", "這個儲存庫沒有留言。", "このリポジトリにメモはありません。", "이 저장소에는 메모가 없습니다.", "No hay notas en este repositorio.", "Il n’y a aucune note dans ce dépôt."},
		"Your note":                                                                    {"你的留言", "您的留言", "あなたのメモ", "내 메모", "Tu nota", "Votre note"},
		"Note by a coding agent":                                                       {"编程 agent 的留言", "程式設計 agent 的留言", "コーディングエージェントのメモ", "코딩 에이전트의 메모", "Nota de un agente de programación", "Note d’un agent de programmation"},
		"Note for a coding agent":                                                      {"给编程 agent 的留言", "給程式設計 agent 的留言", "コーディングエージェントへのメモ", "코딩 에이전트에게 남기는 메모", "Nota para un agente de programación", "Note pour un agent de programmation"},
		"Addressed":                                                                    {"agent 已处理", "agent 已處理", "対応済み", "처리됨", "Atendida", "Traitée"},
		"Close note":                                                                   {"关闭留言", "關閉留言", "メモを閉じる", "메모 닫기", "Cerrar nota", "Fermer la note"},
		"Delete note":                                                                  {"删除留言", "刪除留言", "メモを削除", "메모 삭제", "Eliminar nota", "Supprimer la note"},
		"What should be done here?":                                                    {"这里要怎么改？", "這裡要怎麼改？", "ここで何をすべきですか？", "여기서 무엇을 해야 하나요?", "¿Qué hay que hacer aquí?", "Que faut-il faire ici ?"},
		"Only on this computer. Agents read it with list_annotations.": {"只保存在这台电脑上。agent 用 list_annotations 读取。", "只儲存在這台電腦上。agent 用 list_annotations 讀取。", "このコンピューターにだけ保存されます。エージェントは list_annotations で読み取ります。", "이 컴퓨터에만 저장됩니다. 에이전트는 list_annotations로 읽습니다.", "Solo en este equipo. Los agentes la leen con list_annotations.", "Uniquement sur cet ordinateur. Les agents la lisent avec list_annotations."},
		// Agents on other machines.
		"On other machines": {"在其他机器上", "在其他機器上", "ほかのマシン", "다른 컴퓨터", "En otros equipos", "Sur d’autres machines"},
		"An agent in a terminal of an SSH host or a container can use the repository of that terminal, over the app's own connection. It gets no other repository, no settings and no logs.": {"SSH 主机或容器终端里的 agent 可以通过 app 自己的连接使用该终端所在的仓库。它不能用其他仓库，也看不到设置和日志。", "SSH 主機或容器終端機裡的 agent 可以透過 app 自己的連線使用該終端機所在的儲存庫。它不能用其他儲存庫，也看不到設定和記錄。", "SSH ホストやコンテナのターミナルにいるエージェントは、アプリ自身の接続を通じて、そのターミナルのリポジトリを使えます。ほかのリポジトリ、設定、ログは使えません。", "SSH 호스트나 컨테이너 터미널의 에이전트가 앱의 연결을 통해 해당 터미널의 저장소를 사용할 수 있습니다. 다른 저장소, 설정, 로그에는 접근할 수 없습니다.", "Un agente en una terminal de un host SSH o de un contenedor puede usar el repositorio de esa terminal a través de la conexión de la app. No accede a otros repositorios, ni a los ajustes ni a los registros.", "Un agent dans un terminal d’un hôte SSH ou d’un conteneur peut utiliser le dépôt de ce terminal, par la connexion de l’application. Il n’accède à aucun autre dépôt, ni aux réglages, ni aux journaux."},
		"Open a repository on an SSH host or in a container to choose it here.": {"先打开 SSH 主机或容器里的仓库，再到这里选择。", "先開啟 SSH 主機或容器裡的儲存庫，再到這裡選擇。", "SSH ホストまたはコンテナのリポジトリを開くと、ここで選択できます。", "SSH 호스트나 컨테이너의 저장소를 열면 여기에서 선택할 수 있습니다.", "Abre un repositorio en un host SSH o en un contenedor para elegirlo aquí.", "Ouvrez un dépôt sur un hôte SSH ou dans un conteneur pour le choisir ici."},
		"Let agents on %s use lazygitGo":                                        {"允许 %s 上的 agent 使用 lazygitGo", "允許 %s 上的 agent 使用 lazygitGo", "%s のエージェントに lazygitGo の使用を許可", "%s의 에이전트가 lazygitGo를 사용하도록 허용", "Permitir que los agentes de %s usen lazygitGo", "Autoriser les agents de %s à utiliser lazygitGo"},
		"Connect an agent there":                                                {"连接那边的 agent", "連接那邊的 agent", "そのマシンのエージェントを接続", "그곳의 에이전트 연결", "Conectar un agente allí", "Connecter un agent là-bas"},
		"Add this once to the agent on that machine. It needs Python 3 there, except in a container. Start the agent in a terminal of lazygitGo.": {"在那台机器的 agent 里添加一次。那边需要 Python 3，容器除外。要在 lazygitGo 的终端里启动 agent。", "在那台機器的 agent 裡新增一次。那邊需要 Python 3，容器除外。要在 lazygitGo 的終端機裡啟動 agent。", "そのマシンのエージェントに一度追加してください。コンテナ以外では Python 3 が必要です。エージェントは lazygitGo のターミナルで起動してください。", "해당 컴퓨터의 에이전트에 한 번 추가하세요. 컨테이너가 아니면 Python 3이 필요합니다. 에이전트는 lazygitGo 터미널에서 시작하세요.", "Añádelo una vez al agente de ese equipo. Necesita Python 3 allí, salvo en un contenedor. Inicia el agente en una terminal de lazygitGo.", "Ajoutez ceci une fois à l’agent de cette machine. Python 3 y est nécessaire, sauf dans un conteneur. Démarrez l’agent dans un terminal de lazygitGo."},
		"The SSH server does not allow forwarding, so agents there cannot reach lazygitGo.":                                                       {"SSH 服务器禁止转发，那边的 agent 无法连到 lazygitGo。", "SSH 伺服器禁止轉送，那邊的 agent 無法連到 lazygitGo。", "SSH サーバーが転送を許可していないため、そこのエージェントは lazygitGo に接続できません。", "SSH 서버가 포워딩을 허용하지 않아 그곳의 에이전트가 lazygitGo에 연결할 수 없습니다.", "El servidor SSH no permite el reenvío, así que los agentes de allí no pueden conectar con lazygitGo.", "Le serveur SSH n’autorise pas la redirection : les agents ne peuvent pas joindre lazygitGo."},
		"The socket for agents could not be opened in the container, so agents there cannot reach lazygitGo.":                                     {"无法在容器里打开供 agent 使用的 socket，那边的 agent 无法连到 lazygitGo。", "無法在容器裡開啟供 agent 使用的 socket，那邊的 agent 無法連到 lazygitGo。", "コンテナ内でエージェント用のソケットを開けなかったため、そこのエージェントは lazygitGo に接続できません。", "컨테이너에서 에이전트용 소켓을 열 수 없어 그곳의 에이전트가 lazygitGo에 연결할 수 없습니다.", "No se pudo abrir en el contenedor el socket para agentes, así que los agentes de allí no pueden conectar con lazygitGo.", "Le socket des agents n’a pas pu être ouvert dans le conteneur : les agents ne peuvent pas joindre lazygitGo."},
		// What they change and ask for.
		"A coding agent changed a setting":  {"编程 agent 改了一项设置", "程式設計 agent 改了一項設定", "コーディングエージェントが設定を変更しました", "코딩 에이전트가 설정을 변경했습니다", "Un agente de programación cambió un ajuste", "Un agent de programmation a modifié un réglage"},
		"A coding agent turned a hook on":   {"编程 agent 开启了一个 hook", "程式設計 agent 開啟了一個 hook", "コーディングエージェントが hook を有効にしました", "코딩 에이전트가 hook을 켰습니다", "Un agente de programación activó un hook", "Un agent de programmation a activé un hook"},
		"Turn a hook off":                   {"关闭 hook", "關閉 hook", "hook を無効にする", "hook 끄기", "Desactivar un hook", "Désactiver un hook"},
		"Turn this hook off?":               {"关闭这个 hook？", "關閉這個 hook？", "この hook を無効にしますか？", "이 hook을 끌까요?", "¿Desactivar este hook?", "Désactiver ce hook ?"},
		"Connect an agent with fewer tools": {"用较少的工具连接 agent", "用較少的工具連接 agent", "少ないツールでエージェントを接続", "더 적은 도구로 에이전트 연결", "Conectar un agente con menos herramientas", "Connecter un agent avec moins d’outils"},
		"For a model with a small context: it can show you pages, read pull requests, issues and CI logs, and ask you, but not change settings, read logs of the app or fill in forms.": {
			"适合上下文较小的模型：可以打开页面给你看，读取 PR、issue 和 CI 日志，也能向你提问，但不能改设置、读 app 的日志或预填表单。",
			"適合上下文較小的模型：可以開啟頁面給您看，讀取 PR、issue 和 CI 日誌，也能向您提問，但不能改設定、讀 app 的日誌或預填表單。",
			"コンテキストの小さいモデル向けです。ページの表示、プルリクエストや issue、CI ログの読み取り、質問はできますが、設定の変更、アプリのログの読み取り、フォームへの入力はできません。",
			"컨텍스트가 작은 모델용입니다. 페이지를 보여 주고, 풀 리퀘스트와 이슈, CI 로그를 읽고, 질문할 수 있지만 설정 변경, 앱 로그 읽기, 양식 작성은 할 수 없습니다.",
			"Para un modelo con poco contexto: puede mostrarte páginas, leer pull requests, incidencias y registros de CI, y hacerte preguntas, pero no cambiar ajustes, leer los registros de la app ni rellenar formularios.",
			"Pour un modèle au contexte réduit : il peut vous montrer des pages, lire les pull requests, les tickets et les journaux de CI, et vous poser des questions, mais pas modifier les réglages, lire les journaux de l’application ni remplir des formulaires."},
		"Turn this safeguard off?": {"关闭这项保护？", "關閉這項保護？", "この保護を無効にしますか？", "이 보호 기능을 끌까요?", "¿Desactivar esta protección?", "Désactiver cette protection ?"},
		"A coding agent asks for this. You can turn it on again in Settings.": {"这是编程 agent 提出的。之后可以在设置里重新打开。", "這是程式設計 agent 提出的。之後可以在設定裡重新開啟。", "コーディングエージェントからの依頼です。設定でいつでも再び有効にできます。", "코딩 에이전트가 요청했습니다. 설정에서 다시 켤 수 있습니다.", "Lo pide un agente de programación. Puedes volver a activarla en Configuración.", "Un agent de programmation le demande. Vous pouvez la réactiver dans les paramètres."},
		"Turn off": {"关闭", "關閉", "無効にする", "끄기", "Desactivar", "Désactiver"},
		"A coding agent asks for this. What the hook checks is not checked any more.": {"这是编程 agent 提出的。关闭后，这个 hook 检查的内容不再检查。", "這是程式設計 agent 提出的。關閉後，這個 hook 檢查的內容不再檢查。", "コーディングエージェントからの依頼です。この hook による確認は行われなくなります。", "코딩 에이전트의 요청입니다. 이 hook이 하던 검사가 더 이상 실행되지 않습니다.", "Lo pide un agente de programación. Ya no se comprobará lo que comprueba el hook.", "Un agent de programmation le demande. Ce que le hook vérifie ne le sera plus."},
		"Run hook commands":                {"运行 hook 命令", "執行 hook 命令", "hook のコマンドを実行", "hook 명령 실행", "Ejecutar comandos de hooks", "Exécuter les commandes des hooks"},
		"Run the commands of these hooks?": {"运行这些 hook 的命令？", "執行這些 hook 的命令？", "これらの hook のコマンドを実行しますか？", "이 hook들의 명령을 실행할까요?", "¿Ejecutar los comandos de estos hooks?", "Exécuter les commandes de ces hooks ?"},
		"A coding agent wants to try the hooks. They may run programs on this computer.": {"编程 agent 想试运行这些 hook。它们可能会在这台电脑上运行程序。", "程式設計 agent 想試執行這些 hook。它們可能會在這台電腦上執行程式。", "コーディングエージェントが hook を試そうとしています。このコンピューターでプログラムが実行される場合があります。", "코딩 에이전트가 hook을 시험하려고 합니다. 이 컴퓨터에서 프로그램이 실행될 수 있습니다.", "Un agente de programación quiere probar los hooks. Pueden ejecutar programas en este equipo.", "Un agent de programmation veut essayer les hooks. Ils peuvent exécuter des programmes sur cet ordinateur."},
		"Replace what you have written?":           {"替换你写的内容？", "取代您寫的內容？", "入力した内容を置き換えますか？", "작성한 내용을 바꿀까요?", "¿Reemplazar lo que has escrito?", "Remplacer ce que vous avez écrit ?"},
		"A coding agent has a text for this form.": {"编程 agent 为这个表单准备了内容。", "程式設計 agent 為這個表單準備了內容。", "コーディングエージェントがこのフォームの文章を用意しました。", "코딩 에이전트가 이 양식에 넣을 내용을 준비했습니다.", "Un agente de programación tiene un texto para este formulario.", "Un agent de programmation a un texte pour ce formulaire."},
		"Agent checkpoint":                         {"Agent 检查点", "Agent 檢查點", "エージェントのチェックポイント", "에이전트 체크포인트", "Punto de control del agente", "Point de contrôle de l’agent"},
	}
}

func addAgentToolWords(all catalogSet) {
	for i, language := range [...]string{"zh-Hans", "zh-Hant", "ja", "ko", "es", "fr"} {
		for _, words := range []map[string][6]string{agentToolTranslations(), agentDialogTranslations(), agentWorkTranslations(), aiSettingsTranslations(), aiChatTranslations(), aiGuideTranslations(), windowTranslations()} {
			for english, translated := range words {
				// A word that is said elsewhere too stays as it is there.
				if all[language][english] == "" {
					all[language][english] = translated[i]
				}
			}
		}
	}
}

func init() { register(addAgentToolWords) }
