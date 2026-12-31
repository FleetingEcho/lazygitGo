package i18n

// What agents and AI chats may look up in the Workbench. Each row is Simplified
// Chinese, Traditional Chinese, Japanese, Korean, Spanish, French.
func addAgentWorkbenchWords(all catalogSet) {
	words := map[string][6]string{
		"Let agents and AI chats search the Workbench": {"允许 agent 和 AI 对话查询工作台", "允許 agent 和 AI 對話查詢工作台", "エージェントと AI チャットにワークベンチの検索を許可", "에이전트와 AI 채팅이 워크벤치를 검색하도록 허용", "Permitir que los agentes y los chats de IA busquen en la mesa de trabajo", "Laisser les agents et les discussions IA chercher dans l’atelier"},
		"Names, folders and branches of all repositories there, how many files are uncommitted, and the subjects and authors of commits, but no code. The model they use gets this.": {
			"能看到其中所有仓库的名称、文件夹、分支、未提交的文件数，以及提交的标题和作者，不含代码。这些内容会发给它们使用的模型。",
			"能看到其中所有儲存庫的名稱、資料夾、分支、未提交的檔案數，以及提交的標題和作者，不含程式碼。這些內容會傳給它們使用的模型。",
			"そこにあるすべてのリポジトリの名前、フォルダー、ブランチ、未コミットのファイル数、コミットの件名と作者が対象で、コードは含みません。これらは使用中のモデルに送られます。",
			"그곳에 있는 모든 저장소의 이름, 폴더, 브랜치, 커밋하지 않은 파일 수, 커밋 제목과 작성자가 포함되며 코드는 제외됩니다. 이 내용은 사용하는 모델로 전송됩니다.",
			"Nombres, carpetas y ramas de todos sus repositorios, cuántos archivos hay sin confirmar, y los títulos y autores de los commits, pero no el código. El modelo que usen recibe estos datos.",
			"Noms, dossiers et branches de tous ses dépôts, nombre de fichiers non validés, titres et auteurs des commits, mais pas le code. Le modèle utilisé reçoit ces données."},
		"All your repositories": {"所有仓库", "所有儲存庫", "すべてのリポジトリ", "모든 저장소", "Todos tus repositorios", "Tous vos dépôts"},
		"Finds which repository has a branch, and your latest commits":           {"查某个分支在哪个仓库，以及你最近的提交", "查某個分支在哪個儲存庫，以及您最近的提交", "ブランチのあるリポジトリや、最近のコミットを探します", "브랜치가 있는 저장소와 최근 커밋을 찾습니다", "Encuentra qué repositorio tiene una rama y tus últimos commits", "Trouve le dépôt qui contient une branche et vos derniers commits"},
		"Which repository did I last commit in?":                                 {"我最近的提交在哪个仓库？", "我最近的提交在哪個儲存庫？", "最後にコミットしたのはどのリポジトリ？", "마지막으로 커밋한 저장소가 어디야?", "¿En qué repositorio hice mi último commit?", "Dans quel dépôt ai-je fait mon dernier commit ?"},
		"Search the branches and worktrees of all repositories in the Workbench": {"搜索工作台里所有仓库的分支和工作树", "搜尋工作台裡所有儲存庫的分支和工作樹", "ワークベンチの全リポジトリのブランチとワークツリーを検索", "워크벤치의 모든 저장소에서 브랜치와 워크트리 검색", "Buscar en las ramas y worktrees de todos los repositorios de la mesa de trabajo", "Rechercher dans les branches et worktrees de tous les dépôts de l’atelier"},
		"List your latest commits in all repositories in the Workbench":          {"列出你在工作台所有仓库里的最近提交", "列出您在工作台所有儲存庫裡的最近提交", "ワークベンチの全リポジトリから最近のコミットを一覧にする", "워크벤치의 모든 저장소에서 최근 커밋 나열", "Listar tus últimos commits en todos los repositorios de la mesa de trabajo", "Lister vos derniers commits dans tous les dépôts de l’atelier"},
		"Open the Workbench with what was searched for":                          {"打开工作台，并带上搜索条件", "打開工作台，並帶上搜尋條件", "検索条件を付けてワークベンチを開く", "검색 조건으로 워크벤치 열기", "Abrir la mesa de trabajo con lo que se buscó", "Ouvrir l’atelier avec la recherche faite"},
		"Searched the Workbench":                                                 {"查询工作台", "查詢工作台", "ワークベンチを検索", "워크벤치 검색", "Buscó en la mesa de trabajo", "Recherche dans l’atelier"},
		"Looked through recent commits":                                          {"查看最近的提交", "查看最近的提交", "最近のコミットを確認", "최근 커밋 확인", "Revisó los commits recientes", "Commits récents parcourus"},
	}
	for i, language := range [...]string{"zh-Hans", "zh-Hant", "ja", "ko", "es", "fr"} {
		for english, translated := range words {
			all[language][english] = translated[i]
		}
	}
}

func init() { register(addAgentWorkbenchWords) }
