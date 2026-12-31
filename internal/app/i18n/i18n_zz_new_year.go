package i18n

// The wish for the new year.
func addNewYearWords(all catalogSet) {
	addMissing(all, map[string][6]string{
		"Happy New Year!":               {"新年快乐！", "新年快樂！", "あけましておめでとうございます", "¡Feliz Año Nuevo!", "Bonne année !", "새해 복 많이 받으세요!"},
		"May creating always be a joy.": {"愿创造始终是一件快乐的事。", "願創造始終是一件快樂的事。", "つくることが、いつまでも喜びでありますように。", "Que crear sea siempre una alegría.", "Que créer reste toujours une joie.", "만드는 일이 언제나 즐거움이기를 바랍니다."},
		"Ten seconds of fireworks to welcome 2027. If you missed them, or would like to see them again, they are here.": {"迎接 2027 的十秒烟花。错过了，或者想再看一次，都可以从这里播放。", "迎接 2027 的十秒煙火。錯過了，或者想再看一次，都可以從這裡播放。", "2027 年を迎える 10 秒間の花火です。見逃した方も、もう一度見たい方も、ここからどうぞ。", "Diez segundos de fuegos artificiales para recibir 2027. Si te los perdiste o quieres verlos otra vez, están aquí.", "Dix secondes de feu d’artifice pour accueillir 2027. Si vous l’avez manqué ou souhaitez le revoir, il est ici.", "2027년을 맞이하는 10초간의 불꽃놀이입니다. 놓쳤거나 다시 보고 싶다면 여기에서 볼 수 있습니다."},
		"Skip (%d)":          {"跳过（%d）", "略過（%d）", "スキップ（%d）", "Omitir (%d)", "Passer (%d)", "건너뛰기 (%d)"},
		"Keep the fireworks": {"留下烟花", "留下煙火", "花火を背景に残す", "Conservar los fuegos artificiales", "Garder le feu d’artifice", "불꽃놀이를 배경으로 유지"},
		"Fireworks are now your background effect":         {"烟花已设为背景特效", "煙火已設為背景特效", "花火を背景エフェクトに設定しました", "Los fuegos artificiales son ahora tu efecto de fondo", "Le feu d’artifice est maintenant votre effet d’arrière-plan", "불꽃놀이를 배경 효과로 설정했습니다"},
		"You can change it in Settings, under Appearance.": {"可以在“设置 → 外观”里更改。", "可以在「設定 → 外觀」裡變更。", "「設定」の「外観」で変更できます。", "Puedes cambiarlo en Ajustes, en Apariencia.", "Vous pouvez le changer dans les réglages, sous Apparence.", "설정의 모양에서 바꿀 수 있습니다."},
	})
}

func init() { register(addNewYearWords) }
