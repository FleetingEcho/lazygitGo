package i18n

// Update from default branch fetches, keeps a backup and rebases the current
// branch onto the remote's default branch.
var updateFromBaseTranslations = map[string]map[string]string{
	"zh-Hans": {
		"This request has conflicts with its target branch.": "此请求与目标分支存在冲突。",
		"This request is behind its target branch.":          "此请求落后于目标分支。",
		"Update branch": "更新分支",
		"Check the branch out and rebase it onto the target branch": "检出该分支并变基到目标分支",
		"Update %s from %s?": "从 %[2]s 更新 %[1]s？",
		"Updated %s from %s": "已从 %[2]s 更新 %[1]s",
		"Checks the branch out first, then fetches the remote, saves its tip as a backup/ branch and rebases it onto the request's target branch. Uncommitted changes can block the checkout. Push afterwards with Force push with lease.": "先检出该分支，再获取远程、把其提交保存为 backup/ 备份分支，并变基到请求的目标分支。未提交的更改可能阻止检出。完成后请使用“带租约的强制推送”。",
		"Fetches the remote, saves the current tip as a backup/ branch, then rebases onto the request's target branch. Conflicts open in the resolver. Push afterwards with Force push with lease.":                                        "先获取远程，把当前提交保存为 backup/ 备份分支，再变基到请求的目标分支。冲突会在冲突解析器中处理。完成后请使用“带租约的强制推送”。",
		"Rebase onto latest (with backup)":   "变基到最新（带备份）",
		"Update Branch":                      "更新分支",
		"Update %s from the default branch?": "从默认分支更新 %s？",
		"Update":                             "更新",
		"Updated %s from the default branch": "已从默认分支更新 %s",
		"Fetches the remote, saves the current tip as a backup/ branch, then rebases onto the remote's default branch. Conflicts open in the resolver. Push afterwards with Force push with lease.": "先获取远程，把当前提交保存为 backup/ 备份分支，再变基到远程默认分支。冲突会在冲突解析器中处理。完成后请使用“带租约的强制推送”。",
	},
	"zh-Hant": {
		"This request has conflicts with its target branch.": "此請求與目標分支存在衝突。",
		"This request is behind its target branch.":          "此請求落後於目標分支。",
		"Update branch": "更新分支",
		"Check the branch out and rebase it onto the target branch": "切換到該分支並重定基底到目標分支",
		"Update %s from %s?": "從 %[2]s 更新 %[1]s？",
		"Updated %s from %s": "已從 %[2]s 更新 %[1]s",
		"Checks the branch out first, then fetches the remote, saves its tip as a backup/ branch and rebases it onto the request's target branch. Uncommitted changes can block the checkout. Push afterwards with Force push with lease.": "先切換到該分支，再取得遠端、把其提交儲存為 backup/ 備份分支，並重定基底到請求的目標分支。未提交的變更可能阻止切換。完成後請使用「帶租約的強制推送」。",
		"Fetches the remote, saves the current tip as a backup/ branch, then rebases onto the request's target branch. Conflicts open in the resolver. Push afterwards with Force push with lease.":                                        "先取得遠端，把目前的提交儲存為 backup/ 備份分支，再重定基底到請求的目標分支。衝突會在衝突解析器中處理。完成後請使用「帶租約的強制推送」。",
		"Rebase onto latest (with backup)":   "重定基底到最新（附備份）",
		"Update Branch":                      "更新分支",
		"Update %s from the default branch?": "從預設分支更新 %s？",
		"Update":                             "更新",
		"Updated %s from the default branch": "已從預設分支更新 %s",
		"Fetches the remote, saves the current tip as a backup/ branch, then rebases onto the remote's default branch. Conflicts open in the resolver. Push afterwards with Force push with lease.": "先取得遠端，把目前的提交儲存為 backup/ 備份分支，再重定基底到遠端預設分支。衝突會在衝突解析器中處理。完成後請使用「帶租約的強制推送」。",
	},
	"ja": {
		"This request has conflicts with its target branch.": "このリクエストはターゲットブランチと競合しています。",
		"This request is behind its target branch.":          "このリクエストはターゲットブランチより遅れています。",
		"Update branch": "ブランチを更新",
		"Check the branch out and rebase it onto the target branch": "ブランチをチェックアウトしてターゲットブランチへリベース",
		"Update %s from %s?": "%[2]s から %[1]s を更新しますか？",
		"Updated %s from %s": "%[2]s から %[1]s を更新しました",
		"Checks the branch out first, then fetches the remote, saves its tip as a backup/ branch and rebases it onto the request's target branch. Uncommitted changes can block the checkout. Push afterwards with Force push with lease.": "まずブランチをチェックアウトし、リモートを取得して先頭を backup/ ブランチに保存し、リクエストのターゲットブランチへリベースします。未コミットの変更があるとチェックアウトできない場合があります。完了後は「リース付き強制プッシュ」を使ってください。",
		"Fetches the remote, saves the current tip as a backup/ branch, then rebases onto the request's target branch. Conflicts open in the resolver. Push afterwards with Force push with lease.":                                        "リモートを取得し、現在の先頭を backup/ ブランチに保存してから、リクエストのターゲットブランチへリベースします。競合は競合リゾルバで解決します。完了後は「リース付き強制プッシュ」を使ってください。",
		"Rebase onto latest (with backup)":   "最新へリベース（バックアップ付き）",
		"Update Branch":                      "ブランチを更新",
		"Update %s from the default branch?": "デフォルトブランチから %s を更新しますか？",
		"Update":                             "更新",
		"Updated %s from the default branch": "デフォルトブランチから %s を更新しました",
		"Fetches the remote, saves the current tip as a backup/ branch, then rebases onto the remote's default branch. Conflicts open in the resolver. Push afterwards with Force push with lease.": "リモートを取得し、現在の先頭を backup/ ブランチに保存してから、リモートのデフォルトブランチへリベースします。競合は競合リゾルバで解決します。完了後は「リース付き強制プッシュ」を使ってください。",
	},
	"es": {
		"This request has conflicts with its target branch.": "Esta solicitud tiene conflictos con su rama de destino.",
		"This request is behind its target branch.":          "Esta solicitud está por detrás de su rama de destino.",
		"Update branch": "Actualizar rama",
		"Check the branch out and rebase it onto the target branch": "Cambiar a la rama y rebasarla sobre la rama de destino",
		"Update %s from %s?": "¿Actualizar %[1]s desde %[2]s?",
		"Updated %s from %s": "Se actualizó %[1]s desde %[2]s",
		"Checks the branch out first, then fetches the remote, saves its tip as a backup/ branch and rebases it onto the request's target branch. Uncommitted changes can block the checkout. Push afterwards with Force push with lease.": "Primero cambia a la rama, luego obtiene el remoto, guarda su commit en una rama backup/ y la rebasa sobre la rama de destino de la solicitud. Los cambios sin confirmar pueden bloquear el cambio. Después, sube con «Force push with lease».",
		"Fetches the remote, saves the current tip as a backup/ branch, then rebases onto the request's target branch. Conflicts open in the resolver. Push afterwards with Force push with lease.":                                        "Obtiene el remoto, guarda el commit actual en una rama backup/ y luego rebasa sobre la rama de destino de la solicitud. Los conflictos se abren en el resolvedor. Después, sube con «Force push with lease».",
		"Rebase onto latest (with backup)":   "Rebasar sobre lo último (con copia de seguridad)",
		"Update Branch":                      "Actualizar rama",
		"Update %s from the default branch?": "¿Actualizar %s desde la rama predeterminada?",
		"Update":                             "Actualizar",
		"Updated %s from the default branch": "Se actualizó %s desde la rama predeterminada",
		"Fetches the remote, saves the current tip as a backup/ branch, then rebases onto the remote's default branch. Conflicts open in the resolver. Push afterwards with Force push with lease.": "Obtiene el remoto, guarda el commit actual en una rama backup/ y luego rebasa sobre la rama predeterminada del remoto. Los conflictos se abren en el resolvedor. Después, sube con «Force push with lease».",
	},
	"fr": {
		"This request has conflicts with its target branch.": "Cette demande est en conflit avec sa branche cible.",
		"This request is behind its target branch.":          "Cette demande est en retard sur sa branche cible.",
		"Update branch": "Mettre à jour la branche",
		"Check the branch out and rebase it onto the target branch": "Basculer sur la branche et la rebaser sur la branche cible",
		"Update %s from %s?": "Mettre à jour %[1]s depuis %[2]s ?",
		"Updated %s from %s": "%[1]s mise à jour depuis %[2]s",
		"Checks the branch out first, then fetches the remote, saves its tip as a backup/ branch and rebases it onto the request's target branch. Uncommitted changes can block the checkout. Push afterwards with Force push with lease.": "Bascule d'abord sur la branche, puis récupère le distant, enregistre son sommet dans une branche backup/ et la rebase sur la branche cible de la demande. Des modifications non validées peuvent bloquer le changement de branche. Poussez ensuite avec « Force push with lease ».",
		"Fetches the remote, saves the current tip as a backup/ branch, then rebases onto the request's target branch. Conflicts open in the resolver. Push afterwards with Force push with lease.":                                        "Récupère le distant, enregistre le sommet actuel dans une branche backup/, puis rebase sur la branche cible de la demande. Les conflits s'ouvrent dans le résolveur. Poussez ensuite avec « Force push with lease ».",
		"Rebase onto latest (with backup)":   "Rebaser sur la dernière version (avec sauvegarde)",
		"Update Branch":                      "Mettre à jour la branche",
		"Update %s from the default branch?": "Mettre à jour %s depuis la branche par défaut ?",
		"Update":                             "Mettre à jour",
		"Updated %s from the default branch": "%s mise à jour depuis la branche par défaut",
		"Fetches the remote, saves the current tip as a backup/ branch, then rebases onto the remote's default branch. Conflicts open in the resolver. Push afterwards with Force push with lease.": "Récupère le dépôt distant, enregistre le sommet actuel dans une branche backup/, puis rebase sur la branche par défaut du distant. Les conflits s'ouvrent dans le résolveur. Poussez ensuite avec « Force push with lease ».",
	},
}

func init() {
	for language, additions := range updateFromBaseTranslations {
		catalog := Translations[language]
		for english, translated := range additions {
			catalog[english] = translated
		}
	}
}
