package i18n

// The crash log, and the diagnostics the user exports.
func addDiagnosticsWords(all catalogSet) {
	for key, values := range map[string][6]string{
		"Crashes and contained faults, written only when something goes wrong. The latest 5 crashes are kept.": {
			"崩溃和被拦下的错误，仅在出错时写入。保留最近 5 次崩溃。",
			"當機和被攔下的錯誤，僅在出錯時寫入。保留最近 5 次當機。",
			"クラッシュと食い止めたエラーの記録。問題が起きた時だけ書き込まれ、最新 5 件のクラッシュを残します。",
			"Cierres inesperados y fallos contenidos; solo se escribe cuando algo falla. Se conservan los 5 últimos cierres.",
			"Plantages et erreurs contenues, écrits seulement en cas de problème. Les 5 derniers plantages sont conservés.",
			"충돌과 막아 낸 오류로, 문제가 생길 때만 기록됩니다. 최근 충돌 5개를 보관합니다.",
		},
		"Export diagnostics": {
			"导出诊断信息",
			"匯出診斷資訊",
			"診断情報を書き出す",
			"Exportar diagnóstico",
			"Exporter le diagnostic",
			"진단 정보 내보내기",
		},
		"Diagnostics": {
			"诊断信息",
			"診斷資訊",
			"診断情報",
			"Diagnóstico",
			"Diagnostic",
			"진단 정보",
		},
		"Crash logs and version details in one text file, to read or attach to an issue. Nothing is sent.": {
			"把崩溃日志和版本信息存成一个文本文件，可自己查看或附在问题反馈里。不会自动发送。",
			"把當機記錄和版本資訊存成一個文字檔，可自行檢視或附在問題回報裡。不會自動傳送。",
			"クラッシュログとバージョン情報を 1 つのテキストファイルにまとめます。確認や問題の報告に使えます。送信はされません。",
			"Registros de cierres y datos de versión en un archivo de texto, para leerlo o adjuntarlo a una incidencia. No se envía nada.",
			"Journaux de plantage et versions dans un fichier texte, à lire ou à joindre à un ticket. Rien n’est envoyé.",
			"충돌 로그와 버전 정보를 텍스트 파일 하나로 저장해 직접 보거나 이슈에 첨부할 수 있습니다. 아무것도 전송하지 않습니다.",
		},
		"Save crash logs and version details as a text file. Nothing is sent": {
			"把崩溃日志和版本信息存成文本文件，不会自动发送",
			"把當機記錄和版本資訊存成文字檔，不會自動傳送",
			"クラッシュログとバージョン情報をテキストファイルに保存します。送信はされません",
			"Guarda registros de cierres y datos de versión en un archivo de texto. No se envía nada",
			"Enregistre les journaux de plantage et les versions dans un fichier texte. Rien n’est envoyé",
			"충돌 로그와 버전 정보를 텍스트 파일로 저장합니다. 아무것도 전송하지 않습니다",
		},
		"Saved the diagnostics": {
			"已保存诊断信息",
			"已儲存診斷資訊",
			"診断情報を保存しました",
			"Diagnóstico guardado",
			"Diagnostic enregistré",
			"진단 정보를 저장했습니다",
		},
		"Text files": {
			"文本文件",
			"文字檔",
			"テキストファイル",
			"Archivos de texto",
			"Fichiers texte",
			"텍스트 파일",
		},
		"lazygitGo closed unexpectedly last time": {
			"lazygitGo 上次意外退出",
			"lazygitGo 上次意外結束",
			"前回 lazygitGo が予期せず終了しました",
			"lazygitGo se cerró inesperadamente la última vez",
			"lazygitGo s’est fermé de façon inattendue la dernière fois",
			"지난번에 lazygitGo가 예기치 않게 종료되었습니다",
		},
		"A crash log was kept on this computer. Nothing was sent.": {
			"崩溃日志已保存在本机，没有发送给任何人。",
			"當機記錄已儲存在本機，沒有傳送給任何人。",
			"クラッシュログはこのコンピューターに保存されました。送信はされていません。",
			"Se guardó un registro del cierre en este equipo. No se envió nada.",
			"Un journal du plantage a été conservé sur cet ordinateur. Rien n’a été envoyé.",
			"충돌 로그를 이 컴퓨터에 보관했습니다. 아무것도 전송하지 않았습니다.",
		},
	} {
		for i, lang := range [...]string{"zh-Hans", "zh-Hant", "ja", "es", "fr", "ko"} {
			all[lang][key] = values[i]
		}
	}
}

func init() { register(addDiagnosticsWords) }
