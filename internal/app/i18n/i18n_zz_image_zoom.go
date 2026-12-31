package i18n

// Zooming an image in the editor and beside a diff.
func addImageZoomWords(all catalogSet) {
	addMissing(all, map[string][6]string{
		"Fit image":            {"适应窗格", "符合窗格", "全体を表示", "Ajustar imagen", "Ajuster l’image", "이미지 맞춤"},
		"Show the whole image": {"显示整张图片", "顯示整張圖片", "画像全体を表示します", "Mostrar la imagen completa", "Afficher l’image entière", "이미지 전체 보기"},
	})
}

func init() { register(addImageZoomWords) }
