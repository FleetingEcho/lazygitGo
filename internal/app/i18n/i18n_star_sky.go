package i18n

func init() {
	for language, texts := range starSkyTranslations {
		for key, text := range texts {
			Translations[language][key] = text
		}
	}
}

var starSkyTranslations = map[string]map[string]string{
	"zh-Hans": {
		"Star speed":                           "星星速度",
		"How fast the stars drift and twinkle": "星星漂移和闪烁的快慢",
		"Starry sky":                           "星空",
		"Twinkling, drifting stars behind the window": "窗口背景中闪烁、漂移的星星",
		"Show stars": "显示星星",
		"In any theme; they rest when the system asks for less motion": "任何主题都可用；系统要求减少动态效果时静止",
	},
	"zh-Hant": {
		"Star speed":                           "星星速度",
		"How fast the stars drift and twinkle": "星星飄移和閃爍的快慢",
		"Starry sky":                           "星空",
		"Twinkling, drifting stars behind the window": "視窗背景中閃爍、飄移的星星",
		"Show stars": "顯示星星",
		"In any theme; they rest when the system asks for less motion": "任何主題都可用；系統要求減少動態效果時靜止",
	},
	"ja": {
		"Star speed":                           "星の速さ",
		"How fast the stars drift and twinkle": "星が流れ、瞬く速さ",
		"Starry sky":                           "星空",
		"Twinkling, drifting stars behind the window": "ウィンドウの背景で瞬きながら流れる星",
		"Show stars": "星を表示",
		"In any theme; they rest when the system asks for less motion": "どのテーマでも使えます。視差効果を減らす設定では静止します",
	},
	"ko": {
		"Star speed":                           "별 속도",
		"How fast the stars drift and twinkle": "별이 흐르고 반짝이는 속도",
		"Starry sky":                           "별이 빛나는 하늘",
		"Twinkling, drifting stars behind the window": "창 배경에서 반짝이며 흘러가는 별",
		"Show stars": "별 표시",
		"In any theme; they rest when the system asks for less motion": "모든 테마에서 사용할 수 있으며, 시스템이 동작 줄이기를 요청하면 멈춥니다",
	},
	"es": {
		"Star speed":                           "Velocidad de las estrellas",
		"How fast the stars drift and twinkle": "Lo rápido que se desplazan y parpadean",
		"Starry sky":                           "Cielo estrellado",
		"Twinkling, drifting stars behind the window": "Estrellas que parpadean y se desplazan tras la ventana",
		"Show stars": "Mostrar estrellas",
		"In any theme; they rest when the system asks for less motion": "En cualquier tema; quietas si el sistema pide reducir el movimiento",
	},
	"fr": {
		"Star speed":                           "Vitesse des étoiles",
		"How fast the stars drift and twinkle": "Vitesse de dérive et de scintillement",
		"Starry sky":                           "Ciel étoilé",
		"Twinkling, drifting stars behind the window": "Des étoiles scintillantes qui dérivent derrière la fenêtre",
		"Show stars": "Afficher les étoiles",
		"In any theme; they rest when the system asks for less motion": "Avec tout thème ; immobiles si le système demande moins d'animations",
	},
}
