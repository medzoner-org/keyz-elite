# Essayer la version macOS

La version macOS est expérimentale : une application et une ligne de commande. L’application lit
seulement le clavier. La ligne de commande change aussi l’effet et la luminosité, avec
sauvegarde et relecture. **Aucune ne touche aux touches, aux macros ni aux couleurs par
touche** : l’accès USB refuse ces envois. Aucune version publiée ne la contient.

La CI la compile pour les Mac Apple Silicon (macOS 13 ou plus récent), la teste sans
clavier et ouvre l’application. Les deux programmes sont dans l’artefact `keyz-macos-…` de
la dernière
[exécution réussie sur `main`](https://github.com/medzoner-org/keyz-elite/actions/workflows/ci.yml?query=branch%3Amain+event%3Apush+is%3Asuccess),
gardé sept jours et réservé aux personnes connectées à GitHub. Pour le compiler soi-même, il faut
Go, Node et les outils en ligne de commande de Xcode, puis
`make deps cli-macos desktop-macos`, qui crée `bin/keyz-macos` et `bin/KEYZ Elite 400.app`.

**Ne pas prendre celui d’une autre branche ou d’une pull request :** son code n’est pas
forcément relu, et la commande ci-dessous lève une protection de macOS.

Les programmes ne sont pas signés par un compte développeur Apple : macOS les bloque s’ils
viennent d’un navigateur. Dans le dossier où l’artefact est décompressé :

```sh
ditto -x -k keyz-desktop-macos.zip .
chmod +x keyz-macos
# lève le blocage, pour ces deux programmes seulement
xattr -dr com.apple.quarantine keyz-macos "KEYZ Elite 400.app"
```

Brancher le clavier avec son câble, interrupteur `WIN/IOS` sur `WIN`, puis :

```sh
./keyz-macos discover      # n’ouvre rien : liste les interfaces de réglage trouvées
./keyz-macos status        # effet et luminosité
./keyz-macos keys status   # touches modifiées
```

Le 30 décembre 2026, ces trois commandes ont lu un vrai clavier sur un Mac M5 Pro, après
l’autorisation décrite plus bas : `static` à 100 %, touches d’usine, aucune macro, comme
sous Linux. L’application et les changements d’éclairage restent à essayer.

Pour changer l’éclairage, fermer d’abord l’application :

```sh
./keyz-macos backup avant.json              # à garder jusqu’à la fin de l’essai
./keyz-macos effect breathe avant.json
./keyz-macos restore avant.json
./keyz-macos brightness 40 avant.json
./keyz-macos restore avant.json
./keyz-macos status                         # comme au départ
```

Un changement n’est accepté que si le clavier est encore dans l’état de la sauvegarde. Un
seul programme KEYZ accède au clavier à la fois. Le premier Ctrl + C remet l’éclairage de
départ ; un second arrête tout de suite, sans le remettre : utiliser alors `restore`.

Ouvrir ensuite **KEYZ Elite 400** et lire l’éclairage du clavier. Les profils locaux et les
macros s’enregistrent sur le disque ; l’application n’envoie rien au clavier. Les
jeux et le récepteur sans fil restent propres à Linux.

Si macOS refuse l’accès, autoriser le Terminal, ou **KEYZ Elite 400**, dans **Réglages Système →
Confidentialité et sécurité → Surveillance de l’entrée**, puis le
rouvrir. Retirer celle du Terminal après l’essai : elle vaut pour tout ce qu’il lance. Celle
de l’application est à redonner après chaque nouvelle version, faute de signature Apple. KEYZ
n’enregistre pas les frappes.

Si une commande ne répond plus, deux Ctrl + C l’arrêtent ; débrancher puis rebrancher le
clavier si elle reste bloquée.
