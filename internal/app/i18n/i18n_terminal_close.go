package i18n

// The questions asked before terminals are closed, and what is said of a shell
// that stopped on its own. Each row is Simplified
// Chinese, Traditional Chinese, Japanese, Korean, Spanish, French.
func terminalCloseTranslations() map[string][6]string {
	return map[string][6]string{
		"The connection to the SSH host was lost.":             {"与 SSH 主机的连接已断开。", "與 SSH 主機的連線已中斷。", "SSH ホストとの接続が切断されました。", "SSH 호스트와의 연결이 끊어졌습니다.", "Se perdió la conexión con el host SSH.", "La connexion avec l’hôte SSH a été perdue."},
		"The shell exited with code %d.":                       {"shell 已退出，退出码为 %d。", "shell 已結束，結束代碼為 %d。", "シェルが終了コード %d で終了しました。", "셸이 종료 코드 %d(으)로 종료되었습니다.", "El shell terminó con el código %d.", "Le shell s’est terminé avec le code %d."},
		"Reconnect":                                            {"重新连接", "重新連線", "再接続", "다시 연결", "Reconectar", "Se reconnecter"},
		"%d idle terminals will be closed.":                    {"将关闭 %d 个空闲终端。", "將關閉 %d 個閒置的終端機。", "待機中のターミナル %d 個を閉じます。", "유휴 터미널 %d개를 닫습니다.", "Se cerrarán %d terminales inactivos.", "%d terminaux inactifs seront fermés."},
		"No command is running in them.":                       {"这些终端里没有命令在运行。", "這些終端機裡沒有命令在執行。", "実行中のコマンドはありません。", "실행 중인 명령이 없습니다.", "No hay ningún comando en ejecución en ellos.", "Aucune commande n’y est en cours."},
		"1 terminal is running a command.":                     {"1 个终端正在运行命令。", "1 個終端機正在執行命令。", "1 個のターミナルでコマンドを実行中です。", "터미널 1개에서 명령을 실행 중입니다.", "1 terminal está ejecutando un comando.", "1 terminal exécute une commande."},
		"%d terminals are running commands.":                   {"%d 个终端正在运行命令。", "%d 個終端機正在執行命令。", "%d 個のターミナルでコマンドを実行中です。", "터미널 %d개에서 명령을 실행 중입니다.", "%d terminales están ejecutando comandos.", "%d terminaux exécutent des commandes."},
		"1 SSH terminal may still be running a command.":       {"1 个 SSH 终端可能仍在运行命令。", "1 個 SSH 終端機可能仍在執行命令。", "1 個の SSH ターミナルでコマンドがまだ実行中の可能性があります。", "SSH 터미널 1개에서 명령이 아직 실행 중일 수 있습니다.", "1 terminal SSH puede estar ejecutando un comando.", "1 terminal SSH exécute peut-être encore une commande."},
		"%d SSH terminals may still be running commands.":      {"%d 个 SSH 终端可能仍在运行命令。", "%d 個 SSH 終端機可能仍在執行命令。", "%d 個の SSH ターミナルでコマンドがまだ実行中の可能性があります。", "SSH 터미널 %d개에서 명령이 아직 실행 중일 수 있습니다.", "%d terminales SSH pueden estar ejecutando comandos.", "%d terminaux SSH exécutent peut-être encore des commandes."},
		"A command may still be running in this SSH terminal.": {"此 SSH 终端中可能仍有命令在运行。", "此 SSH 終端機中可能仍有命令在執行。", "この SSH ターミナルではコマンドがまだ実行中の可能性があります。", "이 SSH 터미널에서 명령이 아직 실행 중일 수 있습니다.", "Puede que aún haya un comando en ejecución en este terminal SSH.", "Une commande est peut-être encore en cours dans ce terminal SSH."},
		"lazygitGo cannot see what runs on the remote host. Closing the terminal ends its session there.": {"lazygitGo 看不到远程主机上正在运行什么。关闭终端会结束它在远程主机上的会话。", "lazygitGo 看不到遠端主機上正在執行什麼。關閉終端機會結束它在遠端主機上的工作階段。", "lazygitGo からはリモートホストで実行中のものを確認できません。ターミナルを閉じると、そのホスト上のセッションが終了します。", "lazygitGo는 원격 호스트에서 무엇이 실행 중인지 알 수 없습니다. 터미널을 닫으면 원격 호스트의 세션이 종료됩니다.", "lazygitGo no puede ver qué se ejecuta en el host remoto. Al cerrar el terminal, termina su sesión allí.", "lazygitGo ne peut pas voir ce qui s’exécute sur l’hôte distant. Fermer le terminal y met fin à sa session."},
		"Terminals in use": {"终端仍在使用", "終端機仍在使用", "使用中のターミナル", "사용 중인 터미널", "Terminales en uso", "Terminaux en cours d’utilisation"},
		"Closing stops what they run, and unsaved work in them is lost. Repositories: %s": {"关闭会中断其中正在运行的命令，未保存的内容会丢失。所在仓库：%s", "關閉會中斷其中正在執行的命令，未儲存的內容會遺失。所在儲存庫：%s", "閉じると実行中のコマンドは停止し、保存していない作業は失われます。リポジトリ：%s", "닫으면 실행 중인 명령이 중지되고 저장하지 않은 작업이 사라집니다. 저장소: %s", "Al cerrar se detiene lo que ejecutan y se pierde el trabajo sin guardar. Repositorios: %s", "La fermeture arrête ce qu’ils exécutent et le travail non enregistré est perdu. Dépôts : %s"},
	}
}

func addTerminalCloseWords(all catalogSet) {
	for i, language := range [...]string{"zh-Hans", "zh-Hant", "ja", "ko", "es", "fr"} {
		for english, translated := range terminalCloseTranslations() {
			all[language][english] = translated[i]
		}
	}
}

func init() { register(addTerminalCloseWords) }
