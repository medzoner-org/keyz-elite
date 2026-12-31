# Rétrodéveloppement du KEYZ Elite 400

> Les commandes `python3 keyz.py` et `python3 inspect_dct.py` citées ici ont servi
> à ces essais. Ces scripts ont été retirés et ne font pas partie de l’historique
> public. Voir l’[ADR 0002](adr/0002-migration.md).

Objectif : remplacer le configurateur Windows du clavier sur Linux, en
réimplémentant son protocole HID. Pas de modification ni de flashage de firmware.

## Matériel et sources

- USB filaire confirmé : `258a:019d`, interface USB 1, collection HID
  `FF02:0002`, rapport Feature `0x09` de 520 octets. L'identifiant USB étant
  partagé par plusieurs modèles, une signature du pilote est aussi vérifiée
  avant toute écriture.
- Dongle `258a:0150` détecté par Linux et déclaré dans `Dev/kb/KB.ini`.
  Le protocole sans fil et le Bluetooth ne sont pas validés. Voir le
  [diagnostic passif du récepteur](protocol/receiver.md).
- Source : installateur officiel 2.0 daté `20261008`, extrait avec
  `innoextract` sans l'exécuter. `KB.ini` décrit le modèle ; le désassemblage
  ciblé de `OemDrv.exe` avec `objdump -d -Mintel` sert à retrouver les appels
  aux API HID et leurs formats.
- Le profil de 128 octets est lu et écrit dans le chemin `0x49f7cd`–`0x49f92c`
  (marqueur `5a a5`) ; la table des effets, à `0x38`–`0x5f`, vient du chemin
  `0x49ea19`–`0x49ea7d`.

| Fichier officiel | SHA-256 |
| --- | --- |
| Installateur | `e737d27ee661d5cb6b3a475492e1a83781a5fea8a9bcc43f3873da6f7b81d485` |
| `OemDrv.exe` | `d0388dccffc2ad8cb9fc5f9be7c90474abdc1d57926b8cff243c5f241000d731` |

Conserver binaires, ressources, sorties de désassemblage, captures brutes et
sauvegardes de profils hors du dépôt. Si une capture est nécessaire, régler
une seule fonction à la fois et ne pas enregistrer de frappes privées.

## Observations reproductibles

| Fonction | Preuve |
| --- | --- |
| Identification | Le rapport `0x82` renvoie une signature filaire correspondant à `Psd2` dans `KB.ini`. |
| Bloc de réglages | Deux lectures `0x84` identiques de 128 octets, marqueur final `5a a5`. |
| Luminosité | Écriture `0x04`, changement relu, puis bloc initial restauré octet pour octet. |
| Effet fixe | Même aller-retour vérifié, avec un seul octet modifié (`0x0a`, effet `11 → 1`). |
| Palette | `0x8a` : 252 octets de données lisibles, soit 12 groupes de 7 couleurs. Une demande de 420 octets ne renvoie que 164 octets de données. Le bloc complet n'est pas sauvegardable avec la méthode actuelle ; aucune écriture de palette n'est autorisée. |
| Matrice des touches | La lecture `0x83` (chemin OEM `0x49c220`) renvoie 252 octets pour 252 demandés, 248 pour 504 et zéro pour 512, sans compter les huit octets d'en-tête. Les couches Base et Fn1 diffèrent ; le préfixe de la couche 2 était nul, sans prouver sa prise en charge. |

Les validations d'effet et de luminosité ci-dessus sont des confirmations
par relecture USB, pas des mesures visuelles. Le bloc de 128 octets ne
constitue pas une sauvegarde complète du clavier.

Le portage Go a reproduit la lecture filaire sur un même appareil, en
alternant les deux clients : signature reconnue, effet et luminosité
identiques, même profil de 128 octets dans les sauvegardes Go et Python.
Le client Go a refusé d’ouvrir une session lorsque le verrou exclusif du
nœud était déjà pris. Aucun réglage n’a été modifié pendant cette comparaison.
Lors d’un essai séparé, Python a baissé la luminosité d’un palier et Go
a restauré la sauvegarde. La relecture Python a confirmé que les 128 octets
étaient revenus à l’identique. Cette validation ne couvre que le bloc RGB.
Une fois l’essai terminé, le clavier a été débranché : `discover` ne
renvoyait plus de candidat et `status` signalait son absence. Après
reconnexion, l’identification et la comparaison des sauvegardes Go et
Python ont réussi à nouveau. Aucun débranchement n’a été provoqué
pendant une écriture réelle.

Le format de matrice utilise des slots de quatre octets. Sur l'appareil testé,
la position `0` de la couche Base contient `00000029` (Échap) et la position
`3` contient `00000039` (Caps Lock), comme le confirment les indices du
`KB.ini` et les usages clavier HID. Le remappage **Caps Lock → F5** a été
testé et annulé sur les deux interfaces clavier via Linux (`EVIOCSKEYCODE_V2`,
scancode `0x70039`, codes Linux `58 → 63 → 58`). La relecture et le test
utilisateur confirment ce remappage local, pas une écriture dans la matrice.

## Peut-on lire la suite en deux paquets ?

`--check-paging` compare le début déjà lisible (252 octets) aux réponses de
deux requêtes de même longueur, avec les octets 4 et 5 de l'en-tête réglés
à `02 00` puis `02 01`. La seconde réponse est relue ; le préfixe est contrôlé
à nouveau à la fin. Les données brutes ne sont pas affichées.

| Bloc | 64 octets | 128 octets | 252 octets |
| --- | --- | --- | --- |
| Matrice Base `0x83` | répétition | répétition | répétition |
| Palette `0x8a` | répétition | répétition | répétition |

Pour 64 et 128, la deuxième réponse ne commence pas par la suite connue
du préfixe. Pour 252, il n'y a pas de recouvrement à vérifier. Les en-têtes
sont distincts, mais les données se répètent. Ne pas concaténer ces réponses :
elles ne constituent pas une sauvegarde. Ce résultat exclut le découpage testé,
pas toutes les méthodes de lecture possibles.

## Indices du logiciel officiel, non validés sur le clavier

- La valeur par défaut de `MatrixLen` est `0x80` (`0x412656`) et le pilote
  prépare quatre octets par entrée (`0x49e17f`). Cela suggère 512 octets par
  couche ; cela ne prouve pas que le clavier permet de les lire en une fois.
- Le chemin `0x49f242` appelle la méthode de décalage `0x64` de la table
  virtuelle, soit `0x49c420` (commande `0x05`). Sa voisine `0x49c4b0`
  prépare `0x85` et mentionne `GetMacro failed`. Le chemin de diagnostic
  `0x49f1a0` lit des paires de mots de 16 bits par entrée, puis un octet de
  longueur au premier décalage. Le sens exact des champs et le format des
  événements restent à confirmer. Aucune macro utilisateur n'a été lue.

## D'où viennent les réglages envoyés au clavier ?

**Le pilote construit les tables à envoyer à partir d'un profil en mémoire.**
Il ne faut pas confondre ce profil local avec le bloc HID de 128 octets.
Constats statiques sur la version 2.0 (adresses virtuelles de `OemDrv.exe`) :

- `0x476c91`–`0x476d2c` forme le chemin `%sprofile.dct`, charge les profils
  via `0x47c990` et, en l'absence de profil chargé, en initialise un via
  `0x47c7c0`. Le chemin inverse passe par `0x473ac8` et `0x47cb20`.
- Le fichier commence par un identifiant de sélection de 4 octets, puis des
  enregistrements de `0x34d4` (13 524) octets. Chacun commence par `45 12 aa fc`
  puis un identifiant de 4 octets, en petit-boutiste. `0x47c8d0` compare ces
  identifiants ; si la sélection échoue, le chargeur cherche le premier profil.
- `0x49ef17`–`0x49efa3` initialise un tampon vide puis appelle `0x49e0e0`.
  Cette routine parcourt le profil à partir de `+0x38`, par couches de `0x900`
  et entrées de 16 octets. Elle convertit les actions en mots de 4 octets et
  les place aux indices de la disposition (`0x49e1a0`–`0x49e1f8`). L'envoi
  de la matrice passe par `0x49f0e9`. Il ne s'agit pas d'une concaténation de
  fragments lus sur le clavier.
- `0x49f506`–`0x49f6a8` initialise également un tampon vide pour les couleurs,
  parcourt les groupes du profil (`+0x2f8c`, pas de `0x24`) et les convertit
  en groupes de 21 octets. L'envoi passe par `0x49f76c`. En revanche, le
  chemin suivant relit bien le bloc HID de 128 octets (`0x49f7f4`).

Ces chemins ne prouvent pas que le logiciel ne synchronise jamais ses données
ailleurs. Un profil de départ reconstruit localement n'est **pas** une copie
fiable de l'état réel du clavier, notamment après modification sur une autre
machine. Ne pas l'utiliser comme sauvegarde de restauration.

## Validation hors ligne avec le configurateur 2.0

Test réalisé sous Wine 11 dans un préfixe isolé avec Bubblewrap et Xvfb,
sans réseau ni périphérique USB. `GoWithNoDev=1` seul a laissé le logiciel sur
l'écran de connexion. Avec `Suwnd=1` et `GoWithNoDev=1` dans la copie de
`Cfg.ini`, l'éditeur de profils s'est ouvert sans clavier.

Après création d'un deuxième profil et fermeture via la croix, le logiciel
a écrit `%LOCALAPPDATA%\\BYCOMBO4\\KEYZ_ELITE_400\\profile.dct`. Le fichier
de 27 052 octets respecte la taille `4 + 2 × 13 524`, les deux signatures
et l'identifiant du deuxième profil sélectionné. Ne pas confondre ce conteneur
avec un export isolé. `mac.dct` était vide dans cet essai sans macro.

Après réouverture, affectation de F5 à Caps Lock du profil 2, enregistrement
et fermeture, seuls trois octets ont changé sur l'ensemble du fichier :

| Décalage dans le profil 2 | Avant | Après |
| --- | --- | --- |
| `0x36d` | `14` | `74` |
| `0x374`–`0x375` | `03 03` | `00 00` |

`0x14` et `0x74` correspondent aux codes virtuels Windows de Caps Lock et F5.
La signification des deux autres octets n'est pas confirmée. Ces trois octets
sont dans l'entrée `K52`, à `0x38 + 51 × 16 = 0x368`. **K52 n'est pas le
slot USB 52** : `KB.ini` associe cette touche au slot USB 3. Ces données
locales ne constituent pas une sauvegarde HID.

`python3 inspect_dct.py avant.dct --compare-base apres.dct` compare uniquement
la première couche des enregistrements et n'affiche pas les affectations.

## Éclairage et macros : essais différentiels sous Wine

Dans le profil 2, le mode local à `+0x243c` passe de 10 (Neon_stream) à
0 (Fixed_on), puis à 1 (Respire). Le dernier changement seul modifie un
seul octet. Ce n'est pas l'identifiant HID. Le groupe de réglages commence
à `0x2f88 + mode × 0x24` pour les modes testés :

- `+0`, `+1`, `+2` : vitesse, luminosité et case Colorful. Pour Respire,
  l'interface indique respectivement 1, 2 et décoché, soit `01 02 00`.
- `+4` : première couleur RGB. En fixe, passer de l'orange au bleu change
  uniquement `0x2f8c..0x2f8e` de `ff 80 00` à `00 00 ff`. Pour Respire,
  le cyan se trouve à `0x2fb0`. Les autres couleurs restent à tester.

Dans `mac.dct`, une seule macro clavier synthétique hors dossier donne
216 octets pour A et 240 pour B puis C. Les marqueurs observés sont
`33 33 b8 a8` à 0 et `a2 99 cb fa` à 88. Le nombre d'événements à 176
précède des entrées de 12 octets à partir de 180, puis 12 octets non
interprétés. Lecture expérimentale `<HHII` : code Windows, appui (1) ou
relâchement (0), délai en ms, champ inconnu. Les délais de B puis C
correspondent à l'éditeur : 129, 272, 102 et 0 ms. Les largeurs exactes
des champs restent à confirmer. Limite locale : 4096 événements.
Ces observations ne décrivent pas le format USB des macros.

Les 17 choix visibles ont été enregistrés sous Wine. Dans l'ordre du menu,
les indices locaux sont `0–4, 6–12, 14–16, 18, 19`. `LedMask=0x22020`
masque 5, 13 et 17 sans renuméroter les autres. Self-define et OFF sont
identifiés mais exclus de la prédiction ; les 15 effets ordinaires partagent
la structure de réglages, sans garantie que chaque champ soit utilisé.

## Plusieurs macros et affectation locale

En ajoutant une seconde macro (D) après B puis C, `mac.dct` passe de 240
à 456 octets. Les enregistrements se suivent sans séparateur : `192 + 12 × n`
octets chacun. L'identifiant de 32 bits est répété à `+4` et `+92`.
Le lecteur accepte les fichiers vides et limite l'ensemble à 256 macros
hors dossier et 4096 événements ; il rejette les doublons d'identifiant.

Sur le profil 2, remplacer F5 par la seconde macro sur K52 change le type
à `+3` de l'entrée (`02 → 05`), l'identifiant à `+4` et le compteur à
`+14` (un cycle). Passer ensuite de la deuxième à la première macro ne
modifie que deux octets de cet identifiant. `--bindings` indique la position dans le fichier, pas
l'index matériel. Un fichier incomplet peut laisser des liens introuvables.

### Conversion déduite du pilote, non testée sur USB

- `0x49d842` résout l'identifiant via `0x47bb40`. Pour le mode de lecture
  `+15 = 0`, `0x49d86c` construit `03 01 <cycles> 00`. Les modes 1 et 2
  donnent `03 02 01 00` et `03 04 01 00`. Le dernier octet est ensuite
  remplacé par un index attribué lors de la construction (`0x49e413`).
  L'ordre dans `mac.dct` ne suffit donc pas à reconstruire la matrice.
- `0x49e3f5` appelle `0x49dd10`, puis conserve deux mots de 16 bits :
  position et longueur. Le bloc commence par la longueur en octets du nom
  suivie du nom UTF-16LE. Les événements locaux de 12 octets donnent chacun
  quatre octets pour les touches ordinaires reconnues : délai sur 20 bits
  plafonné à `0xfffff`, poids fort en premier, puis usage HID. Le premier
  octet inclut aussi le type et le bit `0x80` au relâchement (`0x49de1d`–
  `0x49de78`). La table à `0x61d550` donne A–D → `04`–`07`. Ainsi B enfoncé
  pendant 129 ms puis relâché avec 272 ms d'attente donnerait
  `00 00 81 05 80 01 10 05`. Ne pas généraliser aux événements spéciaux.
- Bloc complet (`0x49e0e0`) : une table d'entrées `<HH` (décalage, longueur),
  puis les macros à la suite. Les décalages partent du début du bloc, table
  comprise (`0x49e4c0`–`0x49e4ec`). Tampons du pilote : 100 entrées et 8 192
  octets au plus ; la capacité réelle du clavier est inconnue.
- Bits 4 à 6 du premier octet d'événement (`0x49dde1`–`0x49df97`) : 0 touche
  ordinaire, 1 modificateur (usages `e0`–`e7`), 2 bouton de souris (masque
  `01`, `02`, `04`, `08`, `10`), 3 à 5 axes ou molette. Le bit `0x80` n'est
  pas posé pour les types 3 à 5.
- `0x49c4b0` lit ce bloc par pages de 512 octets : `09 85 00 00`, nombre de
  pages, index, taille sur 16 bits. `0x49c420` l'écrit avec `0x05`.

`python3 keyz.py --check-macros` essaie cette lecture, y compris la deuxième
page, sans afficher le contenu : une macro peut contenir un mot de passe.

Essai filaire du 25 décembre 2026 : trois lectures identiques de 252 octets,
tous nuls. À 512 octets, seul l'en-tête revient, pour les deux pages. Avec les
mesures `0x83` (504 → 248, 512 → 0) et `0x8a` (420 → 164), cela indique que
ces lectures n'utilisent que l'octet bas de la taille. La lecture OEM par
pages de 512 octets ne fonctionne donc pas ici. Aucune macro n'apparaît dans
la partie lisible ; le reste du bloc n'est pas vérifiable.

**Seconde famille de lectures, non utilisée.** `0x497e70` et `0x4980e0`
envoient une commande par le rapport 5 et lisent 1 032 octets par le rapport 6.
Ils appartiennent à la classe `CDev3632`, alors que ce modèle passe par
`CDevG5KB`. Le descripteur du clavier déclare aussi ces rapports, sans prouver
qu'il accepte ces commandes. Le rapport 5 peut servir au mode firmware sur des
claviers du même fabricant : ne rien y envoyer sans preuve supplémentaire.

**Référence d'usine.** `python3 keyz.py --check-keymap KB.ini` reconstruit les
couches Base et Fn1 depuis la copie locale du fichier OEM, puis compare les 63
emplacements lisibles. Encodage (`0x49d704`–`0x49d83f`, `0x469c60`) : usage HID
en dernier octet, Fn `0d 00 00 00`, valeur gros-boutiste pour le type 9.

Essai filaire du 25 décembre 2026 : 120 des 126 emplacements comparés étaient
identiques. Les six écarts ont corrigé l'encodage prévu : modificateurs en masque de
bits (`00 01 00 00` Ctrl gauche, `02` Maj, `04` Alt, `08` Super, `40` AltGr) et
Fn répété dans la couche Fn1. L'utilisateur n'a jamais modifié ses touches.
Les bits de Maj et Ctrl droits sont déduits. Les 65 autres emplacements de
chaque couche restent supposés, pas relus.

**Essai de stockage d'une macro.** `--test-macro-storage KB.ini
--backup PROFIL` exige un profil identique à la sauvegarde, des touches d'usine
et un bloc macro vide. Il écrit une macro sans touche associée, la relit,
l'efface toujours, puis vérifie le profil et les touches lisibles. Après une
coupure, `--clear-trial-macros` efface uniquement ce bloc d'essai. Les octets
au-delà de 252 ne sont ni relus ni envoyés.

Lancé le 25 décembre 2026 : bloc macro relu vide, profil identique à la
sauvegarde et touches lisibles conformes après l'essai. L'utilisateur n'a pas
transmis les messages de l'essai lui-même.

**Interrupteur WIN/IOS.** En position `IOS`, `xev` a montré AltGr → Super droite
et Ctrl droite → AltGr, alors que l'emplacement 53 lisible de la couche Base
gardait `00400000`. En position `WIN`, l'utilisateur a confirmé le retour à la
normale. L'échange n'est donc pas visible dans les couches relues. Garder
l'interrupteur sur `WIN` pour tout essai de touches.

**Essai d'une macro sur F9.** L'écriture OEM (`0x49c1a0`,
commande `0x03`) envoie 512 octets par couche ; avec `CRC=1` dans `KB.ini`, le
dernier emplacement reçoit `00 00 5a a5` (`0x49e1fe`–`0x49e211`).
`--test-macro-key KB.ini --backup PROFIL` associe à F9 (emplacement 54) une
macro qui écrit « b », attend 20 secondes, puis renvoie la couche Base d'usine
et efface la macro. `--restore-factory-keys KB.ini` refait cette restauration.
Les emplacements 63 à 127 sont écrits sans relecture possible.

Essai filaire du 25 décembre 2026, interrupteur sur `WIN` : les appuis sur F9
ont écrit une suite de « b » dans le terminal. La couche Base d'usine a ensuite
été renvoyée et la macro effacée ; profil et touches lisibles identiques à
l'état initial. Cela confirme sur ce clavier le format de la macro, l'action
`03 01 01 00` et l'écriture `0x03` pour un emplacement lisible. Restent non
vérifiés : les touches hors de la partie lisible après restauration, les
répétitions, les délais exacts, plusieurs macros et la conservation après
débranchement.

Essai du 26 décembre 2026 avec la CLI Go (`keyz keys`, `0.4.0-rc.2`) :
l'utilisateur a confirmé deux macros (F8 et F9, celle-ci sur trois cycles) et
Verr. Maj en F5, avant et après débranchement du câble. Relecture finale : touches
d'usine, aucune macro. Les délais exacts ne sont pas mesurés.

- `SubFw` absent vaut zéro (`0x4127cd`), donc `0x49f8d5` choisit `0x49e950`.
  Le pilote place le premier champ de `LedOpt` à `0x0a` et parcourt les
  réglages à partir de `0x3a` (`0x49ea07`–`0x49ea7d`). Pour l'indice local
  `i`, la paire à `0x3a + 2 × i` contient `LightHW[luminosité]`, puis
  `SpeedHW[vitesse] << 4` combiné avec `RandomVal` (7 par défaut) si
  Colorful est activé. `--predict-lighting` estime uniquement ces champs,
  pas la palette ni le rapport complet.

## Aperçus physiques et RGB par touche

Les modes 2 (Respire) et 3 (Rainbow) ont été envoyés séparément pendant
cinq secondes depuis le mode 11, avec relecture du profil modifié puis
restauration et comparaison des 128 octets après chaque essai. L'utilisateur
a confirmé les deux effets visuellement. Le même contrôle par relecture
a réussi pour Sine_wave (13), sans confirmation visuelle à ce stade.

Dans Wine, Self-define (18), banque 0 (`+0x2440`), peindre Caps Lock en
orange donne `ff 80 00 00` à `+0x2514`. Les couleurs locales commencent à
`+0x2448`, à raison de quatre octets par entrée K ; K53 reste bleu.
`0x49f350`–`0x49f47b` prépare trois plans de 126 octets selon
`GameRGBIndex=0,1,2`, avec les indices LED de la disposition, puis appelle
`SetGame` (`0x06`). Pour les lignes à huit champs, le pilote recopie
l'indice de matrice dans l'indice LED (`0x413a4c`), soit 3 pour K52.

La lecture correspondante `0x86` (`0x49cb02`) en banque 0 a donné
117 octets utiles à la première lecture pour 252 et 378 demandés. Dans
les deux cas la seconde réponse différait. Aucune sauvegarde exploitable,
aucune écriture de couleurs personnalisées.

Nouvel essai : trois lectures par taille demandée (64, 126, 252, 378)
renvoient **toujours 117 octets** hors en-tête. Respectivement 8, 117,
117 et 117 positions varient entre les trois lectures. Ce n'est pas la
simple troncature à huit bits observée sur la palette. Le profil de 128
octets reste identique après ces requêtes.

Le chemin filaire du pilote (`0x49ca00`) demande jusqu'à 512 octets par
rapport et attend 20 ms entre `HidD_SetFeature` et `HidD_GetFeature`. Après
un retour réussi de cette API, il copie le nombre d'octets **demandé** à
partir de l'octet 8, sans vérifier l'en-tête ni la longueur effectivement
renvoyée dans cette fonction. Ce chemin ne prouve donc pas une lecture complète.

Le diagnostic Linux `timeout 15s python3 keyz.py --check-per-key-rgb`
compare trois lectures par taille (126 et 378) et par délai (20 et 100 ms)
en banque 0, sur une interface filaire identifiée et verrouillée. Il
n'envoie aucune commande de modification. Il affiche les longueurs totales
(en-tête inclus), le nombre d'en-têtes identiques à la requête et, si les
trois réponses ont le bon en-tête et la même longueur, le nombre de positions qui
varient. Il compare aussi deux lectures stables du profil avant et après
l'essai. Un résultat stable, même de 378 octets utiles, ne valide ni le
contenu ni la capacité de restauration : le diagnostic reste incomplet et
n'exporte aucun octet brut.

**Essai sur le clavier filaire, banque 0.** Les 12 réponses ont le bon
en-tête et font toutes 125 octets au total, soit 117 octets utiles. Le
contrôle des 128 octets du profil avant/après a réussi.

| Octets demandés | Délai | Positions différentes entre les trois lectures |
| ---: | ---: | ---: |
| 126 | 20 ms | 8 sur 117 |
| 126 | 100 ms | 117 sur 117 |
| 378 | 20 ms | 117 sur 117 |
| 378 | 100 ms | 117 sur 117 |

Attendre 100 ms n'a pas donné de réponse plus longue ni stable. Avant
de répéter ces essais, vérifier si le logiciel officiel utilise réellement
ce chemin de lecture pour charger le RGB personnalisé sur ce modèle ou
s'il s'appuie sur son profil local. Aucune écriture RGB par touche activée.

Sous Wine, sélectionner le cyan et cliquer sur K52 orange et K53 bleue
les éteint d'abord (`00 00 00`). Répéter la sélection et les clics donne
`00 ff ff` aux deux emplacements. Aucun autre champ du profil ne change.

**Source des couleurs affichées dans Self-define.** Le chargeur de
`profile.dct` sélectionne le profil en mémoire (`0x47caba`–`0x47cacb`,
champ `+0xa4` de la fenêtre principale). Le chemin d'affichage reprend
ce pointeur (`0x431646`–`0x43164c`), lit la banque active à `+0x2440`,
puis copie 144 entrées de quatre octets depuis
`profil + 0x2448 + banque × 0x240` vers les éléments du clavier dessiné
(`0x431a77`–`0x431abd`), sans appel HID dans cette copie. On retrouve
bien dans les profils de l'essai Wine sans USB : orange/bleu, puis
noir/noir, puis cyan/cyan pour K52/K53. Les 144 entrées par banque du
fichier local ne sont pas les trois plans de 126 octets envoyés au clavier.

L'affichage des couleurs par le configurateur officiel n'est donc pas une
preuve de relecture matérielle. La routine `0x86` existe dans sa table
virtuelle (slot `+0x78`), mais aucun appel à cette routine n'est établi
pour ce parcours Self-define. Cela n'exclut pas une synchronisation par un
autre parcours lorsque le clavier est branché. Ne pas utiliser le fichier
local comme sauvegarde du matériel.

**Recherche des appels à `0x86` dans tout le pilote.** Les messages de
journalisation nomment cette routine `GetGame` (classe `CDevG5KB`). Dans le
désassemblage, le seul appel indirect repéré vers son slot est sa propre
délégation (`0x49ca3c`). Les quatre autres appels au décalage `+0x78`
(`0x461204`, `0x461222`, `0x4730f1`, `0x473154`) sont des gestionnaires de
molette, où `0x78` vaut aussi 120, le cran Windows. La même recherche retrouve
bien l'écriture `SetGame` (`0x49f46f`), mais une analyse statique ne peut pas
exclure un appel calculé autrement. Il n'y a donc aucun indice que le
configurateur relise les couleurs par touche.

**Écriture `SetGame`, non testée sur le clavier.** `0x49c960` appelle
`0x49bf60`, qui construit `09 06 <banque> 00 01 00 7a 01` suivi des 378 octets
des trois plans, avec trois tentatives d'envoi au plus. Ce chemin ne relit pas
les couleurs après l'envoi. On ne sait pas si l'écriture est persistante.

**Activation de Self-define.** 18 est l'indice local du menu, pas le mode
matériel. `LedOpt19` donne le mode `21`. Comme `GaoshouIndex` vaut aussi 18,
`0x49e9f7`–`0x49ea1c` écrit `01` à `+0x09`, `21` à `+0x0a`, puis `StartGp`
(`0x20` par défaut) plus la banque à `+0x0b`. La luminosité est à `+0x5e`.

**Essai volontaire en banque 0.** `--test-per-key-rgb SAUVEGARDE
--accept-color-loss` envoie un motif de couleurs, active Self-define quinze secondes, puis restaure et relit le profil de
128 octets. Les anciennes couleurs de la banque 0 sont perdues définitivement.
Après une coupure, `--restore-rgb SAUVEGARDE` rétablit le profil, pas ces
couleurs.
Premier essai filaire : changement visible bref, puis arrêt car le profil relu
différait du profil envoyé. Le profil d'origine a été restauré et vérifié à
l'identique. Il contenait déjà `20` à `+0x0b` et `14` à `+0x5e` : seuls `+0x09`
et `+0x0a` étaient modifiés. La commande affiche désormais les octets
différents et maintient l'éclairage cinq secondes avant de restaurer.

Deuxième essai filaire : **touches bleues confirmées par l'utilisateur**, profil
d'origine restauré et relu à l'identique. Un seul octet normalisé par le
clavier : mode `21 → 19` à `+0x0a`. Caps Lock, envoyée en orange, est apparue
multicolore ; cause inconnue. Le motif suivant envoie le mode `19` et compare
Caps Lock rouge à A orange, Z rouge, E verte, R blanche, reste bleu.

Troisième essai filaire : **motif confirmé par l'utilisateur**. Le profil en
mode `19` a été relu à l'identique, puis le profil d'origine restauré. Cela
valide l'ordre rouge, vert, bleu des plans et les cinq positions testées. Les
autres positions, prises dans `KB.ini`, ne sont pas vérifiées une à une. L'aspect
multicolore de Caps Lock en orange au deuxième essai reste inexpliqué. La
persistance après débranchement et les autres banques ne sont pas testées.

**Moteur Go et desktop.** Même trame et mêmes 98 indices LED que Python. Le
dessin est enregistré dans `per-key-drawings.json` (20 au plus, fichier privé)
avant l'envoi. Un nouvel envoi garde la première sauvegarde du profil. Python propose
`--pattern rangees` et `--pattern colonnes` pour contrôler toutes les touches.

Essai du 26 décembre 2026 depuis le desktop de développement : l'utilisateur a
confirmé les couleurs envoyées à `Num 7`, `Num Entrée` et `↑`, ajoutées au schéma.

Essai filaire du 25 décembre 2026 : l'utilisateur a confirmé les deux motifs,
qui couvrent les 98 LED de la table, sans signaler d'écart. Quatre envois
successifs depuis l'application ont été confirmés par relecture du profil, puis
l'annulation a restauré le profil d'origine. Les couleurs elles-mêmes ne sont
vérifiées que visuellement.
Essai de persistance : après débranchement puis rebranchement du câble,
l'utilisateur a vu son dessin toujours affiché, puis a indiqué avoir restauré
son éclairage. Un seul essai ; la position de l'interrupteur n'a pas été notée,
donc une coupure complète de l'alimentation, batterie comprise, n'est pas établie.

## Essai des effets et du hub USB

Essai filaire du 28 décembre 2026, depuis l’application `0.8.0` : l’utilisateur a
essayé `flash-away`, `raindrops`, `ripples`, `stars`, `shadow`, `snake`, `reaction`,
`windmill`, `waterfall` et `blossoming`, et n’a signalé aucun défaut d’affichage.
Avec `static`, `breathe`, `rainbow`, `neon-stream` et `sine-wave`, déjà vus, les 15
effets pris en charge ont été essayés.

Le même jour, `static` était toujours affiché après débranchement puis rebranchement
du câble, et relu dans le profil. Un seul effet a été essayé ainsi ; la position de
l’interrupteur n’a pas été notée, donc une coupure complète de l’alimentation,
batterie comprise, n’est pas établie.

Le 31 décembre 2026, la coupure complète a été essayée : câble débranché pendant 1 min 42 s,
interrupteur sur arrêt et clavier éteint d’après l’utilisateur. Au rebranchement, le profil
relu était inchangé, `static` à 20 %.

Derrière un hub USB, 3 lectures sur 9 ont échoué avec `SET_FEATURE: connection timed
out`. Branché directement sur le PC, le même clavier a répondu à 9 lectures sur 9. Le
hub est donc suspecté, sur un seul poste et peu de lectures.

Depuis, le moteur renvoie une demande de **lecture** filaire dont le transfert USB
expire, trois envois au plus. Il ne renvoie jamais ainsi une écriture : un délai dépassé
ne prouve pas que le clavier l’a ignorée. L’éclairage par jeu garde sa propre règle :
après une nouvelle lecture, il peut retenter une restauration, trois écritures au plus.
Linux attend environ cinq secondes avant de signaler un transfert expiré, donc une
lecture peut prendre une dizaine de secondes.

Essai du même jour avec la `0.9.0`, clavier de nouveau derrière le hub : sur 25 lectures
chronométrées, 21 ont répondu en 0,2 s environ, 3 ont abouti en 5,4 à 5,8 s, donc après
un renvoi, et 1 a échoué après 16 s. Brancher le clavier directement sur le PC reste
préférable, d’autant que le moteur ne renvoie pas les écritures.

## Essai de la récupération

Essai filaire du 31 décembre 2026, application `0.12.0` sous Linux, en suivant la
[procédure](../README.fr.md#récupération) :

1. Clavier sur `neon-stream` à 80 %, effet `breathe` appliqué, puis application tuée avec
   `SIGKILL` sans annuler ni garder l’éclairage.
2. Clavier débranché puis rebranché : `keyz status` lit toujours `breathe`.
3. `keyz restore` avec `recovery-backup.json` : retour confirmé, puis relu, à `neon-stream`
   80 %.
4. L’utilisateur confirme que l’application refuse un nouvel effet tant que la sauvegarde
   est en place, puis l’accepte une fois le fichier déplacé.

L’application a été tuée après l’écriture. Un arrêt pendant l’écriture elle-même n’a été
testé que sur un clavier simulé.

## Suite

1. Les couleurs par touche déjà enregistrées dans le clavier ne sont pas
   sauvegardables avec les méthodes connues. Hors essai volontaire
   ci-dessus, garder les écritures RGB par touche, de palette et de matrice
   désactivées. Tout essai de `0x06`
   demanderait d'accepter explicitement la perte des couleurs de la banque
   visée : restaurer le profil de 128 octets ne les rétablirait pas.
2. Vérifier les dossiers, les touches spéciales et les modes de répétition.
3. Tester le récepteur 2,4 GHz séparément. Ne pas extrapoler à partir du mode USB.
