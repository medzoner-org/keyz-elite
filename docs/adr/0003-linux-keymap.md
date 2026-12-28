# ADR 0003 — Remappage et macros Linux réversibles

**Proposé, sans suite prévue** ([feuille de route](../../ROADMAP.md)) : `keyz keys` remappe dans le clavier.
Cet ADR fixe les décisions et les critères de sortie ; il ne valide aucun
changement système ni aucune exécution réelle.

## Contexte

Les [notes de rétrodéveloppement](../retro-engineering.md#observations-reproductibles)
rapportent un aller-retour **Caps Lock → F5 → Caps Lock** via `EVIOCSKEYCODE_V2`
sur les deux interfaces clavier du KEYZ filaire testé (scancode `0x70039`,
codes Linux `58 → 63 → 58`). C’est un changement côté noyau sur cet appareil.
La matrice n’est lisible que partiellement et le format USB des macros
n’est pas validé. La sauvegarde RGB de 128 octets ne couvre ni l’une ni
l’autre ([ADR 0002](0002-migration.md)).

## Options Linux

| Option | Portée et permissions | Retour à la normale et arbitrage |
| --- | --- | --- |
| [XKB dans le compositeur Wayland](https://xkbcommon.org/doc/current/) | Disposition, niveaux et options de la session ; accès via les réglages du compositeur, généralement sans privilège administrateur. Ciblage par clavier selon le compositeur. Aucun effet sur la console virtuelle. | Rétablir disposition, variante et options précédentes dans le compositeur. Utile pour les symboles ; aucune API Wayland commune de remappage global ou de macros. |
| [XKB sous Xorg (`setxkbmap`)](https://man.archlinux.org/man/setxkbmap.1.en), `xmodmap` | Serveur X autorisé, sans accès direct aux périphériques ; portée selon le clavier X ciblé. `setxkbmap` ne configure pas Xwayland ; `xmodmap` ne remappe pas les clients Wayland natifs. Aucun effet sur la console virtuelle. | Rétablir la carte X précédente, y compris les modificateurs et options. Pas de backend commun à Wayland et X11. |
| [Console virtuelle (`loadkeys`)](https://man.archlinux.org/man/loadkeys.1.en) | Accès autorisé à la console ; table commune aux VT, même après sortie de session. Sans effet sur les cartes XKB du bureau. | Recharger la table exacte sauvegardée, y compris chaînes et accents si modifiés. Le défaut de la distribution peut différer de l’état initial. Trop large pour un seul clavier. |
| [evdev](https://docs.kernel.org/input/event-codes.html), table `EVIOCGKEYCODE_V2` / `EVIOCSKEYCODE_V2` | Traduction scancode → code Linux en amont de Wayland, Xorg et VT ; capacité du pilote, accès autorisé aux seuls nœuds `event` ciblés. Effet sur leurs consommateurs, sans isolation par session. Pas de séquence ni de couche logicielle. | Relire et restaurer chaque valeur d’origine encore détenue par l’essai. Fermer le processus ne restaure pas la table. Candidat pour un futur remappage 1 → 1 sans injection. |
| [udev/hwdb](https://www.freedesktop.org/software/systemd/man/latest/hwdb.html) | Attribution persistante scancode → code Linux par règles système, administrée, appliquée à l’initialisation du périphérique ; en amont des trois environnements. | Rétablir la configuration précédente, reconstruire la base et réinitialiser le périphérique pour retrouver la table attendue ; retirer un fichier ne suffit pas pour le périphérique déjà actif. Écarté pour l’aperçu. |
| [keyd](https://github.com/rvaiya/keyd) ou [evdev + uinput](https://docs.kernel.org/input/uinput.html) | Service de remappage ou adaptateur sous le serveur d’affichage, potentiellement Wayland/X11/VT ; droits de lecture des entrées captées et d’émission par clavier virtuel, plus installation administrée pour un service système. Couches, séquences et portée réelle dépendent du moteur. | Arrêter le moteur, libérer les touches et la capture, supprimer le périphérique virtuel ; restaurer la configuration antérieure si elle a changé. Pas de service ni d’injection dans le premier incrément. |

## Décision : une simulation commune à la CLI et au desktop

Conformément à l’[ADR 0001](0001-desktop.md), les deux interfaces appellent
les mêmes règles Go : valider une affectation, prévisualiser son plan et
l’annuler. La phase 5 commence par Caps Lock → F5 sur deux interfaces
**fictives** ; la phase 6 ajoute édition, affectation et aperçu d’une séquence
sur événements synthétiques, avec horloge contrôlée et sortie en mémoire.
L’aperçu présente les codes et délais calculés. Il ne capture aucune frappe,
n’ouvre aucun périphérique et n’émet aucun événement vers l’OS. Annuler
rétablit l’état local précédent, sans toucher au profil d’éclairage.

Les identifiants et libellés du SVG AZERTY servent à la géométrie et à la
présentation. Une source Linux associe une interface vérifiée à un scancode
lorsque disponible ; la cible est un code `EV_KEY` typé. Un événement
`EV_KEY` porte un appui (1), un relâchement (0) ou une répétition (2).
La disposition active interprète ensuite ces codes en actions ou symboles ;
une légende, un caractère affiché, un usage HID, un slot USB et un indice
`K` du DCT ne sont pas des identifiants Linux interchangeables. L’UI ne
propose une affectation que pour une correspondance explicite et vérifiée ;
une correspondance absente ou ambiguë est indisponible. Le [profil local
v1](../protocol/local-profile.md) reste réservé à l’éclairage ; ajouter des
touches ou des macros sur disque nécessiterait un contrat versionné distinct
ou une nouvelle version compatible en lecture avant émission.

## Critères de validation

### Phase 5 — touches

- Sur faux adaptateur : même plan et même résultat CLI et desktop, annulation
  depuis chacune, annulation répétée sans effet, aucun changement des touches
  hors cible. Changer les légendes ou la disposition de test ne change pas
  l’affectation des codes. Refuser avant application une identité ambiguë,
  une interface manquante ou une capacité non confirmée.
- Pour un **futur essai système autorisé**, retenir d’abord evdev 1 → 1,
  sans daemon, règle persistante ni injection. Identifier une seule instance
  filaire et ses deux interfaces sans se fier au seul VID/PID partagé ni à
  un numéro `eventN` réutilisable ; en cas de doute, rester en aperçu.
  Accès temporaire limité aux nœuds vérifiés, jamais de desktop root,
  d’ajout au groupe `input` ni de changement global des permissions.
- Avant tout essai, préparer une voie d’arrêt indépendante de la touche
  remappée et enregistrer les valeurs d’origine par interface. Relire avant
  et après chaque écriture. En cas d’échec partiel, relire les deux
  interfaces, ne restaurer que les valeurs vérifiées comme issues de l’essai
  et contrôler le résultat. Sérialiser les opérations de l’application :
  la relecture détecte certains conflits sans rendre l’écriture atomique
  face aux autres outils. Si l’instance ou la valeur diverge, signaler le
  conflit et ne pas écraser la valeur observée. En cas d’arrêt
  brutal, la sortie du processus ne suffit pas : prévoir une récupération
  indépendante depuis l’état d’origine enregistré. En cas de débranchement,
  vérifier l’état après reconnexion, sans réappliquer ni restaurer à l’aveugle.
  Tester ces échecs sur faux adaptateur avant toute autorisation réelle ; un
  retour non vérifié doit rester visible.
- Avant d’annoncer un support réel, vérifier le changement **et** le retour
  exact sur les deux nœuds et dans chaque environnement revendiqué (Wayland
  natif, Xorg, console virtuelle), avec un autre clavier inchangé. Tester
  séparément chaque code multimédia et son effet ; `Fn` peut rester interne
  au clavier et les couches ne sont pas déduites de sa présence sur le SVG.

#### Récupération après arrêt brutal (avant activation)

La commande `KEYZ_HID_MODE=read-only keyz remap-recovery-status` inspecte
`$XDG_STATE_HOME/keyz-elite-400/evdev-recovery.json` (par défaut sous
`~/.local/state`). Sans journal, elle retourne `no-journal` sans ouvrir le
clavier. Sinon elle peut confirmer `already-restored`, indiquer
`confirmation-required` ou refuser la vérification. Elle n’écrit pas, ne
supprime pas le journal et n’active aucun remappage.

Le parcours interne sur faux evdev teste une clôture distincte de la
restauration : sous le même verrou exclusif, une nouvelle inspection en
lecture seule doit confirmer l’instance et les deux valeurs d’origine. Le
journal vérifié est alors retiré et le répertoire synchronisé. Une erreur
de synchronisation rend le résultat durable incertain. Cette clôture n’est
pas exposée par la CLI ou le desktop.
Toutes les mutations du journal passent par ce verrou consultatif et le
répertoire ouvert qu’il protège. Le verrou ne protège pas contre un autre
processus du même utilisateur qui modifie directement les fichiers sans
respecter ce protocole ; ne pas déplacer ni éditer le répertoire pendant
une opération.

- Enregistrer dans un fichier privé, avant la première écriture, l’instance
  vérifiée, les deux interfaces, le scancode, les valeurs initiales et les
  valeurs attendues. Si ce fichier ne peut pas être créé durablement ou
  qu’un essai précédent reste non résolu, refuser le nouvel essai.
- Depuis un autre processus, commencer par une vérification sans écriture.
  Si les deux valeurs initiales sont déjà présentes, aucune restauration
  n’est nécessaire. Une instance différente, une lecture impossible ou une
  valeur tierce doit bloquer toute restauration. Ne jamais cibler un nœud
  à partir du seul numéro `eventN` enregistré.
- Un arrêt entre l’ioctl et sa relecture peut laisser un résultat indéterminé.
  Retrouver exactement la valeur attendue ne prouve pas qui l’a écrite : pas
  de restauration automatique au redémarrage. Exiger un choix explicite
  sur l’instance d’origine vérifiée, relire après chaque restauration et
  conserver le fichier jusqu’à vérification des deux valeurs initiales.

#### Procédure opérateur — préparation sur faux evdev

`KEYZ_HID_MODE=read-only keyz remap-preflight` liste la paire candidate
détectée par sysfs. `sysfs-only` n’atteste ni l’identité côté evdev, ni
la table de touches, ni les permissions. La commande n’ouvre pas
`/dev/input`, ne modifie aucun droit et n’accepte aucun nœud en argument.

La répétition de cette procédure s’effectue sur les faux périphériques :

```sh
go test -mod=readonly -race -count=1 -skip '^TestOpenRefusesUnexpectedDeviceNumber$' ./internal/evdevremap ./internal/evdevjournal ./internal/remap
```

Le test exclu ouvre `/dev/null` pour vérifier un numéro de périphérique ;
les tests du parcours utilisent des répertoires temporaires et une table
fictive. La validation matérielle est une étape séparée, à autoriser
explicitement. La CLI publique offre uniquement le prévol sysfs et le
diagnostic de récupération ; aucune restauration ni clôture n’est
accessible depuis la CLI ou le desktop.

1. **Avant l’essai.** Identifier une seule instance KEYZ filaire, ses deux
   interfaces et leur appartenance au même périphérique dans le démarrage
   courant. Vérifier la capacité et la lecture du scancode `0x70039` sur
   chacune : le cas de référence exige `58` sur les deux. Préparer une voie
   d’arrêt indépendante (par exemple un second clavier), fermer les autres
   clients de configuration et prévoir un journal privé. Arrêter si le
   ciblage, la lecture ou la capacité ne sont pas confirmés, si le verrou
   est occupé, si un journal reste présent ou si sa publication durable
   échoue. Un accès en lecture seule réussi ne prouve pas que le pilote
   acceptera une écriture.
2. **Pendant l’essai.** Après publication durable du journal, le résultat
   attendu est `63` sur chacune des deux interfaces. Au moindre refus
   d’écriture, écart de relecture, changement d’identité, débranchement ou
   demande d’arrêt, ne pas poursuivre l’application. L’annulation dans la
   même opération vérifie les valeurs avant de restaurer celles attribuables
   à l’essai et les relit après. Une annulation ou une sortie du processus
   n’est pas à elle seule une preuve de restauration.
3. **Après retour ou interruption.** Conserver le journal et commencer par
   une vérification indépendante en lecture seule. `already-restored` :
   aucune écriture nécessaire, passer à la vérification de clôture.
   `confirmation-required` : au moins un `63` subsiste ; une restauration
   exige une décision explicite et une nouvelle confirmation de l’instance
   et des deux valeurs. Restaurer uniquement les interfaces encore à `63` et
   arrêter au premier résultat de restauration incertain. Journal absent
   après une interruption (`no-journal`), journal invalide, démarrage ou
   instance différents, lecture impossible ou code tiers : ne rien
   restaurer, ne pas retenter l’essai et conserver les éléments disponibles
   pour le diagnostic. Une reconnexion n’autorise pas à reprendre sur le
   seul numéro `eventN`.
4. **Clôture.** Confirmer de nouveau, en lecture seule sous le verrou
   exclusif, le démarrage, l’instance et le retour exact à `58` sur les deux
   interfaces. Le journal reste présent tant que la restauration est
   incertaine ; une fois la vérification réussie, la clôture retire le
   journal et synchronise le répertoire. Si cette synchronisation échoue,
   même un journal devenu invisible ne constitue pas une clôture confirmée :
   arrêter et signaler l’incertitude avant tout nouvel essai. Ne pas supprimer
   manuellement le journal ni le fichier de verrou.

Pour la future validation matérielle autorisée, relever les valeurs
`58 → 63 → 58` indépendamment sur les deux interfaces, démontrer la
récupération après interruption sur la même instance et constater que
l’autre clavier reste inchangé. Vérifier séparément chaque environnement
revendiqué (Wayland natif, Xorg, console virtuelle). Toute divergence ou
restauration non vérifiée bloque l’activation.

#### Point d’entrée expérimental

Le test `TestWiredHardwareTrial`, compilé uniquement avec le tag
`keyz_evdev_trial`, est ignoré sans option `-keyz-evdev-trial`. Il ne fait
pas partie de la CLI ni de Wails. Parmi les tests portant ce tag,
`make check` exécute uniquement les garde-fous et l’interruption sur faux
evdev, avec le HID désactivé. L’essai réel refuse root, utilise
le journal privé standard (le répertoire doit déjà exister en `0700`) et
ne demande ni ne modifie de permissions.

- `read-baseline` : ouvre la paire en lecture seule et confirme que les
  deux valeurs d’origine sont `58`, indépendamment du journal.
- `apply-and-undo` : aller-retour immédiat sur la paire découverte, avec
  journal conservé. Nécessite `KEYZ_HID_MODE=enabled` explicitement.
- `restore-original` : restauration explicitement confirmée du journal
  de la même instance ; même exigence de mode. Lire le statut avant.
- `close-restored` : inspection des deux valeurs puis clôture séparée ;
  nécessite `KEYZ_HID_MODE=read-only`.

Lancer une seule action à la fois, uniquement après les vérifications
opérateur ci-dessus et avec un accès temporaire limité à la paire.
L’aller-retour ne provoque aucune interruption et ne valide pas à lui seul
la récupération après interruption sur matériel.

Depuis la racine du dépôt, garder le **même compte non privilégié** et le
**même `XDG_STATE_HOME` absolu** (ou le même chemin par défaut) du prévol
à la clôture. Les commandes suivantes sont à lancer individuellement :

```sh
KEYZ_HID_MODE=read-only go test -count=1 -tags keyz_evdev_trial -run '^TestWiredHardwareTrial$' -v ./internal/evdevremap -args -keyz-evdev-trial=read-baseline
KEYZ_HID_MODE=read-only ./bin/keyz remap-recovery-status
```

Seulement si le prévol est réussi et le statut `no-journal`, lancer
l’aller-retour :

```sh
KEYZ_HID_MODE=enabled go test -count=1 -tags keyz_evdev_trial -run '^TestWiredHardwareTrial$' -v ./internal/evdevremap -args -keyz-evdev-trial=apply-and-undo
```

Après l’essai ou une interruption, relire `remap-recovery-status`, comme
ci-dessus. Sur `confirmation-required` uniquement, et après décision
explicite de restaurer la même instance :

```sh
KEYZ_HID_MODE=enabled go test -count=1 -tags keyz_evdev_trial -run '^TestWiredHardwareTrial$' -v ./internal/evdevremap -args -keyz-evdev-trial=restore-original
```

Relire le statut. Sur `already-restored` uniquement, clôturer séparément :

```sh
KEYZ_HID_MODE=read-only go test -count=1 -tags keyz_evdev_trial -run '^TestWiredHardwareTrial$' -v ./internal/evdevremap -args -keyz-evdev-trial=close-restored
```

Vérifier ensuite `no-journal` et retirer les droits temporaires. En cas
d’erreur ou d’état inattendu, ne pas rejouer l’aller-retour.

**Validation filaire Linux sur `a693154`.** Le test supervisé a confirmé
`58` sur les deux nœuds, puis terminé l’aller-retour journalisé
`58 → 63 → 58`, avec relecture à chaque écriture par le moteur.
Une inspection indépendante a ensuite confirmé `already-restored` et
les deux valeurs `58`. La clôture explicite a abouti à `no-journal`.
Ce test n’a ni provoqué une interruption réelle ni vérifié l’effet des
touches dans les différentes sessions graphiques et consoles. Il ne
valide pas une activation publique.

**Essai d’interruption distinct.** Préparer une voie de commande
indépendante et refaire le prévol, la lecture de référence et le contrôle
`no-journal`. Ne pas démarrer sans la possibilité de restaurer immédiatement
sur la même instance avec les mêmes droits et le même répertoire d’état.
Compiler le test à part, avec `go test -c -tags keyz_evdev_trial
-o "$trial_bin" ./internal/evdevremap` (chemin dans un répertoire privé).
L’action `interrupt-before-second-write` de ce binaire exige le mode
`enabled` et s’arrête avec le code `86` avant le second ioctl d’application,
après relecture de la première écriture. Elle laisse volontairement une
interface à `63` et le journal en place. Ne pas relancer cette action :
inspecter immédiatement le statut, puis suivre les étapes
`restore-original`, `read-baseline` et `close-restored`. Tout code de
sortie ou statut inattendu exige de s’arrêter et de conserver le journal.

**Validation de l’interruption sous Linux.** Le test a quitté avec `86`
avant la seconde écriture. Le noyau a retiré Caps Lock du bitmap du
premier nœud, ce qui a bloqué la découverte normale. Après correction,
la récupération accepte ce changement de bitmap uniquement si le
démarrage et l’identité complète de la paire journalisée correspondent.
Le diagnostic a indiqué `confirmation-required`, puis la restauration
explicite a ramené les deux valeurs à `58`, confirmées en lecture seule.
La clôture séparée a donné `no-journal`. Ce scénario ne valide ni une
reconnexion ni un changement de session graphique.

**Observation dans une session utilisateur.** L’action opt-in
`observe-eight-seconds` du test isolé, en mode `enabled`, utilise le même
journal et ne démarre le délai qu’après vérification de `63` sur les deux
nœuds. Elle restaure les valeurs d’origine à la fin du délai ou sur
annulation. Préparer une fenêtre de test sans action dangereuse liée à F5,
un second clavier et une voie d’arrêt indépendante. Observer les appuis
manuels sur chacun des claviers (F5 sur le KEYZ, Verr. Maj. sur le second),
puis vérifier la restauration et clôturer comme pour l’aller-retour.
Relever le type de session effectivement testé ; ne pas déduire le
comportement de Wayland natif ou d’une console d’un essai Xorg.

**Validation Xorg sur `05bde7a`.** Dans la fenêtre de test, l’opérateur
a relevé `F5` pour Verr. Maj. sur le KEYZ et `Caps_Lock` sur le second clavier.
Le diagnostic séparé a confirmé `already-restored` ; les deux valeurs
evdev étaient de nouveau `58` et la clôture a abouti à `no-journal`.
Ce résultat est limité à la session Xorg testée.

**Limite bloquant la CLI publique.** Le journal prouve le retour des
valeurs de la table, pas l’état des touches. Si Verr. Maj. est encore
enfoncée au moment du retour arrière, le relâchement peut être traduit
différemment de l’appui, laissant F5 logiquement enfoncée chez un
consommateur. Libérer les touches avant la fin d’un essai supervisé ne
constitue pas une garantie pour une commande publique. Ne pas exposer
l’aperçu tant que l’expiration, l’annulation et la récupération après
interruption avec touche maintenue ne sont pas couvertes par une
restauration sûre et des tests de régression.

Ce blocage vient du contrat noyau : dans
[`input_set_keycode()` (Linux v7.0)](https://github.com/torvalds/linux/blob/v7.0/drivers/input/input.c#L889-L931),
le relâchement synthétique de l’ancien code est conditionné à sa
disparition du bitmap de capacités. Si F5 reste disponible via sa touche
physique, le remappage inverse ne garantit donc pas un relâchement F5.
Le bitmap de touches maintenues lu par
[`EVIOCGKEY`](https://github.com/torvalds/linux/blob/v7.0/drivers/input/evdev.c#L1152-L1154)
ne serait qu’un instantané : un nouvel appui peut survenir entre cette
lecture et l’ioctl de restauration. Attendre la remontée de la touche
ne résout pas cette course et peut prolonger l’aperçu indéfiniment.
Ne pas ajouter de capture, d’injection ou de mutation d’autres scancodes
pour contourner ce problème. Un autre mécanisme devrait préserver le code
attribué à chaque appui jusqu’à son relâchement, y compris si le dispositif
de remappage s’arrête ; aucune solution de ce type n’a encore été validée.

**Contre-exemple sur faux evdev.** Le test `TestRestoredTableCanLeaveF5Down`
dans `internal/evdevremap` reproduit le blocage. Considérons deux exécutions où la table
vaut `63` et où même une lecture supplémentaire de l’état des touches
verrait Verr. Maj. relâchée. Dans la première, aucun appui ne suit. Dans la seconde,
Verr. Maj. est enfoncée juste avant l’écriture de `58` : l’appui vaut `63`.
Dans les deux cas, le moteur restaure et relit `58` sur les deux interfaces.
Dans la seconde exécution, le relâchement physique est désormais traduit
en `58` et ne libère pas `63`. Le verrou du journal ne sérialise pas les
appuis avec les écritures, même lors d’une récupération confirmée.

`already-restored` et la clôture du journal ne distinguent pas ces deux
cas. Le critère de déblocage est de démontrer, sur les trois parcours,
qu’un appui traduit en F5 est suivi du relâchement F5 correspondant,
que la touche soit déjà maintenue ou pressée dans cette fenêtre. Reproduire
le contre-exemple en mémoire ne valide pas une solution sur le noyau.

**Prototype en mémoire uniquement.** `TestDeviceLatchPreservesF5Release`
rejoue les six cas avec une règle différente dans le faux périphérique :
pour chaque interface, le premier appui de Verr. Maj. mémorise le code
choisi au moment de la traduction. Les répétitions et le relâchement
réutilisent ce code, puis le relâchement efface la mémoire. La restauration
ne modifie que la table des prochains appuis. Ainsi, après le retour à `58`,
la touche maintenue termine en `63`, l’autre interface et l’appui suivant
utilisent `58`. En récupération, l’appui maintenu précède l’interruption ;
la mémoire appartient au faux périphérique et survit à la fermeture des
descripteurs. Elle ne provient ni du journal ni d’une lecture des touches.

Ce modèle suppose que le composant qui traduit les appuis assure lui-même
cette continuité. Les ioctls evdev actuels ne fournissent pas ce contrat.
Le test ne couvre ni une déconnexion ni l’appui simultané sur la F5 physique.
Il ne justifie donc aucune activation publique.

Les huit secondes sont l’intervalle d’observation après relecture des deux
écritures, pas une durée maximale du remappage : le retour arrière suit
cet intervalle et les ioctls en cours ne sont pas annulables. SIGINT,
SIGTERM et SIGHUP demandent une annulation dans le binaire de test ; une
sortie brutale peut néanmoins interrompre le processus et exige alors le
parcours de récupération journalisé.

**Console virtuelle : résultat non concluant.** L’opérateur a observé
`58` sur les deux claviers, sans confirmation que les appuis aient eu lieu
pendant la fenêtre active. Les deux valeurs evdev d’origine ont été
confirmées après l’essai et le journal clôturé. Ne pas annoncer la console
comme validée sur cette base.

#### Alternative Xorg : Overlay1 (simulation uniquement)

Le [faux serveur XKB](../../internal/xkboverlay/overlay_test.go) modélise
un comportement déjà installé et réservé sur `<CAPS>` :
`key <CAPS> { overlay1 = <FK05> };`. Ce sont des noms de touches XKB,
pas les codes Linux `58` et `63`. Le prototype ne se connecte pas à X,
ne charge pas de carte et n’implémente aucun chemin public. Rejouer avec :

```sh
KEYZ_HID_MODE=off go test -mod=readonly -race -count=1 ./internal/xkboverlay
```

Sur un clavier logique isolé, le client prévoit la désactivation à sa
déconnexion (`AutoResetControls`) **avant** d’activer Overlay1. À expiration
ou annulation, il désactive le contrôle sans retirer le comportement ;
le test vérifie le relâchement **avant** la déconnexion du client.
À la disparition du client, le serveur applique seul la désactivation.
Dans les trois cas, un appui déjà maintenu ou traité juste avant la
désactivation termine en F5 ; l’appui suivant revient à Verr. Maj.
Le modèle rejoue des ordres déterministes, sans minuterie ni processus réel.
Il vérifie la traduction, pas la livraison aux applications : XKB ou XI
peuvent ignorer un relâchement dont la touche n’est pas marquée enfoncée.

**Trois obstacles à l’activation publique :**

1. Activer pendant un appui normal peut produire Verr. Maj. à l’appui et
   F5 au relâchement. Vérifier la touche avant d’activer recrée la course.
2. Retirer le comportement, même après avoir désactivé le contrôle, peut
   perdre le relâchement F5. Laisser la carte modifiée n’est pas un retour
   à l’état initial si le comportement n’était pas déjà configuré.
3. Un second clavier sans comportement Overlay1 conserve Verr. Maj. dans
   le scénario simulé de changement de source. Si le KEYZ est déjà la source
   courante, activer son contrôle seul peut laisser celui du maître inactif.
   Si le KEYZ devient la source après activation, le maître copie la carte
   et les contrôles actifs sans copier la demande de réinitialisation du
   client. Sans nouveau changement de source, il peut encore traduire le
   prochain appui en F5 après désactivation explicite ou déconnexion.
   Cibler le maître directement n’est pas une solution d’isolation :
   `SetControls` peut aussi modifier les claviers qui lui sont rattachés.

Référence : [Xorg 21.1.22](https://www.x.org/releases/individual/xserver/xorg-server-21.1.22.tar.xz),
`xkb/xkbPrKeyEv.c` (`XkbProcessKeyboardEvent`), `xkb/xkb.c`
(`ProcXkbPerClientFlags`, `ProcXkbSetControls`), `xkb/xkbEvents.c`
(`XkbRemoveResourceClient`), `dix/getevents.c` (`UpdateFromMaster`),
`Xi/exevents.c` (`CopyKeyClass`, filtrage des relâchements) et
`xkb/xkbUtils.c` (`_XkbCopyControls`). Ces tests caractérisent le modèle,
pas le routage complet de Xorg, les deux interfaces physiques du KEYZ,
Wayland ou la console. Aucun essai réel sans autorisation distincte.

### Phase 6 — macros

- Contrat proposé : événements clavier appui/relâchement sur codes autorisés,
  **1 à 64 par cycle**, délai avant chaque événement **0 à 1 000 ms**,
  **1 à 3 cycles**, durée planifiée cumulée **≤ 5 s** et échéance réelle
  **≤ 5 s** sur horloge monotone pour cesser les événements ordinaires.
  Refuser avant l’aperçu les valeurs hors bornes, touches non relâchées en
  fin de cycle, doubles appuis et relâchements sans appui.
- Déclenchement manuel par appui neuf ; une seule exécution à la fois, sans
  file ni relance par maintien, autorepeat ou événement produit par la macro.
  Arrêt explicite visible et indépendant de l’affectation. Annuler pendant
  un délai, à l’échéance, à la fermeture, sur perte de la cible (focus,
  session, périphérique), perte de synchronisation des entrées ou erreur.
  Après arrêt, aucun événement ordinaire ;
  relâcher seulement les touches encore maintenues par la macro et terminer
  le nettoyage sous **250 ms**, ou signaler un échec et désarmer. Aucun
  redémarrage automatique. L’arrêt rétablit l’état des touches ; il ne
  peut pas annuler une action déjà reçue par une application.
- Sur horloge et sortie fictives : vérifier l’ordre et les délais, les bornes
  et leur dépassement, l’absence de relance et de concurrence, l’arrêt
  pendant un délai avec touche maintenue, le changement de cible et l’échec
  de nettoyage. Pour toute exécution réelle ultérieure : décision séparée
  sur permissions, confinement à une cible autorisée au premier plan et
  validation du retour au clavier normal, y compris après un arrêt brutal.
  Si la portée ne peut pas être garantie, rester en simulation.

## Limites à annoncer

Le périmètre est le KEYZ filaire, avec une seule affectation de référence
observée ; aucune promesse de couverture multimédia, de couches Fn, de
dongle, de Bluetooth, d’autres modèles ou de parité Windows/DCT. Aucune
écriture de matrice ou de macros en firmware, aucune persistance sur le clavier.
Les macros visent des séquences clavier locales et explicites : pas
d’enregistrement global de frappes, de journaux contenant des séquences,
de texte garanti indépendamment de la disposition, de scripts ou de commandes
arbitraires, de secrets, de lancement en arrière-plan, d’automatisation de
connexion ou d’action sur un écran verrouillé.
