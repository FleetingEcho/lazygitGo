package i18n

// Column titles and status labels of the Workbench table. An entry another
// catalog already holds is left as it is.
var workbenchTableTranslations = map[string]map[string]string{
	"zh-Hans": {
		"Workbench list": "工作台列表", "Workbench details": "工作台详情", "Workbench diff": "工作台差异", "Workbench header": "工作台顶栏",
		"Type": "类型", "Status": "状态", "Changed": "有更改", "Behind": "落后", "Ahead": "领先",
		"Branch only": "仅分支", "Unknown": "未知", "Error": "错误", "Worktrees": "工作树",
		"Last commit": "最近提交", "Name": "名称", "Branch": "分支", "Changes": "更改", "Missing": "缺失",
		"Clean": "无更改", "Stale": "已失效", "Branches": "分支", "No worktree": "无工作树",
		"Main checkout": "主检出", "Linked worktree": "链接的工作树", "Conflicts": "冲突",
		"Sort by this column": "按此列排序", "Upstream": "上游",
		"Select multiple repositories": "选择多个仓库", "Show or hide repository checkboxes": "显示或隐藏仓库复选框", "Select repository": "选择仓库", "Remove from Workbench": "从工作台移除", "Remove repositories": "移除仓库", "Remove %d repositories from Workbench?": "要从工作台移除 %d 个仓库吗？", "The repositories and their files will remain on disk.": "这些仓库及其文件会保留在磁盘上。", "Select all": "全选", "Clear selection": "清除选择", "Searching for repositories… %d folders read, %d found": "正在搜索仓库… 已读取 %d 个文件夹，找到 %d 个",
		"No repositories yet": "还没有仓库", "No new repositories found": "没有找到新的仓库", "Choose a folder, then scan it.": "选择文件夹后开始扫描。",
	},
	"zh-Hant": {
		"Workbench list": "工作台列表", "Workbench details": "工作台詳情", "Workbench diff": "工作台差異", "Workbench header": "工作台頂列",
		"Type": "類型", "Status": "狀態", "Changed": "有變更", "Behind": "落後", "Ahead": "領先",
		"Branch only": "僅分支", "Unknown": "未知", "Error": "錯誤", "Worktrees": "工作樹",
		"Last commit": "最近提交", "Name": "名稱", "Branch": "分支", "Changes": "變更", "Missing": "遺失",
		"Clean": "無變更", "Stale": "已過期", "Branches": "分支", "No worktree": "無工作樹",
		"Main checkout": "主要檢出", "Linked worktree": "連結的工作樹", "Conflicts": "衝突",
		"Sort by this column": "依此欄排序", "Upstream": "上游",
		"Select multiple repositories": "選擇多個儲存庫", "Show or hide repository checkboxes": "顯示或隱藏儲存庫核取方塊", "Select repository": "選擇儲存庫", "Remove from Workbench": "從工作台移除", "Remove repositories": "移除儲存庫", "Remove %d repositories from Workbench?": "要從工作台移除 %d 個儲存庫嗎？", "The repositories and their files will remain on disk.": "這些儲存庫及其檔案會保留在磁碟上。", "Select all": "全選", "Clear selection": "清除選取", "Searching for repositories… %d folders read, %d found": "正在搜尋儲存庫… 已讀取 %d 個資料夾，找到 %d 個",
		"No repositories yet": "尚無儲存庫", "No new repositories found": "沒有找到新的儲存庫", "Choose a folder, then scan it.": "選擇資料夾後開始掃描。",
	},
	"ja": {
		"Workbench list": "ワークベンチの一覧", "Workbench details": "ワークベンチの詳細", "Workbench diff": "ワークベンチの差分", "Workbench header": "ワークベンチのヘッダー",
		"Type": "種類", "Status": "状態", "Changed": "変更あり", "Behind": "遅れ", "Ahead": "先行",
		"Branch only": "ブランチのみ", "Unknown": "不明", "Error": "エラー", "Worktrees": "ワークツリー",
		"Last commit": "最終コミット", "Name": "名前", "Branch": "ブランチ", "Changes": "変更", "Missing": "見つかりません",
		"Clean": "変更なし", "Stale": "古い", "Branches": "ブランチ", "No worktree": "ワークツリーなし",
		"Main checkout": "メインチェックアウト", "Linked worktree": "リンクされたワークツリー", "Conflicts": "競合",
		"Sort by this column": "この列で並べ替え", "Upstream": "アップストリーム",
		"Select multiple repositories": "複数のリポジトリを選択", "Show or hide repository checkboxes": "リポジトリのチェックボックスを表示または非表示", "Select repository": "リポジトリを選択", "Remove from Workbench": "ワークベンチから削除", "Remove repositories": "リポジトリを削除", "Remove %d repositories from Workbench?": "%d 個のリポジトリをワークベンチから削除しますか？", "The repositories and their files will remain on disk.": "リポジトリとそのファイルはディスクに残ります。", "Select all": "すべて選択", "Clear selection": "選択を解除", "Searching for repositories… %d folders read, %d found": "リポジトリを検索中… %d フォルダーを読み取り、%d 件見つかりました",
		"No repositories yet": "リポジトリはまだありません", "No new repositories found": "新しいリポジトリは見つかりませんでした", "Choose a folder, then scan it.": "フォルダーを選んでスキャンします。",
	},
	"ko": {
		"Workbench list": "워크벤치 목록", "Workbench details": "워크벤치 상세", "Workbench diff": "워크벤치 차이", "Workbench header": "워크벤치 헤더",
		"Type": "유형", "Status": "상태", "Changed": "변경됨", "Behind": "뒤처짐", "Ahead": "앞섬",
		"Branch only": "브랜치만", "Unknown": "알 수 없음", "Error": "오류", "Worktrees": "워크트리",
		"Last commit": "마지막 커밋", "Name": "이름", "Branch": "브랜치", "Changes": "변경 사항", "Missing": "없음",
		"Clean": "변경 없음", "Stale": "오래됨", "Branches": "브랜치", "No worktree": "워크트리 없음",
		"Main checkout": "메인 체크아웃", "Linked worktree": "연결된 워크트리", "Conflicts": "충돌",
		"Sort by this column": "이 열로 정렬", "Upstream": "업스트림",
		"Select multiple repositories": "여러 저장소 선택", "Show or hide repository checkboxes": "저장소 체크박스 표시 또는 숨기기", "Select repository": "저장소 선택", "Remove from Workbench": "워크벤치에서 제거", "Remove repositories": "저장소 제거", "Remove %d repositories from Workbench?": "워크벤치에서 저장소 %d개를 제거할까요?", "The repositories and their files will remain on disk.": "저장소와 파일은 디스크에 그대로 남습니다.", "Select all": "모두 선택", "Clear selection": "선택 해제", "Searching for repositories… %d folders read, %d found": "저장소 검색 중… 폴더 %d개 읽음, %d개 찾음",
		"No repositories yet": "아직 저장소가 없습니다", "No new repositories found": "새 저장소를 찾지 못했습니다", "Choose a folder, then scan it.": "폴더를 선택한 뒤 스캔하세요.",
	},
	"es": {
		"Workbench list": "Lista del Workbench", "Workbench details": "Detalles del Workbench", "Workbench diff": "Diff del Workbench", "Workbench header": "Encabezado del Workbench",
		"Type": "Tipo", "Status": "Estado", "Changed": "Modificado", "Behind": "Atrasado", "Ahead": "Adelantado",
		"Branch only": "Solo rama", "Unknown": "Desconocido", "Error": "Error", "Worktrees": "Worktrees",
		"Last commit": "Último commit", "Name": "Nombre", "Branch": "Rama", "Changes": "Cambios", "Missing": "No encontrado",
		"Clean": "Limpio", "Stale": "Obsoleto", "Branches": "Ramas", "No worktree": "Sin worktree",
		"Main checkout": "Checkout principal", "Linked worktree": "Worktree vinculado", "Conflicts": "Conflictos",
		"Sort by this column": "Ordenar por esta columna", "Upstream": "Upstream",
		"Select multiple repositories": "Seleccionar varios repositorios", "Show or hide repository checkboxes": "Mostrar u ocultar las casillas de los repositorios", "Select repository": "Seleccionar repositorio", "Remove from Workbench": "Quitar del Workbench", "Remove repositories": "Quitar repositorios", "Remove %d repositories from Workbench?": "¿Quitar %d repositorios del Workbench?", "The repositories and their files will remain on disk.": "Los repositorios y sus archivos seguirán en el disco.", "Select all": "Seleccionar todo", "Clear selection": "Borrar selección", "Searching for repositories… %d folders read, %d found": "Buscando repositorios… %d carpetas leídas, %d encontrados",
		"No repositories yet": "Aún no hay repositorios", "No new repositories found": "No se encontraron repositorios nuevos", "Choose a folder, then scan it.": "Elige una carpeta y luego escanéala.",
	},
	"fr": {
		"Workbench list": "Liste du Workbench", "Workbench details": "Détails du Workbench", "Workbench diff": "Diff du Workbench", "Workbench header": "En-tête du Workbench",
		"Type": "Type", "Status": "Statut", "Changed": "Modifié", "Behind": "En retard", "Ahead": "En avance",
		"Branch only": "Branche seule", "Unknown": "Inconnu", "Error": "Erreur", "Worktrees": "Worktrees",
		"Last commit": "Dernier commit", "Name": "Nom", "Branch": "Branche", "Changes": "Modifications", "Missing": "Introuvable",
		"Clean": "Propre", "Stale": "Périmé", "Branches": "Branches", "No worktree": "Aucun worktree",
		"Main checkout": "Checkout principal", "Linked worktree": "Worktree lié", "Conflicts": "Conflits",
		"Sort by this column": "Trier par cette colonne", "Upstream": "Upstream",
		"Select multiple repositories": "Sélectionner plusieurs dépôts", "Show or hide repository checkboxes": "Afficher ou masquer les cases des dépôts", "Select repository": "Sélectionner le dépôt", "Remove from Workbench": "Retirer du Workbench", "Remove repositories": "Retirer des dépôts", "Remove %d repositories from Workbench?": "Retirer %d dépôts du Workbench ?", "The repositories and their files will remain on disk.": "Les dépôts et leurs fichiers resteront sur le disque.", "Select all": "Tout sélectionner", "Clear selection": "Effacer la sélection", "Searching for repositories… %d folders read, %d found": "Recherche de dépôts… %d dossiers lus, %d trouvés",
		"No repositories yet": "Aucun dépôt pour l'instant", "No new repositories found": "Aucun nouveau dépôt trouvé", "Choose a folder, then scan it.": "Choisissez un dossier, puis lancez l'analyse.",
	},
}

func init() {
	for language, entries := range workbenchTableTranslations {
		for english, translated := range entries {
			if _, ok := Translations[language][english]; !ok {
				Translations[language][english] = translated
			}
		}
	}
}
