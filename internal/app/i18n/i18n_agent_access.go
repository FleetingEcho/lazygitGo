package i18n

// What coding agents may do in the app, and what is said when they do. Each row
// is Simplified Chinese, Traditional Chinese, Japanese, Korean, Spanish, French.
func agentAccessTranslations() map[string][6]string {
	return map[string][6]string{
		"Let coding agents use lazygitGo": {"允许编程 agent 使用 lazygitGo", "允許程式設計 agent 使用 lazygitGo", "コーディングエージェントに lazygitGo の使用を許可", "코딩 에이전트가 lazygitGo를 사용하도록 허용", "Permitir que los agentes de programación usen lazygitGo", "Autoriser les agents de programmation à utiliser lazygitGo"},
		"An agent such as Claude Code can show you pages here, ask you questions, fill in forms and change some settings. It cannot commit, push or merge through lazygitGo, and asks before it uses a repository it was not started in.": {
			"Claude Code 等 agent 可以在这里给你看页面、向你提问、预填表单和改部分设置。它不能通过 lazygitGo 提交、推送或合并；要用启动位置以外的仓库时会先问你。",
			"Claude Code 等 agent 可以在這裡給您看頁面、向您提問、預填表單和改部分設定。它不能透過 lazygitGo 提交、推送或合併；要用啟動位置以外的儲存庫時會先問您。",
			"Claude Code などのエージェントが、ここでページを見せたり、質問したり、フォームに記入したり、一部の設定を変更したりできます。lazygitGo を通じてコミット、プッシュ、マージはできません。起動した場所以外のリポジトリを使う前には確認します。",
			"Claude Code 같은 에이전트가 여기에서 페이지를 보여 주고, 질문하고, 양식을 채우고, 일부 설정을 바꿀 수 있습니다. lazygitGo를 통해 커밋, 푸시, 병합할 수는 없으며, 시작한 곳이 아닌 저장소를 쓰기 전에 묻습니다.",
			"Un agente como Claude Code puede mostrarte páginas aquí, hacerte preguntas, rellenar formularios y cambiar algunos ajustes. No puede hacer commit, push ni merge a través de lazygitGo, y pregunta antes de usar un repositorio en el que no se inició.",
			"Un agent comme Claude Code peut vous montrer des pages ici, vous poser des questions, remplir des formulaires et modifier certains réglages. Il ne peut ni faire de commit, ni pousser, ni fusionner par lazygitGo, et demande avant d’utiliser un dépôt autre que celui où il a démarré."},
		"MCP when the app opens": {"打开应用时的 MCP", "開啟應用程式時的 MCP", "アプリ起動時の MCP", "앱을 열 때 MCP", "MCP al abrir la app", "MCP à l’ouverture de l’app"},
		"Whether coding agents can use lazygitGo as soon as it opens. You can start and stop MCP at any time.": {
			"打开 lazygitGo 后，编程 agent 是否马上就能使用它。您随时可以启动或停止 MCP。",
			"開啟 lazygitGo 後，程式設計 agent 是否馬上就能使用它。您隨時可以啟動或停止 MCP。",
			"lazygitGo を開いた直後からコーディングエージェントが使えるかどうかです。MCP はいつでも開始、停止できます。",
			"lazygitGo를 열자마자 코딩 에이전트가 사용할 수 있는지 정합니다. MCP는 언제든지 시작하거나 중지할 수 있습니다.",
			"Si los agentes de programación pueden usar lazygitGo en cuanto se abre. Puedes iniciar y detener MCP en cualquier momento.",
			"Indique si les agents de programmation peuvent utiliser lazygitGo dès son ouverture. Vous pouvez démarrer et arrêter MCP à tout moment."},
		"As I left it":                  {"保持上次状态", "保持上次狀態", "前回の状態のまま", "마지막 상태 유지", "Como lo dejé", "Comme je l’ai laissé"},
		"Keep it stopped":               {"保持停止", "保持停止", "停止したまま", "중지 상태로 유지", "Mantenerlo detenido", "Le laisser arrêté"},
		"Let them read the command log": {"允许它们读取命令日志", "允許它們讀取命令記錄", "コマンドログの読み取りを許可", "명령 로그 읽기 허용", "Permitir que lean el registro de comandos", "Les autoriser à lire le journal des commandes"},
		"The Git commands lazygitGo ran and their output, without passwords and keys": {"lazygitGo 执行过的 Git 命令及输出，不含密码和密钥", "lazygitGo 執行過的 Git 命令及輸出，不含密碼和金鑰", "lazygitGo が実行した Git コマンドとその出力。パスワードとキーは除きます", "lazygitGo가 실행한 Git 명령과 출력이며 비밀번호와 키는 제외됩니다", "Los comandos de Git que ejecutó lazygitGo y su salida, sin contraseñas ni claves", "Les commandes Git exécutées par lazygitGo et leur sortie, sans mots de passe ni clés"},
		"Let them see what I have selected":                                           {"允许它们查看我选中的内容", "允許它們查看我選取的內容", "選択中の内容の読み取りを許可", "선택한 내용 보기 허용", "Permitir que vean lo que he seleccionado", "Les laisser voir ce que j’ai sélectionné"},
		"The page, commit, file and lines you have chosen, with the code":             {"您选中的页面、提交、文件和代码行，包括代码内容", "您選取的頁面、提交、檔案和程式碼行，包括程式碼內容", "選択中のページ、コミット、ファイル、行とそのコード", "선택한 페이지, 커밋, 파일, 줄과 해당 코드", "La página, el commit, el archivo y las líneas elegidas, con el código", "La page, le commit, le fichier et les lignes choisis, avec le code"},
		"Connect an agent": {"连接 agent", "連接 agent", "エージェントを接続", "에이전트 연결", "Conectar un agente", "Connecter un agent"},
		"Add this to the agent once and start it again. lazygitGo has to be open when the agent uses it.": {"把它加到 agent 里一次，再重启 agent。agent 使用时，lazygitGo 必须开着。", "將它加到 agent 裡一次，再重新啟動 agent。agent 使用時，lazygitGo 必須開著。", "エージェントに一度追加して、再起動してください。エージェントが使うときは lazygitGo を開いておく必要があります。", "에이전트에 한 번 추가하고 다시 시작하세요. 에이전트가 사용할 때 lazygitGo가 열려 있어야 합니다.", "Añádelo una vez al agente y reinícialo. lazygitGo debe estar abierto cuando el agente lo use.", "Ajoutez ceci une fois à l’agent, puis redémarrez-le. lazygitGo doit être ouvert quand l’agent l’utilise."},
		"Copy for Claude Code":                    {"复制 Claude Code 命令", "複製 Claude Code 命令", "Claude Code 用にコピー", "Claude Code용으로 복사", "Copiar para Claude Code", "Copier pour Claude Code"},
		"Copy as JSON":                            {"复制为 JSON", "複製為 JSON", "JSON としてコピー", "JSON으로 복사", "Copiar como JSON", "Copier en JSON"},
		"Let a coding agent use this repository?": {"允许编程 agent 使用这个仓库吗？", "允許程式設計 agent 使用這個儲存庫嗎？", "コーディングエージェントにこのリポジトリの使用を許可しますか？", "코딩 에이전트가 이 저장소를 사용하도록 허용할까요?", "¿Permitir que un agente de programación use este repositorio?", "Autoriser un agent de programmation à utiliser ce dépôt ?"},
		"It was started somewhere else. This lasts until that agent ends.": {"它不是在这个仓库里启动的。允许后，到该 agent 结束为止有效。", "它不是在這個儲存庫裡啟動的。允許後，到該 agent 結束為止有效。", "このエージェントは別の場所で起動されました。許可はエージェントが終了するまで有効です。", "이 에이전트는 다른 곳에서 시작되었습니다. 허용은 에이전트가 끝날 때까지 유지됩니다.", "Se inició en otro lugar. El permiso dura hasta que termine ese agente.", "Il a été démarré ailleurs. L’autorisation dure jusqu’à la fin de cet agent."},
		"Allow":                                     {"允许", "允許", "許可", "허용", "Permitir", "Autoriser"},
		"Don't allow":                               {"不允许", "不允許", "許可しない", "허용 안 함", "No permitir", "Refuser"},
		"A coding agent wants to show you: %s":      {"编程 agent 想给你看：%s", "程式設計 agent 想給您看：%s", "コーディングエージェントが見せたいページ：%s", "코딩 에이전트가 보여 주려는 페이지: %s", "Un agente de programación quiere mostrarte: %s", "Un agent de programmation veut vous montrer : %s"},
		"A coding agent opened: %s":                 {"编程 agent 打开了：%s", "程式設計 agent 開啟了：%s", "コーディングエージェントが開いたページ：%s", "코딩 에이전트가 연 페이지: %s", "Un agente de programación abrió: %s", "Un agent de programmation a ouvert : %s"},
		"Let %s use this repository?":               {"允许 %s 使用这个仓库吗？", "允許 %s 使用這個儲存庫嗎？", "%s にこのリポジトリの使用を許可しますか？", "%s에서 이 저장소를 사용하도록 허용할까요?", "¿Permitir que %s use este repositorio?", "Autoriser %s à utiliser ce dépôt ?"},
		"%s wants to show you: %s":                  {"%s 想给你看：%s", "%s 想給您看：%s", "%s が見せたいページ：%s", "%s에서 보여 주려는 페이지: %s", "%s quiere mostrarte: %s", "%s veut vous montrer : %s"},
		"%s opened: %s":                             {"%s 打开了：%s", "%s 開啟了：%s", "%s が開いたページ：%s", "%s에서 연 페이지: %s", "%s abrió: %s", "%s a ouvert : %s"},
		"It opens once you close what is open now.": {"关闭当前打开的窗口后，它就会打开。", "關閉目前開啟的視窗後，它就會開啟。", "今開いている画面を閉じると表示されます。", "지금 열려 있는 창을 닫으면 열립니다.", "Se abrirá cuando cierres lo que está abierto ahora.", "S’ouvrira dès que vous fermerez ce qui est ouvert."},
		"The agent says: %s":                        {"agent 留言：%s", "agent 留言：%s", "エージェントからのメモ：%s", "에이전트의 메모: %s", "El agente dice: %s", "L’agent indique : %s"},
		"The comparison was stopped.":               {"比较已停止。", "比較已停止。", "比較を停止しました。", "비교를 중지했습니다.", "Se detuvo la comparación.", "La comparaison a été arrêtée."},
	}
}

func addAgentAccessWords(all catalogSet) {
	for i, language := range [...]string{"zh-Hans", "zh-Hant", "ja", "ko", "es", "fr"} {
		for english, translated := range agentAccessTranslations() {
			all[language][english] = translated[i]
		}
	}
}

func init() { register(addAgentAccessWords) }
