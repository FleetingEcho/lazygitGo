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
		"View height": {"视角高度", "視角高度", "見る高さ", "Altura de la vista", "Hauteur de vue", "시선 높이"},
		"How high over the sand your eyes are. From higher up you stand farther back and look down more.": {"眼睛离沙滩有多高。越高，站得越靠后，也越往下看。", "眼睛離沙灘有多高。越高，站得越靠後，也越往下看。", "砂浜からの目の高さ。高いほど後ろに下がり、より見下ろします。",
			"A qué altura sobre la arena están tus ojos. Desde más arriba, estás más atrás y miras más hacia abajo.", "La hauteur de vos yeux au-dessus du sable. De plus haut, vous êtes plus en retrait et regardez davantage vers le bas.", "모래 위 눈높이입니다. 높을수록 더 뒤에 서서 더 아래를 내려다봅니다."},
		"Shells on the sand": {"贝壳数量", "貝殼數量", "砂浜の貝殻", "Conchas en la arena", "Coquillages sur le sable", "모래 위 조개껍데기"},
		"How many shells and starfish lie on the beach, 0% for none": {"沙滩上有多少贝壳和海星，0% 为没有", "沙灘上有多少貝殼和海星，0% 為沒有", "砂浜にある貝殻とヒトデの数。0% ならなし",
			"Cuántas conchas y estrellas de mar hay en la playa, 0 % para ninguna", "Combien de coquillages et d’étoiles de mer il y a sur la plage, 0 % pour aucun", "해변에 있는 조개껍데기와 불가사리의 수이며, 0%이면 없습니다"},
		"Animals on the beach": {"沙滩上的小动物", "沙灘上的小動物", "砂浜の生き物", "Animales en la playa", "Animaux sur la plage", "해변의 동물"},
		"Now and then a crab or a hermit crab walks by, and gulls pass over the sea": {"偶尔有螃蟹或寄居蟹走过，海面上有海鸥飞过", "偶爾有螃蟹或寄居蟹走過，海面上有海鷗飛過", "ときどきカニやヤドカリが歩き、海の上をカモメが飛びます",
			"De vez en cuando pasa un cangrejo o un cangrejo ermitaño, y vuelan gaviotas sobre el mar", "De temps en temps passe un crabe ou un bernard-l’ermite, et des mouettes survolent la mer", "가끔 게나 소라게가 지나가고, 바다 위로 갈매기가 날아갑니다"},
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
