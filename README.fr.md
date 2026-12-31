# KEYZ Elite 400 sous Linux, Windows et macOS

[English](README.md)

Configurateur non officiel pour le clavier The G-Lab KEYZ Elite 400 **filaire**, sous
Linux. Des versions expérimentales pour [Windows](#installer-sous-windows-11-expérimental)
et [macOS](#installer-sous-macos-expérimental) couvrent l’éclairage, les profils locaux, les
touches et les macros.

Sous Linux, il comprend une application de bureau et une CLI pour lire l’éclairage
du clavier, le modifier et prévisualiser un effet. Le projet est indépendant de
The G-Lab et ne distribue ni son pilote ni ses ressources. Le dongle est seulement
lu, à titre expérimental, avec `receiver-status` ; toute configuration demande le
câble. Le Bluetooth et les autres modèles ne sont pas pris en charge.

![Menu d’éclairage de l’application avec le clavier AZERTY simulé](docs/screenshots/lighting.png)

Autres vues : [réglages](docs/screenshots/settings.png),
[touches](docs/screenshots/keys.png),
[couleurs par touche](docs/screenshots/per-key.png) et
[macros](docs/screenshots/macros.png).

L’application suit la langue du système, en français ou en anglais ; **Réglages >
Langue** permet d’en changer. La CLI et les détails techniques des erreurs restent en
anglais.

## Installer sur Ubuntu 24.04

Télécharger le `.deb` `amd64` et `SHA256SUMS` depuis la même
[version GitHub](https://github.com/medzoner-org/keyz-elite/releases), puis
lancer dans le dossier de téléchargement :

```sh
sha256sum -c SHA256SUMS
sudo apt install ./keyz-elite-400_1.0.0_amd64.deb
KEYZ_HID_MODE=off keyz diagnose
KEYZ_HID_MODE=off keyz-desktop
```

Le paquet n’active ni service ni règle udev et ne donne aucun accès au clavier ; une
[règle facultative](#accès-permanent-facultatif) est fournie. Pour désinstaller :
`sudo apt remove keyz-elite-400`. Aucune AppImage n’est distribuée.

## Installer sous Windows 11 (expérimental)

Télécharger `keyz-elite-400_1.0.0_setup.exe` depuis la même
[version GitHub](https://github.com/medzoner-org/keyz-elite/releases), puis l’ouvrir. Il
installe KEYZ pour votre compte, sans droits administrateur. Le fichier n’est pas signé :
Windows peut afficher un avertissement SmartScreen. Pour vérifier le téléchargement,
comparer le résultat de cette commande PowerShell avec le fichier `.sha256` :

```powershell
Get-FileHash keyz-elite-400_1.0.0_setup.exe
```

Brancher le clavier avec son câble et fermer le logiciel du fabricant. L’application change
les effets, la luminosité, les couleurs par touche, les touches et les macros, et garde des
profils locaux. L’éclairage par jeu et la lecture par le dongle n’existent que sous Linux
pour l’instant. Elle a été essayée avec un seul clavier, sous Windows 11 dans une machine
virtuelle.

La désinstaller depuis les paramètres de Windows. Les sauvegardes d’éclairage, les
profils et les macros restent dans `%LOCALAPPDATA%\keyz-elite-400`.

## Installer sous macOS (expérimental)

Il faut un Mac Apple Silicon et macOS 13 ou plus récent. Télécharger
`keyz-elite-400_1.0.0_macos_arm64.zip` depuis la même
[version GitHub](https://github.com/medzoner-org/keyz-elite/releases), le décompresser et
déplacer **KEYZ Elite 400** dans **Applications**. Pour vérifier le téléchargement, lancer
cette commande à côté du zip et de son fichier `.sha256` :

```sh
shasum -a 256 -c keyz-elite-400_1.0.0_macos_arm64.zip.sha256
```

L’application n’est pas signée par un compte développeur Apple : macOS refuse la première
ouverture. Aller dans **Réglages Système → Confidentialité et sécurité** et choisir **Ouvrir
quand même**. Brancher le clavier avec son câble, lire l’éclairage, puis autoriser KEYZ dans
**Confidentialité et sécurité → Surveillance de l’entrée** et le rouvrir. KEYZ n’enregistre
pas les frappes.

Après une mise à jour, l’ancienne autorisation ne vaut plus, même si elle semble encore
active. Fermer KEYZ, l’effacer avec cette commande, puis autoriser KEYZ de nouveau :

```sh
tccutil reset ListenEvent io.github.medzoner-org.keyz-elite
```

L’application a les mêmes fonctions et les mêmes limites que sous Windows. Elle a été essayée
avec un seul clavier, sur un Mac M5 Pro. Pour la désinstaller, la mettre à la corbeille ; les
sauvegardes d’éclairage, les profils et les macros restent dans
`~/Library/Application Support/keyz-elite-400`. Le [guide macOS](docs/macos.md) décrit aussi
la ligne de commande.

## Brancher le clavier

Ne garder qu’un seul clavier compatible branché en USB et fermer les autres
logiciels de configuration : le verrou pris par KEYZ n’arrête que les programmes qui
l’utilisent aussi. Lancer `keyz discover` et vérifier le nœud
affiché. Son numéro peut changer après un rebranchement.

```sh
# Remplacer N par le numéro hidraw confirmé. Ne pas lancer keyz en root.
sudo setfacl -m "u:$(id -un):rw" /dev/hidrawN
KEYZ_HID_MODE=read-only keyz status
sudo setfacl -x "u:$(id -un)" /dev/hidrawN
```

Après une compilation, remplacer `keyz` par `./bin/keyz` dans toutes les commandes.

Si Ctrl droite se comporte comme AltGr, vérifier l’interrupteur `WIN/IOS` du
clavier : Linux attend la position `WIN`, `IOS` échange les modificateurs.

### Accès permanent facultatif

Le paquet contient une règle udev inactive. Elle donne à l’utilisateur local actif
l’accès à l’interface de configuration filaire, sans `sudo` :

```sh
sudo install -m644 /usr/share/keyz-elite-400/70-keyz-elite-400.rules /etc/udev/rules.d/
sudo udevadm control --reload
# Débrancher puis rebrancher le clavier.
```

**Cet accès dépasse l’éclairage.** Tout programme de la session pourrait modifier
les réglages, y compris les touches enregistrées. La même interface déclare aussi
les touches multimédias et un rapport clavier supplémentaire : certaines frappes
pourraient être lisibles. Elle accepte peut-être aussi des commandes de mise à jour
du firmware ; ce point n’a pas été testé. En cas de doute, préférer l’accès
temporaire.

Pour révoquer l’accès, retirer la règle, recharger, puis rebrancher le clavier :

```sh
sudo rm /etc/udev/rules.d/70-keyz-elite-400.rules
sudo udevadm control --reload
```

Désinstaller le paquet ne supprime pas une règle copiée à la main.

### Couper l’accès matériel

Le protocole demande les droits de lecture **et** d’écriture, même pour lire l’état.

- `KEYZ_HID_MODE=read-only` autorise les lectures et refuse toute écriture.
- `KEYZ_HID_MODE=off` bloque aussi la recherche du clavier. Le schéma, les profils
  locaux et les plans de touches restent disponibles. Une valeur inconnue équivaut
  à `off`.

Ces modes n’arrêtent pas une commande déjà lancée.

### Dongle 2,4 GHz

`KEYZ_HID_MODE=read-only keyz receiver-status` affiche l’effet et la luminosité
après deux lectures identiques. Dans l’application, utiliser **Lire l’état
du récepteur** pour le dongle et **Lire l’état** pour l’USB. L’un ne remplace jamais
l’autre automatiquement. Voir les [notes sur le récepteur](docs/protocol/receiver.md).

## Éclairage et récupération

- **Éclairage du clavier**, dans l’application, applique un effet ou règle la
  luminosité de l’effet actif, avec une confirmation, une sauvegarde privée et une
  relecture. On peut essayer plusieurs luminosités à la suite. **Restaurer le
  profil d’origine** revient à l’éclairage d’avant le premier changement, dans la même
  session et sans rebranchement seulement. **Garder
  l’éclairage actuel** garde l’éclairage actuel : la sauvegarde devient
  `previous-lighting-*.json` et n’est jamais supprimée. L’application de `static` et
  son annulation ont été vérifiées sur le clavier, sur les 128 octets du profil.
- **Brouillon RGB par touche** colorie le schéma, touche par touche ou en glissant avec
  **Peindre**. **Effacer** redonne la couleur **Touches non colorées** sans éteindre la touche.
  **Envoyer le dessin au clavier** remplace définitivement les couleurs par touche
  du clavier : elles ne peuvent être ni relues ni restaurées. Les 20 derniers
  dessins sont gardés sur l’ordinateur juste avant l’envoi : l’un d’eux peut donc y
  figurer même si l’envoi a échoué. L’envoi a été confirmé sur le
  clavier ; lors d’un essai, le dessin est resté après un débranchement.
- L’envoi de touches, de macros ou de couleurs par touche ne peut pas être annulé.
  Il est donc verrouillé jusqu’au choix **Autoriser jusqu’à la fermeture de
  l’application**, puis chaque envoi demande une confirmation. Les réglages simulés ne changent jamais le clavier.
- `KEYZ_DESKTOP_PREVIEW=1` autorise des aperçus de cinq secondes, y compris la vitesse
  et le multicolore si le clavier est déjà en Flux néon (`neon-stream`) avec des réglages reconnus.
- **Démo RGB réactive au son** est une simulation : ni micro, ni son du système, ni
  clavier.
- 15 effets et six luminosités sont pris en charge. Les 15 effets ont été essayés sur un
  clavier. Certains clignotent rapidement.
- `keyz power` affiche la valeur brute de veille et le niveau d’anti-rebond. Leurs
  commandes ont été retirées : pendant nos essais, le clavier a enregistré ces valeurs sans
  effet établi. `keyz restore` peut encore remettre celles d’une sauvegarde.
  Voir les [notes](docs/protocol/receiver.md#veille-et-anti-rebond).

### En ligne de commande

```sh
keyz effects                               # sans clavier
keyz backup avant.json                     # nouveau fichier, dossier privé
keyz preview breathe avant.json            # cinq secondes, puis restauration
keyz brightness 60 avant.json              # 0 à 100, par pas de 20
keyz restore avant.json
```

La sauvegarde ne contient que les 128 octets du profil d’éclairage, pas tout le
clavier. Ne l’utiliser que sur le même clavier. Elle doit correspondre à l’état
actuel : en faire une nouvelle après chaque changement conservé. `keyz effect NOM
SAUVEGARDE` laisse l’effet actif.

### Récupération

L’application garde une sauvegarde dans `recovery-backup.json`, dans
`$XDG_STATE_HOME/keyz-elite-400` (par défaut `~/.local/state/keyz-elite-400`). Tant
qu’elle existe, l’application ne lance aucun nouveau changement d’éclairage, et
l’éclairage par jeu n’applique ni ne rétablit rien. Seule exception :
une luminosité ou un dessin par touche déjà vérifié reste réglable jusqu’à la
fermeture de l’application ou un rebranchement, si rien d’autre n’a changé. `preview-backup.json`, laissé par une
ancienne préversion, a le même effet. L’envoi de touches et les commandes de la
CLI ne sont pas bloqués.

Pendant une écriture ou un aperçu, ne pas débrancher le clavier ni forcer l’arrêt.
Fermer la fenêtre ou faire `Ctrl+C` **une fois** demande l’annulation ; laisser
l’opération se terminer. Un second signal peut interrompre la restauration.

Si le résultat est incertain :

1. Garder la sauvegarde et ne pas répéter l’opération à l’aveugle.
2. Lire le clavier avec `KEYZ_HID_MODE=read-only keyz status`. S’il ne répond pas, le
   rebrancher, puis revérifier le nœud et ses droits
   ([Brancher le clavier](#brancher-le-clavier)).
   Après des délais dépassés à répétition, le brancher directement sur le PC, sans hub USB.
3. Si l’éclairage convient, choisir **Garder l’éclairage actuel** dans
   l’application. Après un redémarrage, le bouton est sous **Éclairage > Jeux Steam**.
4. Sinon, fermer l’application et, **sur le même clavier physique**, lancer :

   ```sh
   KEYZ_HID_MODE=enabled keyz restore ~/.local/state/keyz-elite-400/recovery-backup.json
   ```

   Adapter le chemin si `XDG_STATE_HOME` contient un chemin absolu ou si le fichier est
   `preview-backup.json`. Une fois
   la restauration confirmée, déplacer le fichier ailleurs. Les changements restent
   bloqués tant que l’un des deux fichiers est là.

`keyz restore` annule un changement d’éclairage (l’effet, et la luminosité des effets
affichés avant et après) ou des valeurs connues de veille et d’anti-rebond, mais pas les
deux à la fois. Il refuse tout le reste, dont la vitesse et le multicolore, et ne restaure jamais les
couleurs par touche. S’il refuse, garder la sauvegarde. KEYZ reconnaît le modèle, pas
votre exemplaire : la sauvegarde d’un autre clavier peut être acceptée.

Si un jeu était lancé, son [fichier de récupération](docs/games.md#recovery) est
distinct : l’éclairage d’avant le jeu peut encore revenir.

## Touches et macros dans le clavier

`keyz keys`, ou **Touches dans le clavier** dans l’application une fois
autorisé, change des touches et enregistre des macros que le clavier
filaire exécute lui-même. Cela remplace toutes les
affectations déjà enregistrées : lire d’abord
[le format et ses limites](docs/protocol/keys.md) (en anglais).

## Éclairage par jeu Steam

`keyz games watch FICHIER` applique un effet ou une luminosité pendant un jeu Steam,
puis rétablit l’éclairage précédent. C’est confirmé sur le clavier
avec trois jeux, deux sous Proton et un natif : voir [le format et ses limites](docs/games.md) (en anglais). Il se
règle dans l’application, sous **Éclairage > Jeux Steam**. Un service facultatif peut
le [lancer à l’ouverture de session](docs/games.md#start-with-your-session).

## Version et diagnostic

Depuis la `1.0.0`, un changement qui casse les commandes Linux, leur sortie JSON ou les
fichiers lus et écrits par KEYZ demande une nouvelle version majeure. Ce qui reste
expérimental n’est pas concerné : les versions Windows et macOS, le dongle, l’import DCT et
l’option `KEYZ_DESKTOP_PREVIEW`.

`keyz version` affiche la version et le commit. **Réglages > À propos** montre aussi les
informations système utiles à un rapport de bug ; **Copier les détails** les copie sans nom
d’utilisateur ni chemin personnalisé. Les relire avant de les publier : un nom de
système ou de noyau personnalisé est affiché tel quel.

`keyz diagnose` indique le type de session, l’état de l’accès au clavier et si les
écritures sont autorisées, sans ouvrir le clavier. `candidate` signifie qu’une seule
interface a été trouvée avec des droits qui semblent suffisants. Les autres états sont
`disabled`, `absent`, `ambiguous`, `permission-denied` et `unavailable`.

## Outils hors ligne

```sh
keyz profile create Bureau static 60 > bureau.json
keyz profile import bureau.json
keyz input-plan remap
keyz input-plan macro 2 63:1:0 63:0:100
```

Un [profil local](docs/protocol/local-profile.md) n’est pas une sauvegarde du clavier :
`restore` le refuse. La CLI peut garder un
[historique de profils](docs/protocol/local-history.md). L’[import DCT
expérimental](docs/protocol/dct-import.md), `keyz profile import-dct NOM PROFIL_DCT`, ne
convertit que l’effet **Respire** du logiciel Windows (`breathe`, **Respiration** dans KEYZ). `input-plan` décrit seulement un plan :
il ne lit aucune frappe, n’injecte rien et ne modifie pas le système.

## Compiler

Sur Ubuntu, installer `build-essential`, `pkg-config`, `libgtk-3-dev`,
`libwebkit2gtk-4.1-dev`, et les versions de Go et Node de [`mise.toml`](mise.toml).

```sh
make deps
make check
(cd frontend && npm exec -- playwright install chromium --only-shell)
make e2e
KEYZ_HID_MODE=off ./bin/keyz-desktop
```

Les tests du navigateur simulent l’application et ne touchent jamais à l’USB. `make
cli` compile la CLI sans Node ni GTK. `make deb VERSION=0.3.0~dev1` construit un
paquet local. L’[assemblage AppImage](docs/appimage.md) reste expérimental.
La version Windows s’[essaie dans une machine virtuelle](docs/windows.md).

### Publication

Un tag `vX.Y.Z` publie une version stable, `vX.Y.Z-rc.N` une préversion. La CI teste
d’abord une installation neuve et une mise à niveau dans des conteneurs Ubuntu
propres, sans clavier, puis l’installateur sous Windows et l’application sous macOS. Ne jamais déplacer ni
supprimer un tag publié. Si l’envoi des fichiers est interrompu, choisir **Re-run failed
jobs** et non **Re-run all jobs**, qui fabriquerait des fichiers différents.

## En savoir plus

- [Feuille de route](ROADMAP.md)
- [Contrat du protocole](docs/protocol/README.md) et
  [notes de rétrodéveloppement](docs/retro-engineering.md)
- Décisions : [architecture](docs/adr/0001-desktop.md),
  [migration](docs/adr/0002-migration.md),
  [touches et macros sous Linux](docs/adr/0003-linux-keymap.md)

## Licence

Code et documentation sous [licence Apache 2.0](LICENSE). Elle ne s’applique pas au
logiciel ni aux ressources de The G-Lab.
