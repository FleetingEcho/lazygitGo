## Points forts

Voici les principales fonctionnalités. Les chapitres suivants expliquent comment les utiliser.

### L’histoire de quelques lignes seulement

Dans l’**Éditeur**, sélectionnez quelques lignes, faites un clic droit et choisissez **Historique de ces lignes**. Seuls les commits qui les ont modifiées apparaissent, avec le détail des modifications. Vous comprendrez ainsi leur évolution plus vite qu’avec un blame du fichier entier.

### Indexer et abandonner ligne par ligne

Cliquez sur les numéros de ligne du diff pour indexer, abandonner ou copier uniquement les lignes choisies. Vous pouvez ainsi répartir deux modifications indépendantes entre deux commits.

### Modifier dans le diff

Vous repérez une erreur pendant la relecture ? Corrigez-la directement dans le diff et appuyez sur `Cmd/Ctrl+S`.

### Connaître les conflits avant de fusionner

La boîte de dialogue de fusion indique les fichiers qui seraient en conflit sans modifier l’arbre de travail.

### Commit sur la mauvaise branche

Faites un clic droit sur la branche actuelle et choisissez **Déplacer les commits non poussés vers une nouvelle branche**.

### Annuler ses erreurs

`z` annule, `Z` rétablit. Avec le **Journal de sécurité**, abandons, resets et rebases gardent des points de restauration.

### Une palette pour tout

Appuyez sur `Cmd/Ctrl+Shift+P` pour rechercher des commandes, des branches, des commits, des fichiers et des dépôts.

### Chercher dans le code modifié

**Rechercher dans les changements de code**, dans le filtre de l’historique, trouve le commit qui a ajouté ou retiré du code.

### Patchs sur mesure

Extrayez des fichiers, des blocs ou des lignes de n’importe quel commit antérieur sans réécrire l’historique.

### Alertes en cas de données sensibles ou de fichiers volumineux

Clé privée, jeton, `.env` ou fichier de plus de 10 Mo sont signalés avant le commit.

### Plusieurs choses à la fois

Les **arbres de travail** ouvrent plusieurs branches ; les **tâches d’agent** donnent le sien à chaque agent.

### Git et jj

Les dépôts jj sont également pris en charge. Si jj et Git partagent le répertoire de travail, passez de l’un à l’autre depuis la barre de titre.

## Prise en main

lazygitGo est un client Git de bureau : historique, diffs et conflits en images, et tout reste faisable au clavier. Git doit être installé.

### Ouvrir un dépôt

| Pour | Faites |
| --- | --- |
| Ouvrir un dépôt local | Sur la page d’accueil, cliquez sur **Choisir un dossier** ou choisissez un dépôt récent |
| Un autre onglet | `Cmd/Ctrl+T` |
| Cloner un dépôt distant | **Cloner le dépôt** sur l’accueil, ou `C` |
| Ouvrir un simple dossier | Ouvrez-le comme un dépôt. L’**Éditeur** vous propose d’**initialiser Git**. Le dépôt n’est créé que si vous acceptez |
| Travailler sur un Linux distant | **Se connecter en SSH** |
| Suivre plusieurs dépôts | **Vue d’ensemble** sur l’accueil |
| Depuis un terminal | `lazygitGo .` ou `lazygitGo "path/to/repository"` |

Activez **Reprendre mon espace de travail** dans **Paramètres → Comportement** pour retrouver, à la réouverture de chaque dépôt, la dernière page consultée, ses filtres, la sélection et la position de défilement.

Sur macOS, si la commande `lazygitGo` manque, lancez **Installer la commande de terminal lazygitGo** depuis la palette.

### Trois entrées à retenir

1. **Palette de commandes** `Cmd/Ctrl+Shift+P` : presque tout y est.
2. **Menus contextuels** (clavier : `Shift+F10`) : fichiers, commits, branches.
3. **Liste des raccourcis** `F1` ; `?` se limite à la page courante.

## La fenêtre

### Barre de titre

Nom, branche et état, avec les boutons palette, Récupérer, Pull, Pousser, actualiser, éditeur externe, thème et paramètres. Sans dépôt distant, Pull et Pousser sont désactivés.

### Barre latérale

Vue d’ensemble, Éditeur, Modifications, Historique, Graphe, Branches, Stash, Étiquettes, Arbres de travail, Sous-modules, Journal des références, Comparer les références et Pull Request.

- Les touches `1`–`9` et `0` y mènent.
- Choisissez les pages dans **Paramètres → Espace de travail → Sections de l’espace de travail**. Les **tâches d’agent** sont masquées par défaut.

### Barre d’état

- À gauche, cliquez sur le badge du dossier pour copier le chemin du dépôt. Survolez un chemin abrégé pour le voir en entier. En cas d’échec, cliquez sur le résumé de l’erreur pour afficher la sortie complète.
- À droite : les ressources et les tâches en cours, puis le terminal, l’activité et la récupération, les réglages de l’hébergement Git, les raccourcis, la documentation (la boussole) et le journal des commandes.

Un clic droit masque ou rétablit les boutons.

### Onglets

Un par dépôt. `Cmd/Ctrl+W` ferme ; `Ctrl+Tab` / `Ctrl+Shift+Tab` changent.

## Palette de commandes et touches

### Palette de commandes

`Cmd/Ctrl+Shift+P`, saisissez, puis `Enter`. Une commande destructive n’ouvre que sa confirmation. `Ctrl+B` épingle.

Utilisez les préfixes suivants pour modifier la portée de la recherche :

| Préfixe | Recherche |
| --- | --- |
| `>` | Commandes seules |
| `@` | Branches locales et distantes ; Enter bascule |
| `#` | Commits par message, hash, auteur, branche, chemin, ex. `#fix by:alice branch:main` |
| `/` | Fichiers modifiés et indexés |
| `~` | Dépôts récents |
| `!` | Commande shell à la racine |

### Touches générales

| Touches | Action |
| --- | --- |
| `p` / `P` | Pull / push |
| `z` / `Z` | Annuler / rétablir (dépôts Git) |
| `F5` | Actualiser |
| `j` / `k` ou flèches | Se déplacer dans une liste |
| `/` | Chercher dans la liste |
| `Tab` / `F6` | Entre contrôles / panneaux |
| `Ctrl+,` | Paramètres |
| `Ctrl+L` | Journal des commandes |
| `:` | Commande ponctuelle |
| `Esc` | Fermer ou revenir |

Une majuscule signifie **Shift + lettre**. Les touches suivent le panneau actif. Modifiables dans **Paramètres → Commandes** et la liste des raccourcis.

## Faire des commits

Ouvrez **Modifications** : fichiers indexés et non indexés, avec le diff à côté.

### Le parcours de base

1. `Space` indexe ou retire, `a` indexe tout.
2. `c` ouvre le formulaire.
3. `Ctrl+Enter` valide ; `A` amende le dernier commit.
4. `P` pousse.

### Seulement certaines lignes

Cliquez sur les numéros de ligne (Shift pour une plage), puis **Indexer**. Ou `m` pour **Sélectionner des modifications** : indexer, abandonner (avec confirmation) ou copier en patch.

### Modifier dans le diff

Cliquez sur le côté neuf d’un diff non indexé. `Cmd/Ctrl+S` enregistre, `Esc` sort.

### Autres actions

| Touches | Action |
| --- | --- |
| `d` | Abandonner les changements du fichier |
| `s` | Mettre dans le stash |
| `i` / `I` | Ajouter à `.gitignore` / exclure localement |
| `b` | Blame |
| `e` | Ouvrir dans l’éditeur intégré |
| `y` / `Y` | Copier le chemin relatif / absolu |
| `r` / `R` | Marquer relu / suivant non relu |
| `Alt+J` / `Alt+K` | Fichier suivant / précédent |
| `Ctrl+I` / `M` | Appliquer un patch / patch e-mail |

Cocher plusieurs fichiers affiche la barre d’actions groupées.

Un contenu ressemblant à une clé, un `.env` ou un fichier de plus de 10 Mo demande confirmation.

## Historique et graphe

- **Historique** : les commits de la branche courante, leurs fichiers et diffs.
- **Graphe** : l’arbre des branches, la courante ou toutes.

Les fichiers ouverts restent en onglets au-dessus du diff : un clic affiche un aperçu, un double-clic le conserve. **Mode zen**, le bouton en haut à droite du diff, l’affiche seul dans une grande fenêtre. Désactivez **Paramètres → Comportement → Afficher les onglets au-dessus des diffs** pour gagner de la place.

Filtrez les commits par message, auteur, branche et chemin. Conservez vos critères habituels dans **Filtres enregistrés**. Avec **Rechercher dans les changements de code**, recherchez directement dans le code ajouté ou supprimé.

### Réécrire l’historique

Choisissez un commit puis une touche, ou son menu. Tout est confirmé.

| Touches | Action |
| --- | --- |
| `r` | Reformuler |
| `e` | S’arrêter sur ce commit, modifier, puis **Continuer** |
| `s` / `f` | Squash / fixup dans le précédent |
| `F` / `S` | Créer un fixup / appliquer |
| `d` | Supprimer |
| `Ctrl+J` / `Ctrl+K` | Réordonner |
| `t` | Revert |
| `C` puis `V` | Copier puis cherry-pick |
| `n` / `T` | Branche / étiquette ici |
| `Space` | Extraire ce commit |
| `y` | Copier le hash |

Sélectionnez-en plusieurs avec les cases ou `Ctrl+Space`, puis **Actions groupées**. La réécriture exige des commits consécutifs de la branche courante.

### Bisect

Faites un clic droit sur un commit qui présente le problème et indiquez une révision qui fonctionne. Après chaque test, choisissez **Bon** (`g`), **Mauvais** (`b`) ou **Ignorer** (`k`). Appuyez sur `R` pour terminer et revenir à la révision initiale.

Pour automatiser les tests, saisissez une commande dans **Commande de test** et cliquez sur **Exécuter les tests**. Le code de sortie 0 indique un bon commit, 1–124 un mauvais commit et 125 un commit à ignorer. Tout autre code arrête les tests. La commande s’exécute à la racine du dépôt à chaque changement de révision. N’utilisez que des commandes de confiance.

### Patch sur mesure

`Ctrl+B` sur un commit ou un fichier historique l’ajoute ; `B` le relit. Exportez-le, appliquez-le ou envoyez-le vers un autre arbre de travail.

### Comparer deux révisions

**Comparer les références** (ou `W`), puis deux branches, étiquettes ou commits.

### Historique de fichiers et de lignes

Le menu d’un fichier propose historique et blame. Dans l’éditeur, sélectionnez des lignes puis **Historique de ces lignes**.

## Branches, dépôts distants et étiquettes

### Branches

| Touches | Action |
| --- | --- |
| `Space` | Basculer |
| `n` | Nouvelle branche |
| `M` | Fusionner dans la courante |
| `r` | Rebaser la courante dessus |
| `f` / `F` | Fast-forward / extraction forcée |
| `R` | Renommer |
| `d` | Supprimer |
| `u` | Retirer l’amont |
| `Shift+G` | Ouvrir sa pull request dans le navigateur |

Fusion par défaut, fast-forward seul, commit de fusion ou squash. Les conflits sont annoncés avant confirmation (Git 2.38 ou plus).

Le menu contextuel d’une branche propose aussi les actions suivantes.

- Si vous avez effectué un commit sur la mauvaise branche, choisissez **Déplacer les commits non poussés vers une nouvelle branche** sur la branche actuelle.
- **Rebaser sur la dernière version (avec sauvegarde)** sauvegarde la branche actuelle et la rebase sur le dernier commit de sa branche de base.
- **Sauvegarde** crée une copie de la branche sous un autre nom sans changer de branche.

En haut de la liste, **Sélectionner plusieurs branches** permet de supprimer plusieurs branches locales ou distantes à la fois. Avec **Synchroniser la pile de branches**, vous pouvez prévisualiser les mises à jour des branches empilées et les appliquer ensemble. Si une branche amont disparaît, l’option **Supprimer les branches dont la branche amont a disparu** apparaît.

### Dépôts distants

Dans **Branches**, le bouton à côté de **Distant** permet d’ajouter un dépôt distant. Le menu `⋯` permet de récupérer ses modifications, de le modifier, de l’ouvrir ou de le retirer.

Sur une branche distante, appuyez sur `Space` et confirmez pour passer en mode HEAD détachée. Pour travailler sur une branche locale, choisissez **Récupérer la branche et basculer dessus** dans le menu. Appuyez sur `u` pour définir cette branche distante comme branche amont.

La récupération se fait aussi en arrière-plan ; réglez-la dans **Paramètres → Comportement**.

### Étiquettes

`n` crée, `d` supprime, `P` pousse la choisie, `A` toutes. Sélection multiple possible.

## Stash, arbres de travail et sous-modules

### Stash

`s` dans Modifications. Page **Stash** : `Space` applique, `g` pop, `d` supprime, `r` renomme.

### Arbres de travail

Plusieurs extractions d’un dépôt pour mener des branches de front.

`n` nouveau, `Space` ouvrir, `e` éditeur externe, `t` terminal, `m` déplacer, `l` verrouiller, `r` réparer, `p` élaguer, `d` retirer, `Shift+D` forcer (confirmé à part ; vérifiez le chemin et les changements).

**Envoyer le fichier vers le worktree** copie un changement ailleurs, après contrôle des conflits.

### Sous-modules

`n` ajoute, `u` met à jour, `d` supprime.

## Résoudre les conflits

Quand une fusion, un rebase ou un cherry-pick bloque :

1. Ouvrez le fichier dans **Modifications**.
2. Pour chaque bloc, prenez l’actuel, l’entrant ou les deux, comparez à la base ou modifiez.
3. Indexez les fichiers résolus.
4. **Continuer**, ou **Abandonner**.

| Touches | Action |
| --- | --- |
| `F7` / `Shift+F7` | Conflit suivant / précédent |
| `Alt+1` / `Alt+2` | Actuel / ancêtre |
| `Alt+3` / `Alt+4` | Entrant / les deux |
| `Alt+Z` | Annuler le dernier choix |

Le style des boutons se choisit dans **Paramètres → Comportement**.

## Annuler et récupérer

- **Annuler / rétablir**. Appuyez sur `z` pour annuler la dernière opération Git réversible et sur `Z` pour la rétablir. Dans jj, utilisez **Annuler** et **Rétablir** dans le **Journal des opérations**.
- **Journal des références** : revenir aux états passés.
- **Journal de sécurité** : points de restauration des commits, fusions, abandons et resets. Désactivé par défaut ; activez-le dans **Activité et récupération** ou les paramètres.

L’annulation est refusée si le dépôt a changé depuis.

Le **journal des commandes** (`Ctrl+L`) garde chaque commande Git. Le **centre d’activité** (`Cmd/Ctrl+Shift+A`) réunit tous les dépôts.

## Pull requests

GitHub, GitLab, Bitbucket et Gitea / Forgejo, serveurs auto-hébergés compris.

1. Dans **Paramètres de l’hébergeur Git** (barre d’état), indiquez serveur, projet et jeton. Le jeton va dans le trousseau ; la connexion `gh` / `glab` convient aussi.
2. Page **Pull Request** : filtrez, lisez discussions, diffs et vérifications.
3. `Shift+G` sur une branche l’ouvre dans le navigateur.

Dans l’application, il s’agit surtout de lecture et de relecture.

## Jujutsu (jj)

Dépôts `.jj` seuls ou partagés avec `.git`. Installez jj au préalable.

### Basculer entre jj et Git

Le badge **Jujutsu-repo** dans la barre de titre indique que jj est actif. Si Git et jj partagent le même répertoire de travail, choisissez **Ouvrir avec Git** dans le menu du badge. Cliquez ensuite sur **Git-repo** pour revenir à jj. Ce choix est mémorisé pour chaque dépôt. Les dépôts qui ne contiennent que `.jj` utilisent toujours jj.

### Au quotidien

- **Modifications** affiche le commit de la copie de travail `@`. Il n’y a pas d’index. **Modifier la description** permet de changer la description du commit. **Commit** termine le changement en cours et en crée un autre.
- Au-dessus du diff, **Sélectionner des modifications** permet de déplacer des blocs ou des lignes vers le changement parent, d’en faire un changement distinct ou de les abandonner.
- Dans le menu d’un commit, **Réécrire le changement** propose notamment les opérations rebase, squash, split, abandon, duplicate et absorb.
- **Signets** remplace Branches et **Journal des opérations** remplace Reflog. Le journal permet d’annuler et de rétablir des opérations.
- Pour publier, créez ou déplacez un signet, choisissez **Pousser le signet**, vérifiez le résultat de la simulation et confirmez l’envoi.

Le menu du badge permet aussi de gérer les espaces de travail et les chemins inclus dans la copie de travail, et de consulter les diagnostics de jj. Pour ajouter jj à un dépôt Git, lancez **Configurer jj ici** depuis la palette de commandes.

## Éditeur et recherche

### Éditeur

- `Cmd/Ctrl+P` ouverture rapide, `Cmd/Ctrl+S` enregistrer, `Cmd/Ctrl+W` fermer l’onglet.
- Coloration, serveurs de langage (**Paramètres → LSP**), blame, Markdown.
- Clic droit dans l’arbre pour créer, renommer, supprimer ; glissez pour déplacer.
- **Mettre le document en forme** dans le menu ; `Cmd/Ctrl+Alt+C` copie une référence de ligne.

### Recherche dans le projet

`Cmd/Ctrl+Shift+F`, avec casse, mot entier, expression régulière et dossiers. Les dépôts locaux sont indexés par Zoekt ; désactivable dans **Paramètres → Éditeur**.

## Terminal et SSH

### Terminal

`` Ctrl+` `` ou le bouton d’état. En bas, à gauche, à droite ou en haut, avec onglets et divisions ; `Ctrl+F` cherche. Il continue masqué.

### Espaces SSH

Ajoutez un profil par **Se connecter en SSH** : ssh-agent, clé privée ou mot de passe. Git, fichiers, recherche et terminaux s’exécutent à distance. Une nouvelle clé d’hôte se confirme.

## Tâches d’agent

Un arbre de travail par agent de code.

1. Affichez-les dans **Paramètres → Espace de travail → Sections de l’espace de travail**.
2. `n` crée, `r` lance ou reprend, `o` ouvre l’arbre.
3. Relisez les changements dans l’application.

Une CLI et une RPC locales servent à automatiser.

## Vue d’ensemble

### Le dépôt

La première page : à faire, état, contributeurs, carte de chaleur, volume de code et santé des branches.

### Plusieurs dépôts

**Vue d’ensemble** sur l’accueil réunit leurs commits récents. Lecture seule.

## Paramètres

`Ctrl+,` ou le bouton de la barre de titre.

| Page | Contenu |
| --- | --- |
| Apparence | Thème, couleur, langue, fond d’accueil |
| Typographie | Polices, tailles, espacement |
| Comportement | Diffs, récupération automatique, raccourcis |
| Éditeur | Intégré ou externe |
| LSP | Serveurs de langage |
| Espace de travail | Pages, boutons, terminal, page de départ |
| Cache | Index et avatars |
| Commandes | Commandes personnelles |
| Profils SSH | Connexions |
| Mises à jour | Version |

Les **Commandes personnalisées** acceptent `{{branch}}`, `{{commit}}`, `{{file}}`, `{{root}}` et des raccourcis.

Si un gros dépôt est lent, lancez **Optimiser les performances du dépôt**.

## Questions fréquentes

**Pourquoi une action a-t-elle échoué ?** Cliquez sur la ligne rouge ou ouvrez le journal (`Ctrl+L`).

**Un raccourci ne répond pas ?** Vérifiez qu’aucun champ de texte n’est actif, tapez `?`, et que les raccourcis sont activés.

**Une page ou un bouton a disparu ?** Rétablissez-le dans **Paramètres → Espace de travail**.

**La page Pull Request demande une configuration ?** Ce n’est pas une panne : configurez un compte.

**macOS dit que l’application est endommagée ?** Elle n’est pas encore notarisée. Placez-la dans Applications puis **Ouvrir quand même** dans **Réglages Système → Confidentialité et sécurité**.
