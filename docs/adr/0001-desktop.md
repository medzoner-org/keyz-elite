# ADR 0001 — Un cœur Go commun à la CLI et au desktop

**Accepté.** Le configurateur cible Linux filaire. Les opérations HID et
la récupération doivent rester utilisables même si la fenêtre ne démarre pas.

## Décision

Monolithe modulaire avec deux points d'entrée. `cmd/desktop` assemble Wails
v2 et les fichiers locaux produits par Vite. Svelte 5 et TypeScript gèrent
la présentation. Le futur `cmd/cli` utilisera les mêmes cas d'utilisation.
Pas de serveur HTTP à déployer, de dépendance mobile ni de plugin anticipé.

Les dépendances vont des adaptateurs vers les cas d'utilisation puis le
domaine. Les ports sont de petites interfaces définies côté consommateur.
Le transport Linux ne connaît pas les effets du clavier ; le codec KEYZ
ne connaît pas Wails. Le frontend ne reçoit ni descripteur, ni primitive
d'envoi de trames arbitraires. En phase 0, aucun appel matériel n'est exposé.

## Options et conséquences

Flutter apporterait une cible mobile inutile ici. Fyne éviterait TypeScript,
mais le dessin SVG interactif et l'éditeur de séquences motivent Svelte.
Wails implique CGO, GTK et WebKitGTK à l'exécution. Le build Linux passe
par Go avec les tags `production,webkit2_41`, sans CLI Wails globale.
Garder la CLI indépendante de ces dépendances graphiques.

Les packages métier seront créés à la première fonctionnalité correspondante.
Évaluer les briques de `gomedz` avant d'ajouter une technique transverse ;
ne pas imposer un module privé au build open source.
