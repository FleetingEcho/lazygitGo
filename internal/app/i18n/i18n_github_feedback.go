package i18n

// The status bar's GitHub button and its two choices. Each row is Simplified
// Chinese, Traditional Chinese, Japanese, Korean, Spanish, French.
func githubFeedbackTranslations() map[string][6]string {
	return map[string][6]string{
		"GitHub feedback":                         {"GitHub 反馈", "GitHub 意見回饋", "GitHub でフィードバック", "GitHub 피드백", "Comentarios en GitHub", "Avis sur GitHub"},
		"Send feedback about lazygitGo on GitHub": {"在 GitHub 上反馈 lazygitGo 的问题或建议", "在 GitHub 上回報 lazygitGo 的問題或建議", "lazygitGo へのフィードバックを GitHub で送る", "GitHub에서 lazygitGo에 대한 피드백 보내기", "Enviar comentarios sobre lazygitGo en GitHub", "Donner son avis sur lazygitGo sur GitHub"},
		"Open an issue or proposal":               {"提交问题或建议", "提交問題或建議", "Issue または提案を作成", "이슈 또는 제안 등록", "Abrir una incidencia o propuesta", "Ouvrir un ticket ou une proposition"},
		"Report a problem or suggest a feature":   {"报告问题，或提出新功能建议", "回報問題，或提出新功能建議", "問題の報告や機能の提案をします", "문제를 신고하거나 기능을 제안합니다", "Informa de un problema o sugiere una función", "Signaler un problème ou suggérer une fonctionnalité"},
		"Start a discussion":                      {"发起讨论", "發起討論", "ディスカッションを始める", "토론 시작", "Iniciar un debate", "Lancer une discussion"},
		"Ask a question or share an idea":         {"提问，或分享你的想法", "提問，或分享您的想法", "質問したり、アイデアを共有したりします", "질문하거나 아이디어를 공유합니다", "Haz una pregunta o comparte una idea", "Poser une question ou partager une idée"},
		"The address was copied:":                 {"网址已复制：", "網址已複製：", "アドレスをコピーしました：", "주소를 복사했습니다:", "Se copió la dirección:", "L’adresse a été copiée :"},
	}
}

func addGitHubFeedbackWords(all catalogSet) {
	for i, language := range [...]string{"zh-Hans", "zh-Hant", "ja", "ko", "es", "fr"} {
		for english, translated := range githubFeedbackTranslations() {
			all[language][english] = translated[i]
		}
	}
}

func init() { register(addGitHubFeedbackWords) }
