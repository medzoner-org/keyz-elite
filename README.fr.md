# KEYZ Elite 400 sous Linux

[English](README.md)

La CLI Go et l’application de bureau permettent de diagnostiquer le clavier
filaire, régler la luminosité et sélectionner 15 effets RGB. L’envoi des
couleurs par touche reste volontaire. Le remappage et les macros exécutés par le clavier
passent par la commande expérimentale [`keyz keys`](docs/protocol/keys.md).

Les observations matérielles, la méthode de rétrodéveloppement et les
prochaines étapes sont dans [docs/retro-engineering.md](docs/retro-engineering.md).
Le projet est indépendant de The G‑Lab ; il ne distribue ni le pilote officiel
ni ses ressources.

## Licence

Le code et la documentation de ce dépôt sont sous licence
[Apache 2.0](LICENSE). Cette licence ne s'applique pas au logiciel
ni aux ressources de The G‑Lab.

## Application desktop — phase 3 en cours

![Menu d’éclairage du desktop avec le clavier AZERTY simulé](docs/screenshots/lighting.png)

Autres vues : [réglages](docs/screenshots/settings.png),
[touches](docs/screenshots/keys.png),
[couleurs par touche](docs/screenshots/per-key.png) et
[macros](docs/screenshots/macros.png).

La fenêtre Go/Wails embarque Svelte 5, TypeScript et Tailwind CSS. Le
clavier AZERTY et les réglages restent simulés. Le bouton **Lire l’état**
lit, à la demande dans Wails, l’effet et la luminosité du clavier filaire
sans les modifier. L’application permanente est expérimentale et
désactivée par défaut.

Sur Ubuntu, prérequis : `build-essential`, `pkg-config`, `libgtk-3-dev`
et `libwebkit2gtk-4.1-dev`. Les versions de Go et Node sont
dans `mise.toml`. Utiliser un terminal où ces versions sont actives
(`mise install` puis `mise exec -- make …` si nécessaire).

```sh
make deps        # modules Go et installation npm depuis le verrou
make check       # frontend, contrôles, tests et compilation Linux
./bin/keyz-desktop
```

Lancer sans `sudo`. `make build` recompile sans lancer les tests ;
`make fmt` formate Go et le frontend. Pour travailler sur l'UI seule :
`npm --prefix frontend run dev`. La compilation Go embarque `frontend/dist`
produit par `make ui` ; passer par Make sur un dépôt fraîchement cloné.
La CLI Wails globale n'est pas nécessaire.

Les parcours navigateur se testent sans USB ni Wails :

```sh
(cd frontend && npm exec -- playwright install chromium --only-shell)
make e2e
```

Le navigateur utilise une compilation isolée et un pont Wails simulé.
La CI exécute ces tests en plus de `make check`.

### Paquet Debian de développement

Sur Linux avec `dpkg-deb` et les prérequis de compilation déjà présents :

```sh
make deb VERSION=0.3.0~dev1
dpkg-deb --info bin/keyz-elite-400_0.3.0~dev1_amd64.deb
```

Le paquet local ne modifie pas les droits HID, n’active pas de service
et n’active aucune règle udev. Adapter le suffixe à `arm64` le cas échéant. Ce build de
développement n’est pas une publication ; AppImage et validation
d’installation restent distinctes.

`make appdir VERSION=0.3.0~dev1` prépare localement le répertoire
de distribution AppImage. L’[assemblage expérimental](docs/appimage.md)
demande un runtime type 2 vérifié fourni séparément ; le bureau dépend
toujours de GTK 3 et WebKitGTK 4.1 sur la machine cible.

### Versions Linux

Les tags `vX.Y.Z` et `vX.Y.Z-rc.N` déclenchent un build Linux `amd64`. La CI
installe le `.deb` sur Ubuntu 24.04 sans USB, démarre la CLI et le bureau
en mode `off`, puis désinstalle le paquet. Le `.deb` et `SHA256SUMS`
sont les seuls fichiers distribuables par ce parcours ; aucun AppImage
ni support sur d’autres distributions n’est garanti.

Après avoir téléchargé les deux fichiers depuis la même version :

```sh
sha256sum -c SHA256SUMS
sudo apt install ./keyz-elite-400_0.7.0_amd64.deb
KEYZ_HID_MODE=off keyz diagnose
# Désinstallation : sudo apt remove keyz-elite-400
```

Le paquet n’active aucune règle udev ni service et ne donne aucun accès au
clavier. Le remappage et les macros enregistrés dans le clavier filaire sont
expérimentaux et demandent une confirmation : voir [`keyz keys`](docs/protocol/keys.md).

### Éclairage par jeu Steam — expérimental

`keyz games watch FICHIER` applique un effet ou une luminosité pendant un jeu
Steam, puis rétablit l’éclairage précédent. Confirmé sur le clavier
filaire avec deux jeux : voir le [format et les limites](docs/games.md).
Il se règle dans l’application, sous **Lighting > Steam games**.
Un service facultatif peut le [lancer à l’ouverture de session](docs/games.md#start-with-your-session).

### Aperçu matériel du bureau — expérimental, désactivé par défaut

`KEYZ_DESKTOP_PREVIEW=1 ./bin/keyz-desktop` autorise uniquement un aperçu
de l’effet sélectionné, pour cinq secondes. `KEYZ_HID_MODE=read-only`
et `off` sont prioritaires. Certains effets peuvent clignoter.

L’annulation demande la restauration et attend sa confirmation. Fermer
la fenêtre pendant un aperçu demande aussi l’annulation sans fermer
immédiatement la session ; attendre le résultat avant de fermer à nouveau.
Un premier `Ctrl+C` ou `SIGTERM` suit le même principe. Ne pas débrancher
le clavier ni arrêter le processus de force : un second signal ou un
arrêt forcé peut interrompre la restauration, même avec la sauvegarde
conservée.

Si l’état initial ne peut pas être confirmé, le client conserve
`keyz-elite-400/recovery-backup.json` dans `$XDG_STATE_HOME` (par défaut
`~/.local/state`). Un nouvel aperçu est bloqué tant que cette sauvegarde
existe. Après reconnexion, tenter `./bin/keyz restore CHEMIN` sur le même
clavier ; n’archiver la sauvegarde qu’après confirmation. L’aperçu
matériel du bureau a été confirmé côté utilisateur sur le clavier réel,
avec relecture indépendante du profil d’origine. L’annulation et les
échecs de restauration restent testés sur faux transport.

### Application permanente du bureau — expérimentale

**Hardware lighting** permet, après confirmation,
d’appliquer un effet ou de régler la luminosité de l’effet actif, un réglage
à la fois. On peut essayer plusieurs paliers de luminosité tant que la
connexion et le profil vérifié n’ont pas changé. La restauration revient
au profil d’avant le premier réglage. Le curseur de simulation ne modifie
pas le clavier. Les coupe-circuits HID restent prioritaires.
**Keep the current lighting** garde l’éclairage actuel et débloque les autres
changements ; l’ancienne sauvegarde devient `previous-lighting-*.json`.
La confirmation conserve l’effet sélectionné au moment de la demande.

Démarrer avec `KEYZ_DESKTOP_APPLY=1` permet aussi d’envoyer le dessin **Per-key RGB draft** au clavier
filaire. L’envoi remplace définitivement les couleurs par touche déjà
enregistrées : elles ne peuvent être ni relues ni restaurées. L’annulation
rétablit seulement le profil d’éclairage. Les 20 derniers dessins envoyés
sont conservés localement et peuvent être renvoyés. L’envoi depuis
le bureau a été confirmé sur le clavier réel. Lors d’un essai, le
dessin était toujours affiché après débranchement et rebranchement du câble.

La sauvegarde de récupération est conservée après application. Pour
annuler avant de quitter, utiliser **Restaurer le profil d’origine** ;
l’annulation refuse une reconnexion, une sauvegarde modifiée ou un
profil courant différent du profil appliqué et du profil d’origine.
Après fermeture ou perte de la session, utiliser la procédure
`keyz restore` ci-dessus, puis archiver la sauvegarde vérifiée avant tout
nouvel aperçu ou application. Le verrou HID est coopératif : fermer les
autres clients avant toute écriture. Sur le clavier filaire testé,
l’application de `static` n’a changé que l’octet d’effet et l’annulation
a rétabli les 128 octets d’origine, vérifiés par la CLI en lecture seule.

Voir la [feuille de route](ROADMAP.md), les décisions
[d'architecture](docs/adr/0001-desktop.md) et de
[migration](docs/adr/0002-migration.md), et le [contrat HID](docs/protocol/README.md).

## CLI Go — phase 1 expérimentale

Linux amd64 et arm64 ; la compilation ne nécessite ni Node ni les
bibliothèques graphiques. Utiliser le clavier filaire et fermer les autres
clients, y compris le logiciel Windows, avant les essais.

```sh
make cli
./bin/keyz diagnose                      # diagnostic partageable, sans ouvrir de nœud
./bin/keyz discover                     # candidats sysfs, sans ouvrir de nœud
./bin/keyz identify                     # confirme la signature du modèle
./bin/keyz status                       # JSON : effet et luminosité en %
./bin/keyz backup "$HOME/keyz-profile.go.json"
```

Le fichier de sauvegarde doit être un **nouveau chemin** dans un répertoire
privé. Il est créé en mode `0600`, au format v1, et ne
contient que le profil RGB. La signature vérifie le modèle, pas le numéro
de série : ne réutiliser cette sauvegarde que sur le même clavier physique.
La CLI Go refuse la sauvegarde d’un mode que `restore` ne prend pas en charge.

`identify`, `status` et `backup` exigent la permission de lecture **et**
d’écriture sur le nœud exact : le protocole envoie les requêtes de lecture
via `SET_FEATURE` avant de recevoir les réponses, sans modifier les réglages.
Si nécessaire, après `discover`, faire accorder temporairement ces droits par
un administrateur (`sudo setfacl -m "u:$(id -un):rw" /dev/hidrawN`), puis les
retirer (`sudo setfacl -x "u:$(id -un)" /dev/hidrawN`). Remplacer `N` par le
numéro confirmé et ne pas réutiliser ce chemin après débranchement.
Ne pas exécuter le client en root.

Si Ctrl droite se comporte comme AltGr, vérifier l’interrupteur `WIN/IOS` du
clavier : Linux attend la position `WIN`, `IOS` échange les modificateurs.

**Accès permanent facultatif.** Les paquets de développement contiennent une
règle udev inactive. Elle donne à l’utilisateur local actif l’accès à
l’interface de configuration filaire, sans `sudo` :

```sh
sudo install -m644 /usr/share/keyz-elite-400/70-keyz-elite-400.rules /etc/udev/rules.d/
sudo udevadm control --reload
# Débrancher puis rebrancher le clavier.
```

**Cet accès dépasse l’éclairage.** Tout programme de la session pourrait
modifier les réglages, y compris les affectations de touches. L’interface
déclare aussi les touches multimédias et un rapport clavier supplémentaire :
certaines frappes pourraient être lisibles. Elle accepte peut-être aussi des
commandes de mise à jour du firmware ; ce point n’a pas été testé.

Pour révoquer l’accès : `sudo rm /etc/udev/rules.d/70-keyz-elite-400.rules`,
`sudo udevadm control --reload`, puis rebrancher le clavier. Désinstaller le
paquet ne supprime pas une règle copiée à la main.

Les lectures de profil sont faites deux fois sous verrou exclusif. Ce verrou
ne couvre que les clients qui le prennent. La commande expérimentale
`./bin/keyz restore "$HOME/keyz-profile.go.json"` restaure le profil RGB à
partir d’une sauvegarde privée du même clavier. Elle ne modifie rien si
le profil est déjà identique ou si la différence ne se limite pas à la
luminosité active ou à un seul changement d’effet pris en charge.
Garder le clavier branché et la sauvegarde intacte jusqu’à confirmation
de la relecture. En cas d’échec, ne pas répéter à l’aveugle : relire l’état
après reconnexion et utiliser la sauvegarde d’origine.

### Éclairage Go — phase 2 expérimentale

```sh
./bin/keyz effects
./bin/keyz preview breathe "$HOME/keyz-profile.go.json"
./bin/keyz brightness 60 "$HOME/keyz-profile.go.json"
./bin/keyz restore "$HOME/keyz-profile.go.json"
```

`effects` fonctionne sans clavier. `brightness` accepte les paliers de
0 à 100 % par pas de 20 ; `effect NOM SAUVEGARDE` laisse l’effet actif.
Les 15 effets ordinaires sont pris en charge en simulation. Certains
peuvent clignoter. L’aperçu dure cinq secondes et restaure le profil
sauf si une modification concurrente empêche de le faire sans écraser un
autre réglage. Après un changement permanent, reprendre une sauvegarde
de l’état courant avant le changement suivant.

Le changement de luminosité et le retour après un aperçu ont été vérifiés
sur le clavier filaire par relecture indépendante du profil complet. L’effet
fixe appliqué par Go a persisté après une reconnexion ; le profil
d’origine a ensuite été restauré. Les 15 effets n’ont pas tous été
essayés sur le clavier réel. Vitesse et multicolore restent à vérifier
séparément. Pas d’écriture de palette ou de macros.

#### Couper l’accès matériel

- `KEYZ_HID_MODE=read-only ./bin/keyz status` autorise les lectures mais
  refuse `restore`, `brightness`, `effect` et `preview`.
- `KEYZ_HID_MODE=off ./bin/keyz-desktop` ou `KEYZ_HID_MODE=off ./bin/keyz …`
  bloque même la découverte HID. Les profils locaux et `effects` restent
  disponibles. Une valeur inconnue est traitée comme `off` pour le matériel.
- Ces modes ne stoppent pas une commande déjà lancée. Pendant un aperçu, utiliser
  `Ctrl+C` une fois et laisser la relecture et la restauration se terminer
  sans débrancher le clavier. Conserver la sauvegarde si l’état final n’a
  pas pu être relu. Un arrêt forcé ne garantit pas la restauration.

### Profils locaux hors ligne — phase 4

```sh
./bin/keyz profile create Bureau static 60 > bureau.json
./bin/keyz profile import bureau.json > bureau.normalise.json
```

`profile import` valide et réémet le JSON sans chercher de clavier. Ne
pas rediriger la sortie vers le fichier d’entrée. Le [format de profil
local](docs/protocol/local-profile.md) n’est pas une sauvegarde matérielle :
il ne peut ni être passé à `restore`, ni être appliqué au clavier pour
l’instant. L’[import DCT expérimental](docs/protocol/dct-import.md)
peut convertir le profil **Respire** sélectionné dans `profile.dct`
en JSON local, sans USB ; les autres effets sont refusés.

L’[historique local](docs/protocol/local-history.md) conserve les 64
dernières révisions dans un dossier privé. La restauration écrit le JSON
sur la sortie standard et ne change aucun réglage matériel :

```sh
mkdir -m 700 mon-historique
id=$(./bin/keyz profile history save mon-historique bureau.json)
./bin/keyz profile history list mon-historique
(umask 077; ./bin/keyz profile history restore mon-historique "$id" > bureau-restaure.json)
```

### Plans de touches et de macros hors ligne

```sh
./bin/keyz input-plan remap
./bin/keyz input-plan remap reverse
./bin/keyz input-plan macro 2 63:1:0 63:0:100
```

Le remappage décrit Caps Lock → F5 (ou l’inverse) sur deux interfaces
fictives. La macro décrit deux cycles : appui du code Linux 63, puis
relâchement après 100 ms. La sortie JSON décrit le plan ; aucun plan ne
capte de frappe, n’injecte d’événement ni ne modifie le système.

## Diagnostic

`keyz diagnose` rapporte le type de session (`wayland`, `x11`, `tty` ou
`unknown`), un état HID et si la politique logicielle autorise les
écritures. Le JSON ne contient ni chemin, ni profil, ni identité
utilisateur. `candidate` signifie que sysfs a trouvé une seule interface
et que les permissions semblent suffisantes : ni l’identité du clavier ni
l’ouverture du nœud ne sont vérifiées. Les autres états sont `disabled`,
`absent`, `ambiguous`, `permission-denied` et `unavailable`. En mode `off`,
le diagnostic ne parcourt pas sysfs.

Le format du profil est dérivé de l'exécutable officiel 2.0 : lecture/écriture des
128 octets dans le chemin `0x49f7cd`–`0x49f92c`, marqueur `5a a5`,
table des effets à `0x38`–`0x5f` dans le chemin `0x49ea19`–`0x49ea7d`.

## Faits vérifiés et suite

- `Dev/kb/KB.ini` de l’installateur 2.0 confirme `258a:019d` en USB filaire
  et déclare `258a:0150` pour le récepteur, non testé. Le VID/PID filaire est
  partagé par d’autres claviers.
- Le descripteur Linux observé expose `FF02:0002`, avec un rapport Feature
  `0x09` de 520 octets, et une collection `FF00:0001` distincte avec
  les rapports Feature `0x05` et `0x06`. La collection et la taille ne suffisent
  pas à valider la compatibilité des commandes entre modèles.
- L’exécutable officiel appelle `HidD_SetFeature` et `HidD_GetFeature` ; un
  chemin manipule explicitement des rapports `0x09` de 520 octets. La luminosité
  et les effets fixe, respiration, arc-en-ciel et vague ont été testés
  puis restaurés avec vérification par relecture du profil.
- Sur le clavier testé, la seconde page de la matrice Base et de la palette
  répète la première. Voir les [résultats détaillés](docs/retro-engineering.md).
