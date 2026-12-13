## Pour commencer

### Ce qui change par rapport à Git

| Avec Git | Avec jj |
| --- | --- |
| On indexe les fichiers, puis on valide. | Pas d’index. La copie de travail est déjà un changement, noté **@**. |
| Les branches avancent seules. | Les **signets** restent où vous les posez tant que vous ne les déplacez pas. |
| Reflog | **Journal des opérations** : chaque opération peut être annulée. |
| Hash du commit | Un **identifiant de changement** qui ne varie pas quand on le réécrit. |

L’insigne **Jujutsu-repo** dans la barre de titre indique que jj lit le dépôt. Installez jj au préalable.

### Une séance type

1. Modifiez des fichiers. Ils apparaissent dans **Modifications** ; jj les a déjà enregistrés dans **@**.
2. Écrivez ce que vous faites et cliquez sur **Modifier la description** (`jj describe`).
3. Une fois terminé, cliquez sur **Commit** (`jj commit`). Un changement vide commence au-dessus.
4. Dans **Signets**, clic droit sur votre signet, puis **Avancer le signet vers @**.
5. Nouveau clic droit : **Pousser le signet**, puis le dépôt distant.

Une erreur ? Ouvrez le **Journal des opérations** et cliquez sur **Annuler**.

## Travailler sur un changement

### Décrire et valider

**Modifications** montre le changement de la copie de travail. La description peut avoir un corps.

- **Modifier la description** la met à jour sans quitter le changement.
- **Commit** termine le changement et en commence un autre.
- Pour ne terminer qu’un fichier, clic droit puis **Valider uniquement ce fichier**. Le reste passe au changement suivant.

Si la copie de travail change pendant qu’un brouillon existe, choisissez **Utiliser le brouillon pour la modification actuelle** ou **Réinitialiser**.

### Déplacer, séparer ou retirer une partie

Ouvrez le diff d’un fichier, cliquez sur **Sélectionner des modifications** et choisissez un bloc ou quelques lignes :

- **Déplacer dans le parent** les place dans le changement du dessous (`jj squash`).
- **Séparer en un nouveau changement** crée un changement avec sa description (`jj split`).
- **Retirer de ce changement** les supprime. Le journal des opérations les rétablit.

Indisponible pour les fichiers renommés ou en conflit, et par SSH.

### Commencer ou modifier un autre changement

Clic droit sur un commit dans **Historique** ou **Graphe** :

- **Créer une modification par-dessus** (`jj new`)
- **Modifier ce changement** en fait la copie de travail (`jj edit`)
- **Modifier la description**
- **Insérer une modification avant** ou **Insérer une modification après** au milieu d’une chaîne

## Réécrire l’historique

### Réécrire le changement

Clic droit sur un commit, puis **Réécrire le changement**. Chaque choix montre ce qu’il touchera avant confirmation.

| Action | Effet |
| --- | --- |
| **Rebaser le changement** | Le déplace sur un autre ; **Déplacer aussi les descendants** emporte ce qui est au-dessus. |
| **Fusionner dans le parent** | L’intègre au changement du dessous. |
| **Scinder le changement** | Le coupe en deux, par fichier. |
| **Restaurer des fichiers du parent** | Remet les fichiers choisis dans la version du parent. |
| **Abandonner le changement** | Le supprime ; ses descendants passent sur son parent. |
| **Dupliquer le changement** | Le copie. |
| **Absorber dans les ancêtres** | Porte chaque retouche dans le changement qui a écrit ces lignes en dernier. |
| **Simplifier les parents** | Retire les parents superflus d’une fusion. |

Le **Journal d’évolution** liste les versions précédentes. Les changements immuables ne se réécrivent pas.

### Paralléliser

Sélectionnez plusieurs commits puis **Actions groupées → Paralléliser** pour en faire des frères plutôt qu’une chaîne.

### Annuler et revenir en arrière

Le **Journal des opérations** remplace le reflog. Sélectionnez une ligne pour voir le dépôt à ce moment-là.

- **Annuler** et **Rétablir** parcourent les dernières opérations.
- Clic droit sur une opération, **Annuler cette opération** : seul son effet est défait.
- **Restaurer le dépôt à ce point** ramène tout à cet instant.

## Signets et partage

### Récupérer le travail des autres

Cliquez sur **Récupérer** (`jj git fetch`). Sur un signet distant, clic droit : **Suivre le signet** ou **Ne plus suivre le signet**.

### Déplacer et pousser un signet

- Sur un commit : **Créer un signet** ou **Déplacer un signet ici**.
- Sur un signet : **Avancer le signet vers @** ou **Déplacer le signet vers @**.
- Pour publier : clic droit, **Pousser le signet**, puis le dépôt distant. La boîte de dialogue montre d’abord la simulation ; vérifiez les commits ajoutés ou retirés.

Un signet en conflit propose **Choisir la cible du signet**.

### Supprimer ou oublier

- **Supprimer le signet** supprime aussi le signet distant suivi au prochain envoi.
- **Oublier le signet** ne le retire qu’en local.
- **Renommer le signet** change son nom.

## Conflits

### Résoudre un changement en conflit

jj enregistre les conflits dans le changement sans s’arrêter : vous pouvez continuer et les résoudre plus tard. Les fichiers concernés sont signalés dans **Modifications**. Un clic droit permet de modifier les marqueurs, de garder un côté ou de lancer l’outil défini dans `ui.merge-editor`.

## Espaces de travail et fichiers

### Espaces de travail

L’insigne **Jujutsu-repo** ouvre un menu : **Ajouter un espace de travail**, **Ouvrir dans un nouvel onglet**, **Oublier l’espace de travail** (les fichiers restent sur le disque). Si un autre espace a réécrit votre changement, choisissez **Actualiser la copie de travail périmée**.

### Fichiers

- **Chemins partiels**, dans le menu de l’insigne, choisit ce que garde la copie de travail.
- **Ne plus suivre** vaut pour les fichiers couverts par une règle d’exclusion.
- **Suivre le fichier** sur un fichier ignoré dans l’**Éditeur** commence à le suivre.
- Un **avertissement jj** signale un fichier ignoré par jj, par exemple un très gros nouveau fichier. Le commit peut réussir sans lui.

## Git et jj ensemble

### Passer de l’un à l’autre

Dans un dépôt avec `.jj` et `.git`, choisissez **Ouvrir avec Git** dans le menu de l’insigne ; il devient **Git-repo**, d’où l’on revient. jj laisse HEAD détaché : extrayez une branche avant de valider avec Git, et réglez dans jj les conflits de jj. Un dépôt avec seulement `.jj` utilise toujours jj.

### Activer jj dans un dépôt Git

Lancez **Configurer jj ici** depuis la palette de commandes, ou choisissez jj au clonage.

### Ce qui diffère

**Stash**, **Arbres de travail**, **Sous-modules** et **Pull Request** sont masqués, et les écritures Git sur les branches et l’index sont désactivées. Les étiquettes restent utilisables. Par SSH, seuls les dépôts qui ont aussi `.git` s’ouvrent avec jj. **Diagnostic jj**, dans le menu de l’insigne, montre la version et les réglages requis.
