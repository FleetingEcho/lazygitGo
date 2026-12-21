package i18n

// The search index button of an SSH workspace.
var remoteIndexTranslations = map[string]map[string]string{
	"zh-Hans": {
		"Downloading the remote files to build the search index on this computer. Search works meanwhile, only slower.": "正在下载远程文件，以便在本机建立搜索索引。期间仍可搜索，只是较慢。",
		"The remote files are not indexed, so search reads all of them. Click to build the index on this computer.":     "远程文件尚未索引，因此搜索会读取全部文件。点击即可在本机建立索引。",
	},
	"zh-Hant": {
		"Downloading the remote files to build the search index on this computer. Search works meanwhile, only slower.": "正在下載遠端檔案，以便在本機建立搜尋索引。期間仍可搜尋，只是較慢。",
		"The remote files are not indexed, so search reads all of them. Click to build the index on this computer.":     "遠端檔案尚未建立索引，因此搜尋會讀取全部檔案。按一下即可在本機建立索引。",
	},
	"ja": {
		"Downloading the remote files to build the search index on this computer. Search works meanwhile, only slower.": "このコンピューターで検索インデックスを作成するため、リモートのファイルをダウンロードしています。作成中も検索できますが、遅くなります。",
		"The remote files are not indexed, so search reads all of them. Click to build the index on this computer.":     "リモートのファイルはインデックスがないため、検索はすべてのファイルを読み込みます。クリックするとこのコンピューターにインデックスを作成します。",
	},
	"es": {
		"Downloading the remote files to build the search index on this computer. Search works meanwhile, only slower.": "Descargando los archivos remotos para crear el índice de búsqueda en este equipo. Mientras tanto se puede buscar, pero más despacio.",
		"The remote files are not indexed, so search reads all of them. Click to build the index on this computer.":     "Los archivos remotos no están indexados, así que la búsqueda los lee todos. Haz clic para crear el índice en este equipo.",
	},
	"fr": {
		"Downloading the remote files to build the search index on this computer. Search works meanwhile, only slower.": "Téléchargement des fichiers distants pour créer l'index de recherche sur cet ordinateur. La recherche fonctionne entre-temps, mais plus lentement.",
		"The remote files are not indexed, so search reads all of them. Click to build the index on this computer.":     "Les fichiers distants ne sont pas indexés : la recherche les lit tous. Cliquez pour créer l'index sur cet ordinateur.",
	},
	"ko": {
		"Downloading the remote files to build the search index on this computer. Search works meanwhile, only slower.": "이 컴퓨터에 검색 색인을 만들기 위해 원격 파일을 내려받는 중입니다. 그동안에도 검색할 수 있지만 더 느립니다.",
		"The remote files are not indexed, so search reads all of them. Click to build the index on this computer.":     "원격 파일이 색인되지 않아 검색할 때 모든 파일을 읽습니다. 클릭하면 이 컴퓨터에 색인을 만듭니다.",
	},
}

func init() {
	for language, additions := range remoteIndexTranslations {
		catalog := Translations[language]
		for english, translated := range additions {
			catalog[english] = translated
		}
	}
}
