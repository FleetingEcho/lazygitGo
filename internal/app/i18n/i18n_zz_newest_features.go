package i18n

// The words of the newest entries of What's new.
func addNewestFeaturesWords(all catalogSet) {
	addMissing(all, map[string][6]string{
		"Flit, our own code search engine, is faster": {
			"更快的自研 Flit 代码索引引擎",
			"更快的自研 Flit 程式碼索引引擎",
			"さらに速い独自開発のコード検索エンジン Flit",
			"Flit, nuestro propio motor de búsqueda de código, más rápido",
			"Flit, notre propre moteur de recherche de code, plus rapide",
			"더 빨라진 자체 개발 코드 검색 엔진 Flit",
		},
		"Chinese text and common words turn up in a fraction of a second, even in the Linux kernel. UTF-16 and GBK files too.": {
			"在 Linux 内核这么大的仓库里，搜中文和常见词也不到一秒。UTF-16 和 GBK 文件也能搜到。",
			"在 Linux 核心這麼大的儲存庫裡，搜尋中文和常見詞也不到一秒。UTF-16 和 GBK 檔案也能搜到。",
			"Linux カーネルほど大きなリポジトリでも、中国語やよく使う語を 1 秒未満で検索します。UTF-16 と GBK のファイルにも対応。",
			"El texto en chino y las palabras comunes aparecen en menos de un segundo, incluso en el kernel de Linux. También en archivos UTF-16 y GBK.",
			"Le chinois et les mots courants se trouvent en moins d’une seconde, même dans le noyau Linux. Fichiers UTF-16 et GBK compris.",
			"Linux 커널만큼 큰 저장소에서도 중국어와 흔한 단어를 1초 안에 찾습니다. UTF-16과 GBK 파일도 검색합니다.",
		},
		"Every pull request in one place": {
			"所有拉取请求集中查看",
			"所有拉取請求集中檢視",
			"すべてのプルリクエストを一か所に",
			"Todas las pull requests en un solo lugar",
			"Toutes les pull requests au même endroit",
			"모든 풀 리퀘스트를 한곳에서",
		},
		"Requests waiting for your review, yours and those assigned to you, from every repository in one list.": {
			"等你审查的、你创建的、分配给你的请求，所有仓库汇总在一处。",
			"等你審查的、你建立的、指派給你的請求，所有儲存庫彙整在一處。",
			"レビュー待ち、自分が作成、自分に割り当てられたリクエストを、全リポジトリからまとめて表示します。",
			"Las que esperan tu revisión, las tuyas y las asignadas a ti, de todos los repositorios en una lista.",
			"Celles qui attendent votre revue, les vôtres et celles qui vous sont assignées, de tous les dépôts en une liste.",
			"리뷰를 기다리는 요청, 내 요청, 할당된 요청을 모든 저장소에서 한 목록으로 봅니다.",
		},
		"Pull requests in their own folder": {
			"拉取请求单独开一个文件夹",
			"拉取請求單獨開一個資料夾",
			"プルリクエストを専用フォルダーで",
			"Pull requests en su propia carpeta",
			"Les pull requests dans leur propre dossier",
			"풀 리퀘스트를 별도 폴더에서",
		},
		"Open a request's code in a new worktree with one click. Your work stays as it is.": {
			"一键把请求的代码放进新工作树，手头的工作不受影响。",
			"一鍵把請求的程式碼放進新工作樹，手邊的工作不受影響。",
			"リクエストのコードをワンクリックで新しいワークツリーに開きます。作業中の内容はそのままです。",
			"Abre el código de una solicitud en un nuevo worktree con un clic. Tu trabajo no cambia.",
			"Ouvrez le code d’une demande dans un nouveau worktree en un clic. Votre travail reste intact.",
			"클릭 한 번으로 요청의 코드를 새 워크트리에서 엽니다. 하던 작업은 그대로입니다.",
		},
		"Drag branches to merge or rebase": {
			"拖动分支来合并或变基",
			"拖曳分支來合併或變基",
			"ブランチをドラッグしてマージ・リベース",
			"Arrastra ramas para fusionar o hacer rebase",
			"Glissez des branches pour fusionner ou rebaser",
			"브랜치를 끌어 병합하거나 리베이스",
		},
		"In the Graph, drag a branch's row onto another branch's row, then confirm the merge or rebase.": {
			"在提交图里把一个分支所在的行拖到另一个分支的行上，确认后合并或变基。",
			"在提交圖裡把一個分支所在的列拖到另一個分支的列上，確認後合併或變基。",
			"グラフでブランチの行を別のブランチの行へドラッグし、確認してマージまたはリベースします。",
			"En el grafo, arrastra la fila de una rama a la de otra y confirma la fusión o el rebase.",
			"Dans le graphe, glissez la ligne d’une branche sur celle d’une autre, puis confirmez la fusion ou le rebase.",
			"그래프에서 브랜치 행을 다른 브랜치 행으로 끌어다 놓고 병합이나 리베이스를 확인하세요.",
		},
		"Find squash-merged branches": {
			"找出已压缩合并的分支",
			"找出已壓縮合併的分支",
			"スカッシュマージ済みブランチを見つける",
			"Encuentra ramas fusionadas con squash",
			"Repérer les branches fusionnées par squash",
			"스쿼시 병합된 브랜치 찾기",
		},
		"Branches whose changes are already in the default branch are marked, and can be deleted together.": {
			"修改已进入默认分支的分支会被标出，可以一次删除。",
			"修改已進入預設分支的分支會被標出，可以一次刪除。",
			"変更がデフォルトブランチに入ったブランチに印が付き、まとめて削除できます。",
			"Se marcan las ramas cuyos cambios ya están en la rama predeterminada y se pueden eliminar juntas.",
			"Les branches dont les modifications sont déjà dans la branche par défaut sont signalées et peuvent être supprimées ensemble.",
			"변경 사항이 이미 기본 브랜치에 있는 브랜치를 표시하고 한꺼번에 삭제할 수 있습니다.",
		},
	})
}

func init() { register(addNewestFeaturesWords) }
