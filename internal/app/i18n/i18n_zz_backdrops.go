package i18n

// The names of the newer background effects.
func addBackdropsWords(all catalogSet) {
	addMissing(all, map[string][6]string{
		"Sky lanterns":     {"孔明灯", "天燈", "天灯", "Farolillos voladores", "Lanternes célestes", "풍등"},
		"Ink landscape":    {"水墨山水", "水墨山水", "水墨山水", "Paisaje a la tinta", "Paysage à l’encre", "수묵산수"},
		"Medieval country": {"中世纪领地", "中世紀領地", "中世の領地", "Comarca medieval", "Contrée médiévale", "중세 영지"},
		"Beach":            {"沙滩海浪", "沙灘海浪", "砂浜の波", "Playa", "Plage", "해변"},
		"View of the sea":  {"看海的视角", "看海的視角", "海の眺め方", "Vista del mar", "Vue sur la mer", "바다를 보는 시점"},
		"Where you stand on the beach, and which way you look": {"站在沙滩的什么位置，朝哪个方向看", "站在沙灘的什麼位置，朝哪個方向看", "砂浜のどこに立ち、どちらを向くか",
			"Dónde estás en la playa y hacia dónde miras", "Où vous vous tenez sur la plage, et où vous regardez", "해변의 어디에 서서 어느 쪽을 바라볼지"},
		"View angle": {"视角角度", "視角角度", "見る角度", "Ángulo de la vista", "Angle de vue", "시선 각도"},
		"How far you look to the left or right of straight out to sea": {"以正对大海为 0°，向左或向右转多少度", "以正對大海為 0°，向左或向右轉多少度", "海の正面を 0° として、左右にどれだけ向くか",
			"Cuánto miras a la izquierda o a la derecha respecto a mirar de frente al mar", "De combien vous regardez à gauche ou à droite par rapport au large", "바다 정면을 0°로 하여 왼쪽이나 오른쪽으로 얼마나 돌려 볼지"},
		"Along the shore": {"斜看海岸", "斜看海岸", "海岸沿い", "A lo largo de la orilla", "Le long du rivage", "해안을 따라"},
		"Facing the sea":  {"正对大海", "正對大海", "海に向かって", "Frente al mar", "Face à la mer", "바다 정면"},
		"From higher up":  {"高处俯看", "高處俯看", "高い所から", "Desde más arriba", "D’un peu plus haut", "높은 곳에서"},
		"Wave size":       {"浪的大小", "浪的大小", "波の大きさ", "Tamaño de las olas", "Taille des vagues", "파도 크기"},
		"How high the waves are. Larger ones break farther out and run farther up the sand.": {"浪有多高。浪越大，碎得越远，冲上沙滩也越远。", "浪有多高。浪越大，碎得越遠，沖上沙灘也越遠。", "波の高さ。大きい波ほど沖で崩れ、砂浜の奥まで上がります。",
			"La altura de las olas. Las más grandes rompen más lejos y suben más por la arena.", "La hauteur des vagues. Les plus grandes se brisent plus loin et montent plus haut sur le sable.", "파도의 높이입니다. 클수록 더 먼 곳에서 부서지고 모래 위로 더 멀리 올라옵니다."},
		"Boats on the water": {"江上船只数量", "江上船隻數量", "水上の船の数", "Barcas en el agua", "Barques sur l’eau", "물 위의 배 수"},
		"How many there are, 0 for none; from two on, one is a ferry": {"一共有几条船，0 为没有；两条以上时，其中一条是载客的渡船", "一共有幾條船，0 為沒有；兩條以上時，其中一條是載客的渡船", "船の総数で、0 ならなし。2 隻以上なら 1 隻は渡し船です",
			"Cuántas hay en total, 0 para ninguna; a partir de dos, una es un transbordador", "Combien il y en a en tout, 0 pour aucune ; à partir de deux, l’une est un bac", "전체 배의 수이며, 0이면 없습니다. 두 척부터 한 척은 나룻배입니다"},
	})
}

func init() { register(addBackdropsWords) }
