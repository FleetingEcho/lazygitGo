## Points forts

Les fonctions à retenir, avec l’endroit où les trouver.

### L’histoire de quelques lignes seulement

Dans l’**Éditeur**, sélectionnez des lignes (ou placez le curseur sur l’une), clic droit puis **Historique de ces lignes**. Seuls les commits qui les ont modifiées sont listés, du plus récent au plus ancien, chacun avec son changement ; **Afficher dans l’historique** ouvre le commit. Enregistrez d’abord le fichier.

### Indexer et abandonner ligne par ligne

Cliquez sur les numéros de ligne d’un diff pour indexer, abandonner ou copier ces lignes seulement. `m` ouvre **Sélectionner des modifications**, bloc par bloc. Deux changements mêlés dans un fichier deviennent deux commits propres.

### Modifier dans le diff

Un problème à la relecture ? Cliquez sur le code de droite, corrigez, puis `Cmd/Ctrl+S`.

### Connaître les conflits avant de fusionner

La boîte de fusion indique si un fast-forward est possible et quels fichiers seraient en conflit, sans toucher à l’arbre de travail.

### Commit sur la mauvaise branche

Clic droit sur la branche courante, **Déplacer les commits non poussés vers une nouvelle branche**.

### Annuler ses erreurs

`z` annule, `Z` rétablit. Avec le **Journal de sécurité**, abandons, resets et rebases gardent des points de restauration.

### Une palette pour tout

`Cmd/Ctrl+Shift+P` : `@` branches, `#` commits (`#fix by:alice path:src`), `/` fichiers, `~` dépôts, `!` commandes.

### Chercher dans le code modifié

**Rechercher dans les changements de code**, dans le filtre de l’historique, trouve le commit qui a ajouté ou retiré du code.

### Patchs sur mesure

Prenez fichiers, blocs ou lignes d’anciens commits (`Ctrl+B` ajoute, `B` relit), puis appliquez-les ici ou dans un autre arbre de travail, sans réécrire l’historique.

### Secrets et gros fichiers arrêtés

Clé privée, jeton, `.env` ou fichier de plus de 10 Mo sont signalés avant le commit.

### Plusieurs choses à la fois

Les **arbres de travail** ouvrent plusieurs branches ; les **tâches d’agent** donnent le sien à chaque agent.

### Git et jj

Les dépôts jj se lisent et s’écrivent ; les dépôts partagés basculent entre jj et Git par le badge du titre.

## Prise en main

lazygitGo est un client Git de bureau : historique, diffs et conflits en images, et tout reste faisable au clavier. Git doit être installé.

### Ouvrir un dépôt

| Pour | Faites |
| --- | --- |
| Ouvrir un dépôt local | Parcourez depuis l’accueil ou choisissez un récent |
| Un autre onglet | `Cmd/Ctrl+T` |
| Cloner un dépôt distant | **Cloner le dépôt** sur l’accueil, ou `C` |
| Ouvrir un simple dossier | Passez le mode d’ouverture sur **Éditeur**. `git init` n’est pas lancé |
| Travailler sur un Linux distant | **Se connecter en SSH** |
| Suivre plusieurs dépôts | **Vue d’ensemble** sur l’accueil |
| Depuis un terminal | `lazygitGo .` ou `lazygitGo "chemin"` |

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

- À gauche : le badge du dossier (survol pour le chemin complet, clic pour le copier). Une erreur tient sur une ligne ; cliquez pour la sortie complète.
- À droite : les ressources et les tâches en cours, puis le terminal, l’activité et la récupération, les réglages de l’hébergement Git, les raccourcis, la documentation (la boussole) et le journal des commandes.

Un clic droit masque ou rétablit les boutons.

### Onglets

Un par dépôt. `Cmd/Ctrl+W` ferme ; `Ctrl+Tab` / `Ctrl+Shift+Tab` changent.

## Palette de commandes et touches

### Palette de commandes

`Cmd/Ctrl+Shift+P`, saisissez, puis `Enter`. Une commande destructive n’ouvre que sa confirmation. `Ctrl+B` épingle.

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
| `z` / `Z` | Annuler / rétablir |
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

Le filtre porte sur message, auteur, branche et chemin. **Rechercher dans les changements de code** cherche dans le code modifié.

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

Clic droit sur un commit défectueux, indiquez une révision saine, puis jugez chaque essai **Bon** (`g`), **Mauvais** (`b`) ou **Ignorer** (`k`) ; `R` termine.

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

**Déplacer les commits non poussés vers une nouvelle branche** répare un commit mal placé.

### Dépôts distants

Ajouter (`n`), récupérer (`f`), modifier (`e`), retirer (`d`), ouvrir (`o`), copier l’URL (`c`). Sur une branche distante, `Space` l’extrait, `u` la définit comme amont.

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

- **Annuler / rétablir** : `z` / `Z`.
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

Le badge **Jujutsu-repo** indique que jj est utilisé. Sur un dépôt partagé, **Ouvrir avec Git** donne **Git-repo**, d’où l’on revient. Le choix est mémorisé.

### Au quotidien

- **Modifications** montre le commit de travail `@`, sans index. **Modifier la description** puis **Commit**.
- **Sélectionner des modifications** déplace des blocs ou lignes vers le parent, les sépare ou les abandonne.
- **Réécrire le changement** : rebase, squash, split, abandon, duplicate, absorb…
- **Signets** remplace Branches et **Journal des opérations** le reflog, avec annulation.
- Pour publier, créez ou déplacez un signet, **Pousser le signet**, confirmez le dry-run.

Le menu du badge gère espaces de travail, chemins sparse et diagnostics. Pour ajouter jj, lancez **Configurer jj ici**.

## Éditeur et recherche

### Éditeur

- `Ctrl+P` ouverture rapide, `Cmd/Ctrl+S` enregistrer, `Ctrl+W` fermer l’onglet.
- Coloration, serveurs de langage (**Paramètres → LSP**), blame, Markdown.
- Clic droit dans l’arbre pour créer, renommer, supprimer ; glissez pour déplacer.
- **Mettre le document en forme** dans le menu ; `Cmd/Ctrl+Alt+C` copie une référence de ligne.

### Recherche dans le projet

`Ctrl+Shift+F`, avec casse, mot entier, expression régulière et dossiers. Les dépôts locaux sont indexés par Zoekt ; désactivable dans **Paramètres → Éditeur**.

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

Les **commandes personnelles** acceptent `{{branch}}`, `{{commit}}`, `{{file}}`, `{{root}}` et des raccourcis.

Si un gros dépôt est lent, lancez **Optimiser les performances du dépôt**.

## Questions fréquentes

**Pourquoi une action a-t-elle échoué ?** Cliquez sur la ligne rouge ou ouvrez le journal (`Ctrl+L`).

**Un raccourci ne répond pas ?** Vérifiez qu’aucun champ de texte n’est actif, tapez `?`, et que les raccourcis sont activés.

**Une page ou un bouton a disparu ?** Rétablissez-le dans **Paramètres → Espace de travail**.

**La page Pull Request demande une configuration ?** Ce n’est pas une panne : configurez un compte.

**macOS dit que l’application est endommagée ?** Elle n’est pas encore notarisée. Placez-la dans Applications puis **Ouvrir quand même** dans **Réglages Système → Confidentialité et sécurité**.
