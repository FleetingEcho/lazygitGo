package i18n

// The names of the newer background effects.
func init() {
	addMissing(map[string][6]string{
		"Sky lanterns":  {"孔明灯", "天燈", "天灯", "Farolillos voladores", "Lanternes célestes", "풍등"},
		"Ink landscape": {"水墨山水", "水墨山水", "水墨山水", "Paisaje a la tinta", "Paysage à l’encre", "수묵산수"},
		"Fishing boats": {"渔船数量", "漁船數量", "漁船の数", "Barcas de pesca", "Barques de pêche", "고깃배 수"},
		"How many go out to fish at night": {"夜里有几条渔船出来钓鱼", "夜裡有幾條漁船出來釣魚", "夜に釣りに出る船の数",
			"Cuántas salen a pescar de noche", "Combien sortent pêcher la nuit", "밤에 낚시하러 나오는 배의 수"},
	})
}
