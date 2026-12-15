package i18n

// Temporary files of the Editor and its language mode picker.
var scratchFileTranslations = map[string]map[string]string{
	"zh-Hans": {
		"Save As":              "另存为",
		"New untitled file":    "新建无标题文件",
		"Empty tab bar":        "空白标签栏",
		"Empty editor":         "空白编辑器",
		"Select Language Mode": "选择语言模式",
		"Search languages":     "搜索语言",
		"Auto Detect":          "自动检测",
		"Plain Text":           "纯文本",
	},
	"zh-Hant": {
		"Save As":              "另存新檔",
		"New untitled file":    "新增未命名檔案",
		"Empty tab bar":        "空白分頁列",
		"Empty editor":         "空白編輯器",
		"Select Language Mode": "選擇語言模式",
		"Search languages":     "搜尋語言",
		"Auto Detect":          "自動偵測",
		"Plain Text":           "純文字",
	},
	"ja": {
		"Save As":              "名前を付けて保存",
		"New untitled file":    "無題のファイルを新規作成",
		"Empty tab bar":        "タブバーの空き領域",
		"Empty editor":         "空のエディター",
		"Select Language Mode": "言語モードの選択",
		"Search languages":     "言語を検索",
		"Auto Detect":          "自動検出",
		"Plain Text":           "プレーンテキスト",
	},
	"es": {
		"Save As":              "Guardar como",
		"New untitled file":    "Nuevo archivo sin título",
		"Empty tab bar":        "Barra de pestañas vacía",
		"Empty editor":         "Editor vacío",
		"Select Language Mode": "Seleccionar modo de lenguaje",
		"Search languages":     "Buscar lenguajes",
		"Auto Detect":          "Detección automática",
		"Plain Text":           "Texto sin formato",
	},
	"fr": {
		"Save As":              "Enregistrer sous",
		"New untitled file":    "Nouveau fichier sans titre",
		"Empty tab bar":        "Zone libre des onglets",
		"Empty editor":         "Éditeur vide",
		"Select Language Mode": "Sélectionner le mode de langage",
		"Search languages":     "Rechercher un langage",
		"Auto Detect":          "Détection automatique",
		"Plain Text":           "Texte brut",
	},
	"ko": {
		"Save As":              "다른 이름으로 저장",
		"New untitled file":    "제목 없는 새 파일",
		"Empty tab bar":        "빈 탭 표시줄",
		"Empty editor":         "빈 편집기",
		"Select Language Mode": "언어 모드 선택",
		"Search languages":     "언어 검색",
		"Auto Detect":          "자동 감지",
		"Plain Text":           "일반 텍스트",
	},
}

func init() {
	for language, table := range map[string]map[string]string{
		"zh-Hans": ZhHans, "zh-Hant": zhHant, "ja": japanese, "es": spanish, "fr": french, "ko": korean,
	} {
		for key, value := range scratchFileTranslations[language] {
			if _, ok := table[key]; !ok {
				table[key] = value
			}
		}
	}
}
