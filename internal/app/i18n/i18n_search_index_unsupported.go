package i18n

// The code search index button where the index cannot be built (Windows).
var searchIndexUnsupportedTranslations = map[string]map[string]string{
	"zh-Hans": {
		"Code search index is not available":                                                                                   "代码搜索索引不可用",
		"Indexing is stopped, so search is unavailable. Click the index button to start it.":                                   "索引已停止，搜索不可用。点击索引按钮以开始。",
		"This repository is over the index size limit, so it cannot be searched. You can raise the limit in Settings → Cache.": "此仓库超过索引大小上限，无法搜索。可在“设置 → 缓存”中提高上限。",
		"Building the code search index. Your search will run as soon as it is ready.":                                         "正在建立代码搜索索引。就绪后会立即运行你的搜索。",
		"This repository is not indexed yet. Click the index button to build it; your search will then run.":                   "此仓库尚未建立索引。点击索引按钮建立，之后会运行你的搜索。",
		"Replace Preview":    "替换预览",
		"Code search engine": "代码搜索引擎",
		"Flit indexes each local repository in the background. Code search needs the index; it is built when you open the editor.": "Flit 会在后台为每个本地仓库建立索引。代码搜索依赖该索引；打开编辑器时会自动建立。",
		"Flit, the built-in full-text index for repository files":                                                                  "Flit，仓库文件的内置全文索引",
		"Flit is lazygitGo's own ultra-fast code index and search engine, built in-house.":                                         "Flit 是 lazygitGo 自研的超快代码索引与搜索引擎。",
		"Flit":                    "Flit",
		"Previous search indexes": "以前的搜索索引",
		"Search indexes left by an earlier version. This version builds its own indexes, so these are no longer used and can be deleted.": "早期版本留下的搜索索引。此版本会自行建立索引，这些已不再使用，可以删除。",
		"This platform cannot build the code search index yet, so search is unavailable.":                                                 "此平台暂时无法建立代码搜索索引，搜索不可用。",
	},
	"zh-Hant": {
		"Code search index is not available":                                                                                   "程式碼搜尋索引無法使用",
		"Indexing is stopped, so search is unavailable. Click the index button to start it.":                                   "索引已停止，搜尋無法使用。點擊索引按鈕以開始。",
		"This repository is over the index size limit, so it cannot be searched. You can raise the limit in Settings → Cache.": "此儲存庫超過索引大小上限，無法搜尋。可在「設定 → 快取」中提高上限。",
		"Building the code search index. Your search will run as soon as it is ready.":                                         "正在建立程式碼搜尋索引。就緒後會立即執行你的搜尋。",
		"This repository is not indexed yet. Click the index button to build it; your search will then run.":                   "此儲存庫尚未建立索引。點擊索引按鈕建立，之後會執行你的搜尋。",
		"Replace Preview":    "取代預覽",
		"Code search engine": "程式碼搜尋引擎",
		"Flit indexes each local repository in the background. Code search needs the index; it is built when you open the editor.": "Flit 會在背景為每個本機儲存庫建立索引。程式碼搜尋依賴該索引；開啟編輯器時會自動建立。",
		"Flit, the built-in full-text index for repository files":                                                                  "Flit，儲存庫檔案的內建全文索引",
		"Flit is lazygitGo's own ultra-fast code index and search engine, built in-house.":                                         "Flit 是 lazygitGo 自行開發的超快程式碼索引與搜尋引擎。",
		"Flit":                    "Flit",
		"Previous search indexes": "先前的搜尋索引",
		"Search indexes left by an earlier version. This version builds its own indexes, so these are no longer used and can be deleted.": "早期版本留下的搜尋索引。此版本會自行建立索引，這些已不再使用，可以刪除。",
		"This platform cannot build the code search index yet, so search is unavailable.":                                                 "此平台暫時無法建立程式碼搜尋索引，搜尋無法使用。",
	},
	"ja": {
		"Code search index is not available":                                                                                   "コード検索インデックスは利用できません",
		"Indexing is stopped, so search is unavailable. Click the index button to start it.":                                   "インデックス作成が停止中のため、検索は利用できません。インデックスボタンで開始してください。",
		"This repository is over the index size limit, so it cannot be searched. You can raise the limit in Settings → Cache.": "このリポジトリはインデックスのサイズ上限を超えているため検索できません。「設定 → キャッシュ」で上限を上げられます。",
		"Building the code search index. Your search will run as soon as it is ready.":                                         "コード検索インデックスを作成中です。完成したらすぐに検索を実行します。",
		"This repository is not indexed yet. Click the index button to build it; your search will then run.":                   "このリポジトリはまだインデックス未作成です。インデックスボタンで作成すると、検索が実行されます。",
		"Replace Preview":    "置換プレビュー",
		"Code search engine": "コード検索エンジン",
		"Flit indexes each local repository in the background. Code search needs the index; it is built when you open the editor.": "Flit はローカルの各リポジトリのインデックスをバックグラウンドで作成します。コード検索にはこのインデックスが必要で、エディターを開くと作成されます。",
		"Flit, the built-in full-text index for repository files":                                                                  "Flit、リポジトリのファイル用の組み込み全文インデックス",
		"Flit is lazygitGo's own ultra-fast code index and search engine, built in-house.":                                         "Flit は lazygitGo が自社開発した、超高速のコードインデックス兼検索エンジンです。",
		"Flit":                    "Flit",
		"Previous search indexes": "以前の検索インデックス",
		"Search indexes left by an earlier version. This version builds its own indexes, so these are no longer used and can be deleted.": "以前のバージョンが残した検索インデックスです。このバージョンは独自のインデックスを作成するため、これらはもう使われず、削除できます。",
		"This platform cannot build the code search index yet, so search is unavailable.":                                                 "このプラットフォームではまだコード検索インデックスを作成できないため、検索は利用できません。",
	},
	"es": {
		"Code search index is not available":                                                                                   "El índice de búsqueda de código no está disponible",
		"Indexing is stopped, so search is unavailable. Click the index button to start it.":                                   "La indexación está detenida, por lo que la búsqueda no está disponible. Haz clic en el botón de índice para iniciarla.",
		"This repository is over the index size limit, so it cannot be searched. You can raise the limit in Settings → Cache.": "Este repositorio supera el límite de tamaño del índice, por lo que no se puede buscar. Puedes subir el límite en Ajustes → Caché.",
		"Building the code search index. Your search will run as soon as it is ready.":                                         "Creando el índice de búsqueda de código. Tu búsqueda se ejecutará en cuanto esté listo.",
		"This repository is not indexed yet. Click the index button to build it; your search will then run.":                   "Este repositorio aún no está indexado. Haz clic en el botón de índice para crearlo y tu búsqueda se ejecutará.",
		"Replace Preview":    "Vista previa del reemplazo",
		"Code search engine": "Motor de búsqueda de código",
		"Flit indexes each local repository in the background. Code search needs the index; it is built when you open the editor.": "Flit indexa cada repositorio local en segundo plano. La búsqueda de código necesita el índice; se crea al abrir el editor.",
		"Flit, the built-in full-text index for repository files":                                                                  "Flit, el índice de texto completo integrado para los archivos del repositorio",
		"Flit is lazygitGo's own ultra-fast code index and search engine, built in-house.":                                         "Flit es el motor propio de índice y búsqueda de código ultrarrápido de lazygitGo, desarrollado internamente.",
		"Flit":                    "Flit",
		"Previous search indexes": "Índices de búsqueda anteriores",
		"Search indexes left by an earlier version. This version builds its own indexes, so these are no longer used and can be deleted.": "Índices de búsqueda que dejó una versión anterior. Esta versión crea los suyos, así que ya no se usan y se pueden borrar.",
		"This platform cannot build the code search index yet, so search is unavailable.":                                                 "Esta plataforma aún no puede crear el índice de búsqueda de código, así que la búsqueda no está disponible.",
	},
	"fr": {
		"Code search index is not available":                                                                                   "L'index de recherche de code n'est pas disponible",
		"Indexing is stopped, so search is unavailable. Click the index button to start it.":                                   "L'indexation est arrêtée, la recherche est donc indisponible. Cliquez sur le bouton d'index pour la démarrer.",
		"This repository is over the index size limit, so it cannot be searched. You can raise the limit in Settings → Cache.": "Ce dépôt dépasse la limite de taille de l'index et ne peut pas être recherché. Vous pouvez relever la limite dans Réglages → Cache.",
		"Building the code search index. Your search will run as soon as it is ready.":                                         "Création de l'index de recherche de code. Votre recherche s'exécutera dès qu'il sera prêt.",
		"This repository is not indexed yet. Click the index button to build it; your search will then run.":                   "Ce dépôt n'est pas encore indexé. Cliquez sur le bouton d'index pour le créer ; votre recherche s'exécutera ensuite.",
		"Replace Preview":    "Aperçu du remplacement",
		"Code search engine": "Moteur de recherche de code",
		"Flit indexes each local repository in the background. Code search needs the index; it is built when you open the editor.": "Flit indexe chaque dépôt local en arrière-plan. La recherche de code a besoin de l'index ; il est créé à l'ouverture de l'éditeur.",
		"Flit, the built-in full-text index for repository files":                                                                  "Flit, l'index plein texte intégré des fichiers du dépôt",
		"Flit is lazygitGo's own ultra-fast code index and search engine, built in-house.":                                         "Flit est le moteur maison, ultra-rapide, d'index et de recherche de code de lazygitGo.",
		"Flit":                    "Flit",
		"Previous search indexes": "Anciens index de recherche",
		"Search indexes left by an earlier version. This version builds its own indexes, so these are no longer used and can be deleted.": "Index de recherche laissés par une version précédente. Cette version crée les siens : ceux-ci ne servent plus et peuvent être supprimés.",
		"This platform cannot build the code search index yet, so search is unavailable.":                                                 "Cette plateforme ne peut pas encore créer l'index de recherche de code, la recherche est donc indisponible.",
	},
}

func init() {
	catalogs := map[string]map[string]string{"zh-Hans": ZhHans, "zh-Hant": zhHant, "ja": japanese, "es": spanish, "fr": french}
	for language, additions := range searchIndexUnsupportedTranslations {
		for english, translated := range additions {
			catalogs[language][english] = translated
		}
	}
}
