# AppImage local — phase 8 expérimentale

`packaging/build-appimage.sh` assemble les binaires Linux existants
`bin/keyz` et `bin/keyz-desktop`. Il ne les recompile pas, ne les lance pas
et n’installe rien. Utiliser un dossier de sortie existant, accessible en
écriture et sous le contrôle de l’opérateur. Le nom de sortie combine la
version fournie (par exemple `0.3.0~dev1`) et l’architecture ELF commune
aux deux binaires (`x86_64` ou `aarch64`). La version est un libellé de
distribution et doit correspondre aux binaires fournis.

## Préparer l’AppDir sans outil AppImage

Depuis la racine du dépôt :

```sh
packaging/build-appimage.sh --stage-only 0.3.0~dev1 /chemin/vers/sortie
```

Le dossier `.AppDir` contient un `AppRun` exécutable, les deux binaires sous
`usr/bin`, l’entrée de menu avec son icône, le lien `.DirIcon`, la licence
et le README. Les exécutables sont en `0755`, les fichiers de données en
`0644`. Le montage se fait dans un dossier temporaire privé sous la sortie ;
une destination existante, y compris un lien symbolique pendant, est refusée.

## Assembler un AppImage type 2

Outre les outils système Linux (`readelf`, GNU coreutils et utilitaires
shell), fournir deux fichiers locaux :

- un **runtime AppImage type 2 brut** de la même architecture que les
  binaires, sans image SquashFS déjà ajoutée ; le script exige que sa table
  des sections termine le fichier ;
- un exécutable `mksquashfs` compatible avec l’hôte et avec l’option
  `-exit-on-error`.

### Vérifier la provenance avant l’assemblage

La [liste d’approbation versionnée](../packaging/appimage-runtime.sha256)
est la seule source du SHA-256 attendu pour le runtime. **Elle ne contient
actuellement aucune entrée** : `make appimage` échoue volontairement pour
toute architecture tant qu’un runtime n’a pas été examiné.

1. Identifier le runtime brut de la bonne architecture dans
   [AppImage/type2-runtime](https://github.com/AppImage/type2-runtime) et
   relever une référence immuable (commit complet des sources ou identifiant
   de l’asset, pas le tag mobile `continuous` ni une URL `latest`).
2. Vérifier la provenance, par exemple via une attestation ou une empreinte
   upstream signée avec une identité de confiance établie indépendamment,
   ou par reproduction byte à byte à partir de sources et d’une chaîne de
   build vérifiées. La référence immuable seule ne prouve pas l’origine.
   Une empreinte calculée sur le fichier reçu, ou fournie sans preuve
   d’origine, n’est pas une approbation. En l’absence de preuve, s’arrêter à
   l’AppDir.
3. Après revue, ajouter une seule ligne `architecture SHA256` par
   architecture, en hexadécimal minuscule, et documenter en commentaire
   la référence immuable, la source de l’empreinte et la vérification
   réalisée. Ne pas modifier la liste pour faire passer un build.

Pour `mksquashfs`, fournir le SHA-256 d’un exécutable déjà identifié comme
fiable, par exemple extrait d’un paquet de distribution vérifié via son
index signé. L’assembleur vérifie les empreintes des copies privées avant
de les traiter, puis exécute uniquement le packer avec un délai borné. Il ne
vérifie pas lui-même une signature upstream, ne lance jamais le runtime
et n’appelle ni téléchargeur ni `appimagetool`.

### Construire hors ligne

Compiler d’abord les binaires avec le même numéro que l’assemblage, par exemple
`make build VERSION=0.3.0~dev1`. Avec des
binaires déjà prêts, la cible `appimage` ne recompile rien et ne télécharge
rien. Par défaut, la sortie est `bin/` ; `APPIMAGE_OUTPUT` permet de choisir
un répertoire existant distinct. Après approbation du runtime :

```sh
make appimage VERSION=0.3.0~dev1 \
  APPIMAGE_OUTPUT=/chemin/vers/sortie \
  APPIMAGE_RUNTIME=/chemin/vers/runtime-x86_64 \
  APPIMAGE_MKSQUASHFS=/chemin/vers/mksquashfs \
  APPIMAGE_MKSQUASHFS_SHA256="$MKSQUASHFS_SHA256"
```

Le mode direct `packaging/build-appimage.sh --build VERSION DOSSIER RUNTIME
MKSQUASHFS SHA256_MKSQUASHFS` n’accepte plus de SHA-256 du runtime en argument.
Le script ajoute le SquashFS au runtime, puis crée le fichier `.AppImage`
exécutable par lien physique sur le même système de fichiers, sans écrasement.
Choisir un système de fichiers qui prend en charge les liens physiques.
Le lancement par défaut ouvre le desktop ; le premier argument `--cli`
sélectionne la CLI et transmet les arguments restants.

## Dépendances et validation

Comme pour le [paquet Debian](../packaging/build-deb.sh), le desktop Wails
utilise **GTK 3** et **WebKitGTK 4.1**. L’AppImage ne les embarque pas :
l’hôte doit fournir `libgtk-3.so.0`, `libwebkit2gtk-4.1.so.0` et leurs
dépendances, ainsi qu’une glibc compatible avec les binaires. Une session
graphique est nécessaire pour le desktop. Selon le runtime, le lancement
monté peut aussi nécessiter FUSE. Aucun service, aucune règle udev et
aucune permission de périphérique ne sont installés ; aucune compatibilité
entre distributions n’est revendiquée.

Le workflow de validation packaging, distinct de la publication, teste
le refus sans approbation, les contrôles d’intégrité et de format, les
collisions, l’assemblage SquashFS et l’extraction. Il utilise un ELF
synthétique marqué type 2, jamais lancé comme AppImage et approuvé
uniquement dans un dossier de test jetable. Pour reproduire ces tests
localement avec un compilateur C, `desktop-file-validate` et des outils
SquashFS de confiance :

```sh
sh packaging/test-appimage.sh /usr/bin/mksquashfs /usr/bin/unsquashfs
```

Cette fixture ne démontre ni le démarrage de l’AppImage finale, ni le
montage FUSE, ni la portabilité. Aucun runtime de distribution n’est
approuvé ni utilisé dans ces tests.

### Validation locale de l’image finale après approbation

Utiliser un hôte Linux cible non privilégié, sans clavier à tester ni
modification de ses permissions. Préparer l’AppDir et assembler l’image dans
un répertoire privé selon les commandes ci-dessus, à partir des **mêmes
binaires vérifiés**. Relever leur révision et leur SHA-256, ainsi que l’OS,
l’architecture et les versions des outils. Dans les commandes suivantes,
`APPDIR`, `APPIMAGE` et `RUNTIME` désignent les chemins absolus vers l’AppDir
de référence, l’image assemblée et la copie vérifiée du runtime approuvé.
Exécuter les contrôles depuis un shell POSIX et arrêter au premier échec :

```sh
set -eu
umask 077
smoke=$(mktemp -d)
sha256sum -- "$RUNTIME" "$APPIMAGE" "$APPDIR/usr/bin/keyz" "$APPDIR/usr/bin/keyz-desktop"
offset=$(stat -c %s -- "$RUNTIME")
cmp -n "$offset" -- "$RUNTIME" "$APPIMAGE"
timeout -k 5s 120s unsquashfs -processors 2 -offset "$offset" -d "$smoke/extracted" "$APPIMAGE"
diff -r --no-dereference -- "$APPDIR" "$smoke/extracted"
test -x "$smoke/extracted/AppRun"
test -x "$smoke/extracted/usr/bin/keyz"
test -x "$smoke/extracted/usr/bin/keyz-desktop"
test "$(readlink -- "$smoke/extracted/.DirIcon")" = keyz-elite-400.svg
desktop-file-validate "$smoke/extracted/keyz-elite-400.desktop" \
  "$smoke/extracted/usr/share/applications/keyz-elite-400.desktop"
```

Cette extraction utilise un `unsquashfs` de confiance, sans exécuter le
runtime ni dépendre de FUSE. Préparer ensuite un profil jetable et tester
la CLI de l’AppDir extrait :

```sh
mkdir -- "$smoke/home" "$smoke/config" "$smoke/data" "$smoke/cache" "$smoke/state" "$smoke/tmp"
export HOME="$smoke/home" XDG_CONFIG_HOME="$smoke/config" XDG_DATA_HOME="$smoke/data"
export XDG_CACHE_HOME="$smoke/cache" XDG_STATE_HOME="$smoke/state" TMPDIR="$smoke/tmp"
export KEYZ_HID_MODE=off GIO_USE_VFS=local
unset APPIMAGE_EXTRACT_AND_RUN TARGET_APPIMAGE FUSERMOUNT_PROG
timeout -k 5s 30s "$smoke/extracted/AppRun" --cli diagnose > "$smoke/cli-extracted.json"
jq -e '.hid == "disabled" and .writes_allowed_by_policy == false' "$smoke/cli-extracted.json"
```

Dans une session graphique de test, lancer
`timeout -k 5s 60s "$smoke/extracted/AppRun" > "$smoke/desktop-extracted.log" 2>&1`.
Attendre la fenêtre **KEYZ Elite 400**, vérifier que le contenu et le bandeau
**Offline demo** s’affichent, puis fermer la fenêtre et vérifier que le
programme se termine avec un code nul. Sous X11, `xwininfo -name "KEYZ Elite 400"`
permet de vérifier `Map State: IsViewable` sur un affichage jetable ; ce seul
critère ne valide pas le rendu du contenu.

Tester **séparément** le montage FUSE de l’image approuvée. Depuis une
première console du compte de test, lancer
`timeout -s INT -k 5s 60s "$APPIMAGE" --appimage-mount`, puis relever le
chemin imprimé. Tant que la commande reste active, vérifier depuis une
seconde console du même compte, avec `mount` défini au chemin imprimé et
`smoke` au même répertoire privé :

```sh
test -x "$mount/AppRun"
findmnt -rn -M "$mount" -o FSTYPE | grep -Eq '^fuse([.]|$)'
cmp -- "$smoke/extracted/AppRun" "$mount/AppRun"
```

Arrêter la commande de montage avec Ctrl-C et vérifier que
`findmnt -rn -M "$mount"` ne trouve plus le point de montage. Ne pas supprimer
le répertoire de test tant qu’un montage subsiste. Dans le premier shell,
tester ensuite le lancement normal, sans repli extraction :

```sh
timeout -k 5s 30s "$APPIMAGE" --cli diagnose > "$smoke/cli-fuse.json"
jq -e '.hid == "disabled" and .writes_allowed_by_policy == false' "$smoke/cli-fuse.json"
```

Si le montage et la CLI passent, répéter le contrôle graphique avec
`timeout -k 5s 60s "$APPIMAGE" > "$smoke/desktop-fuse.log" 2>&1`. Consigner les
résultats séparément (extraction, CLI et desktop extraits, montage et
démontage, CLI et desktop via FUSE). Si FUSE est indisponible sur l’hôte,
garder le résultat FUSE bloqué et les preuves des contrôles extraits.

### État de la validation amd64

- Le paquet Debian construit depuis `713fa16` a été extrait sans installation.
  Son entrée de menu passe `desktop-file-validate` et sa CLI renvoie
  `"hid":"disabled"` avec `KEYZ_HID_MODE=off`. L’AppDir préparé depuis ces
  mêmes binaires passe le même contrôle CLI via `AppRun --cli diagnose`.
- Sur `5bc1c16`, le test d’assemblage et d’extraction SquashFS passe avec
  le runtime synthétique (`squashfs-tools` `1:4.7.5-1`).
- L’AppDir préparé depuis les binaires locaux existants (`go version -m` :
  `e7a70f12627be2844a6fa7f0584ae85c5aacbd49`, `vcs.modified=true`) passe
  `desktop-file-validate` et la CLI renvoie `"hid":"disabled"` et
  `"writes_allowed_by_policy":false`. Le desktop a ouvert une fenêtre
  visible `KEYZ Elite 400` sous Xvfb ; AT-SPI expose les libellés
  `Offline planning` et `AZERTY keyboard diagram` et le processus s’est
  arrêté proprement après SIGTERM. Le rendu visuel n’a pas été inspecté et
  ces binaires ne représentent pas un build vérifié de `5bc1c16`.
- Un nouveau paquet Debian amd64 et son AppDir ont été construits depuis
  `c62f7f3` (`vcs.modified=false` pour chaque binaire). Sans installation,
  l’entrée de menu Debian passe `desktop-file-validate` et la CLI des deux
  formats confirme le mode HID désactivé et les écritures interdites.
  Le desktop de l’AppDir a ouvert une fenêtre visible sous Xvfb et exposé
  les libellés attendus via AT-SPI. C’est un test de démarrage, pas une
  vérification du rendu ni un essai du montage FUSE de l’AppImage finale.

#### Provenance du candidat upstream `657374641`

- [`runtime-x86_64`, asset `657374641`](https://api.github.com/repos/AppImage/type2-runtime/releases/assets/657374641) :
  944632 octets, ELF type 2 brut, SHA-256 observé
  `617aa77314d57c8b8e4fae9c3f0b35af7b30d5529cb69e98f64f92510ed98a46`,
  conforme à l’empreinte de l’API GitHub. Les métadonnées de la release
  `continuous` (`417724209`), le
  [run `39320578745`](https://github.com/AppImage/type2-runtime/actions/runs/39320578745)
  et le lien `commit/fedfad5` présent dans l’ELF désignent le commit
  [`fedfad51acc2860b2916a1eef32ba4a500ff31ef`](https://github.com/AppImage/type2-runtime/tree/fedfad51acc2860b2916a1eef32ba4a500ff31ef),
  que GitHub indique non signé. Le workflow utilise `secrets.SIGNING_KEY`
  et joint sa propre clé publique à la release.
- GnuPG valide la signature détachée de l’asset `657374763` (19 octobre 2026,
  20:36:16 UTC) avec la clé `570C77ACEA40C0F1B758902CBF96CCA56490F695`
  (`AppImage type 2 runtime <type2-runtime@appimage.org>`). La clé de
  l’asset `657374839` est identique à `signing-pubkey.asc` dans le commit.
  GnuPG indique `VALIDSIG` et `TRUST_UNDEFINED` dans un trousseau neuf.
- La recherche d’attestation GitHub par SHA-256 renvoie HTTP 404, y compris
  via `gh attestation verify` avec le dépôt, le workflow et le commit
  attendus. La recherche WKD de `type2-runtime@appimage.org` n’a fourni
  aucune clé (nom `openpgpkey.appimage.org` non résolu, accès direct
  `appimage.org` HTTP 403) ; `keys.openpgp.org` renvoie HTTP 404 par
  empreinte. La [PR Dashpay #2132](https://github.com/dashpay/dashpay-desktop/pull/2132)
  cite la même clé pour une autre version et mentionne le digest du
  candidat comme cas de rejet : elle ne documente pas de vérification
  indépendante de l’identité de signature. Le [miroir WinpodX](https://github.com/kernalix7/winpodx/releases/tag/appimage-runtime-fedfad51)
  publie le même SHA-256 pour son asset `906034747`. Ses notes de sources
  indiquent que les dépendances statiques sont reconstituées sans verrou
  APK exact ; aucune reproduction octet pour octet n’y est établie.

Pour reproduire la vérification des octets et de la signature sans lancer
le candidat, télécharger par identifiant et utiliser un trousseau jetable :

```sh
set -eu
umask 077
evidence=$(mktemp -d)
repo=AppImage/type2-runtime
assets="https://api.github.com/repos/$repo/releases/assets"
curl -fsSL --max-time 60 -H 'Accept: application/octet-stream' "$assets/657374641" -o "$evidence/runtime"
curl -fsSL --max-time 60 -H 'Accept: application/octet-stream' "$assets/657374763" -o "$evidence/runtime.sig"
curl -fsSL --max-time 60 -H 'Accept: application/octet-stream' "$assets/657374839" -o "$evidence/signing-pubkey.asc"
(
  cd -- "$evidence"
  printf '%s  %s\n' \
    617aa77314d57c8b8e4fae9c3f0b35af7b30d5529cb69e98f64f92510ed98a46 runtime \
    4c38bbfd3c8fe7b43cd37483544e5aa682b5932674d89e53fcccd2d3fc3a8f12 runtime.sig \
    db8b615eb5bbf5e8418d52906b4a492960926370e2c5041ad6acaccda56ef0c6 signing-pubkey.asc |
    sha256sum --check
)
mkdir -- "$evidence/gnupg"
gpg --no-options --homedir "$evidence/gnupg" --batch --import "$evidence/signing-pubkey.asc"
gpg --no-options --homedir "$evidence/gnupg" --batch --no-auto-key-retrieve --status-fd 1 \
  --verify "$evidence/runtime.sig" "$evidence/runtime"
gh attestation verify "$evidence/runtime" --repo "$repo" \
  --signer-workflow "$repo/.github/workflows/build.yaml" \
  --source-digest fedfad51acc2860b2916a1eef32ba4a500ff31ef
```

**Le candidat reste non approuvé.** La liste versionnée reste vide. Ce
runtime n’a été ni assemblé ni exécuté ; les contrôles sur l’image finale,
dont FUSE, sont bloqués tant qu’une preuve de provenance conforme n’est pas
vérifiée.
