package i18n

var memoryGraphicsTranslations = map[string]map[string]string{
	"zh-Hans": {
		"Status bar refresh": "状态栏刷新",
		"Follow activity":    "跟随操作",
		"Live":               "实时",
		"Updates whenever a figure changes. This keeps the window drawing, so the graphics driver holds its memory.": "数值一变就更新。窗口会持续绘制，显卡驱动因此一直占着内存。",
		"Updates while the app is drawing anyway. When idle it shows the last figures.":                              "应用本来就在绘制时顺便更新；空闲时显示最近一次的数值。",
		"What the app holds right now. The Go heap is its own data; the rest is the window and the runtime.":         "应用当前占用的内存。Go 堆是应用自身的数据，其余为窗口和运行时。",
		"Everything else (window, runtime)":                                      "其他（窗口、运行时）",
		"The window's buffers, the runtime's tables and libraries the app uses.": "窗口缓冲区、运行时的表以及应用使用的库。",
		"Apple graphics driver (not counted)":                                    "Apple 显卡驱动（不计入）",
		"macOS holds this for any window that is drawing, about 100 MB however little changes, and frees it a few seconds after drawing stops. It is left out of the figures above and the status bar; Activity Monitor includes it.": "只要窗口在绘制，macOS 就会占用这部分内存：无论改动多小都约 100 MB，停止绘制几秒后释放。上面的数字和状态栏都不包含它；“活动监视器”会包含。",
	},
	"zh-Hant": {
		"Status bar refresh": "狀態列更新",
		"Follow activity":    "跟隨操作",
		"Live":               "即時",
		"Updates whenever a figure changes. This keeps the window drawing, so the graphics driver holds its memory.": "數值一變就更新。視窗會持續繪製，顯示卡驅動程式因此一直佔著記憶體。",
		"Updates while the app is drawing anyway. When idle it shows the last figures.":                              "應用程式本來就在繪製時順便更新；閒置時顯示最近一次的數值。",
		"What the app holds right now. The Go heap is its own data; the rest is the window and the runtime.":         "應用程式目前佔用的記憶體。Go 堆積是應用程式自身的資料，其餘為視窗與執行階段。",
		"Everything else (window, runtime)":                                      "其他（視窗、執行階段）",
		"The window's buffers, the runtime's tables and libraries the app uses.": "視窗緩衝區、執行階段的表格以及應用程式使用的函式庫。",
		"Apple graphics driver (not counted)":                                    "Apple 顯示卡驅動程式（不計入）",
		"macOS holds this for any window that is drawing, about 100 MB however little changes, and frees it a few seconds after drawing stops. It is left out of the figures above and the status bar; Activity Monitor includes it.": "只要視窗在繪製，macOS 就會佔用這部分記憶體：無論變動多小都約 100 MB，停止繪製幾秒後釋放。上面的數字和狀態列都不包含它；「活動監視器」會包含。",
	},
	"ja": {
		"Status bar refresh": "ステータスバーの更新",
		"Follow activity":    "操作に合わせる",
		"Live":               "リアルタイム",
		"Updates whenever a figure changes. This keeps the window drawing, so the graphics driver holds its memory.": "数値が変わるたびに更新します。ウインドウが描画し続けるため、グラフィックスドライバがメモリを保持します。",
		"Updates while the app is drawing anyway. When idle it shows the last figures.":                              "アプリが描画するついでに更新します。何もしていない間は最後の数値を表示します。",
		"What the app holds right now. The Go heap is its own data; the rest is the window and the runtime.":         "アプリが現在保持しているメモリです。Go ヒープはアプリ自身のデータで、残りはウインドウとランタイムです。",
		"Everything else (window, runtime)":                                      "その他（ウインドウ、ランタイム）",
		"The window's buffers, the runtime's tables and libraries the app uses.": "ウインドウのバッファ、ランタイムのテーブル、アプリが使うライブラリ。",
		"Apple graphics driver (not counted)":                                    "Apple グラフィックスドライバ（集計対象外）",
		"macOS holds this for any window that is drawing, about 100 MB however little changes, and frees it a few seconds after drawing stops. It is left out of the figures above and the status bar; Activity Monitor includes it.": "ウインドウが描画している間、macOS が保持するメモリです。変化がわずかでも約 100 MB で、描画が止まると数秒で解放されます。上の数値とステータスバーには含まれません。アクティビティモニタには含まれます。",
	},
	"es": {
		"Status bar refresh": "Actualización de la barra de estado",
		"Follow activity":    "Con la actividad",
		"Live":               "En vivo",
		"Updates whenever a figure changes. This keeps the window drawing, so the graphics driver holds its memory.": "Se actualiza cada vez que cambia una cifra. La ventana sigue dibujando y el controlador gráfico retiene su memoria.",
		"Updates while the app is drawing anyway. When idle it shows the last figures.":                              "Se actualiza cuando la aplicación ya está dibujando. En reposo muestra las últimas cifras.",
		"What the app holds right now. The Go heap is its own data; the rest is the window and the runtime.":         "Lo que la aplicación retiene ahora. El heap de Go son sus propios datos; el resto es la ventana y el runtime.",
		"Everything else (window, runtime)":                                      "Todo lo demás (ventana, runtime)",
		"The window's buffers, the runtime's tables and libraries the app uses.": "Los búferes de la ventana, las tablas del runtime y las bibliotecas que usa la aplicación.",
		"Apple graphics driver (not counted)":                                    "Controlador gráfico de Apple (no se cuenta)",
		"macOS holds this for any window that is drawing, about 100 MB however little changes, and frees it a few seconds after drawing stops. It is left out of the figures above and the status bar; Activity Monitor includes it.": "macOS retiene esta memoria mientras una ventana dibuja, unos 100 MB por poco que cambie, y la libera unos segundos después de que deje de dibujar. No se incluye en las cifras de arriba ni en la barra de estado; el Monitor de Actividad sí la incluye.",
	},
	"fr": {
		"Status bar refresh": "Actualisation de la barre d’état",
		"Follow activity":    "Selon l’activité",
		"Live":               "En direct",
		"Updates whenever a figure changes. This keeps the window drawing, so the graphics driver holds its memory.": "S’actualise dès qu’un chiffre change. La fenêtre continue de dessiner et le pilote graphique garde sa mémoire.",
		"Updates while the app is drawing anyway. When idle it shows the last figures.":                              "S’actualise quand l’application dessine déjà. Au repos, elle affiche les derniers chiffres.",
		"What the app holds right now. The Go heap is its own data; the rest is the window and the runtime.":         "Ce que l’application détient en ce moment. Le tas Go contient ses propres données ; le reste est la fenêtre et l’environnement d’exécution.",
		"Everything else (window, runtime)":                                      "Tout le reste (fenêtre, exécution)",
		"The window's buffers, the runtime's tables and libraries the app uses.": "Les tampons de la fenêtre, les tables de l’environnement d’exécution et les bibliothèques utilisées par l’application.",
		"Apple graphics driver (not counted)":                                    "Pilote graphique d’Apple (non compté)",
		"macOS holds this for any window that is drawing, about 100 MB however little changes, and frees it a few seconds after drawing stops. It is left out of the figures above and the status bar; Activity Monitor includes it.": "macOS détient cette mémoire tant qu’une fenêtre dessine, environ 100 Mo même pour un petit changement, et la libère quelques secondes après la fin du dessin. Elle est exclue des chiffres ci-dessus et de la barre d’état ; le Moniteur d’activité l’inclut.",
	},
	"ko": {
		"Status bar refresh": "상태 표시줄 새로 고침",
		"Follow activity":    "작업에 맞춰",
		"Live":               "실시간",
		"Updates whenever a figure changes. This keeps the window drawing, so the graphics driver holds its memory.": "수치가 바뀔 때마다 갱신합니다. 창이 계속 그려지므로 그래픽 드라이버가 메모리를 차지합니다.",
		"Updates while the app is drawing anyway. When idle it shows the last figures.":                              "앱이 화면을 그릴 때 함께 갱신합니다. 유휴 상태에서는 마지막 수치를 보여 줍니다.",
		"What the app holds right now. The Go heap is its own data; the rest is the window and the runtime.":         "앱이 지금 차지하는 메모리입니다. Go 힙은 앱 자체 데이터이고, 나머지는 창과 런타임입니다.",
		"Everything else (window, runtime)":                                      "그 외(창, 런타임)",
		"The window's buffers, the runtime's tables and libraries the app uses.": "창 버퍼, 런타임의 테이블, 앱이 사용하는 라이브러리.",
		"Apple graphics driver (not counted)":                                    "Apple 그래픽 드라이버(합산 제외)",
		"macOS holds this for any window that is drawing, about 100 MB however little changes, and frees it a few seconds after drawing stops. It is left out of the figures above and the status bar; Activity Monitor includes it.": "창이 화면을 그리는 동안 macOS가 차지하는 메모리입니다. 변화가 작아도 약 100MB이며, 그리기가 멈추면 몇 초 뒤 해제됩니다. 위 수치와 상태 표시줄에는 포함되지 않으며 활성 상태 보기에는 포함됩니다.",
	},
}

func init() {
	for language, additions := range memoryGraphicsTranslations {
		catalog := Translations[language]
		for english, translated := range additions {
			catalog[english] = translated
		}
	}
}
