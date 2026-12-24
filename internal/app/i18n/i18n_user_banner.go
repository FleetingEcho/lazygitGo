package i18n

// The banner under the workspace sidebar and its setting.
func userBannerTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {
			"Show email in user banner":                                      "在用户横幅中显示邮箱",
			"Show your Git email under your name in the user banner":         "在用户横幅的姓名下方显示你的 Git 邮箱",
			"Hide email in user banner":                                      "在用户横幅中隐藏邮箱",
			"Show user banner":                                               "显示用户横幅",
			"Your Git name and email at the bottom of the workspace sidebar": "在工作区侧边栏底部显示你的 Git 姓名和邮箱",
			"Hide user banner":                                               "隐藏用户横幅",
			"Hide user banner. Settings can show it again.":                  "隐藏用户横幅。可在设置中重新显示。",
		},
		"zh-Hant": {
			"Show email in user banner":                                      "在使用者橫幅中顯示電子郵件",
			"Show your Git email under your name in the user banner":         "在使用者橫幅的姓名下方顯示你的 Git 電子郵件",
			"Hide email in user banner":                                      "在使用者橫幅中隱藏電子郵件",
			"Show user banner":                                               "顯示使用者橫幅",
			"Your Git name and email at the bottom of the workspace sidebar": "在工作區側欄底部顯示你的 Git 姓名和電子郵件",
			"Hide user banner":                                               "隱藏使用者橫幅",
			"Hide user banner. Settings can show it again.":                  "隱藏使用者橫幅。可在設定中重新顯示。",
		},
		"ja": {
			"Show email in user banner":                                      "ユーザーバナーにメールを表示",
			"Show your Git email under your name in the user banner":         "ユーザーバナーの名前の下に Git のメールを表示",
			"Hide email in user banner":                                      "ユーザーバナーのメールを隠す",
			"Show user banner":                                               "ユーザーバナーを表示",
			"Your Git name and email at the bottom of the workspace sidebar": "ワークスペースのサイドバー下部に Git の名前とメールを表示",
			"Hide user banner":                                               "ユーザーバナーを隠す",
			"Hide user banner. Settings can show it again.":                  "ユーザーバナーを隠します。設定から再表示できます。",
		},
		"ko": {
			"Show email in user banner":                                      "사용자 배너에 이메일 표시",
			"Show your Git email under your name in the user banner":         "사용자 배너의 이름 아래에 Git 이메일 표시",
			"Hide email in user banner":                                      "사용자 배너에서 이메일 숨기기",
			"Show user banner":                                               "사용자 배너 표시",
			"Your Git name and email at the bottom of the workspace sidebar": "작업 공간 사이드바 아래에 Git 이름과 이메일 표시",
			"Hide user banner":                                               "사용자 배너 숨기기",
			"Hide user banner. Settings can show it again.":                  "사용자 배너를 숨깁니다. 설정에서 다시 표시할 수 있습니다.",
		},
		"es": {
			"Show email in user banner":                                      "Mostrar el correo en el banner de usuario",
			"Show your Git email under your name in the user banner":         "Muestra tu correo de Git bajo tu nombre en el banner de usuario",
			"Hide email in user banner":                                      "Ocultar el correo en el banner de usuario",
			"Show user banner":                                               "Mostrar el banner de usuario",
			"Your Git name and email at the bottom of the workspace sidebar": "Tu nombre y correo de Git al pie de la barra lateral del espacio de trabajo",
			"Hide user banner":                                               "Ocultar el banner de usuario",
			"Hide user banner. Settings can show it again.":                  "Ocultar el banner de usuario. Puedes volver a mostrarlo en Ajustes.",
		},
		"fr": {
			"Show email in user banner":                                      "Afficher l’e-mail dans la bannière utilisateur",
			"Show your Git email under your name in the user banner":         "Affiche votre e-mail Git sous votre nom dans la bannière utilisateur",
			"Hide email in user banner":                                      "Masquer l’e-mail dans la bannière utilisateur",
			"Show user banner":                                               "Afficher la bannière utilisateur",
			"Your Git name and email at the bottom of the workspace sidebar": "Votre nom et votre e-mail Git au bas de la barre latérale de l’espace de travail",
			"Hide user banner":                                               "Masquer la bannière utilisateur",
			"Hide user banner. Settings can show it again.":                  "Masquer la bannière utilisateur. Les réglages permettent de la réafficher.",
		},
	}
}

func addUserBannerWords(all catalogSet) {
	for language, additions := range userBannerTranslations() {
		catalog := all[language]
		for english, translated := range additions {
			catalog[english] = translated
		}
	}
}

func init() { register(addUserBannerWords) }
