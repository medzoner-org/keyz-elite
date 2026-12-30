# Essayer la version macOS

La version macOS est expérimentale : une application et une ligne de commande. **Elle lit
le clavier et n’y écrit jamais** : son accès USB refuse tout autre envoi que les quatre
demandes de lecture connues. Elle n’a pas encore été essayée avec un vrai clavier, et
aucune version publiée ne la contient.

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

Ouvrir ensuite **KEYZ Elite 400** et lire l’éclairage du clavier. Les profils locaux et les
macros s’enregistrent sur le disque ; l’application n’envoie rien au clavier. Les
jeux et le récepteur sans fil restent propres à Linux.

Si macOS refuse l’accès, autoriser le Terminal, ou **KEYZ Elite 400**, dans **Réglages Système →
Confidentialité et sécurité → Surveillance de l’entrée**, puis le
rouvrir. Retirer celle du Terminal après l’essai : elle vaut pour tout ce qu’il lance. Celle
de l’application est à redonner après chaque nouvelle version, faute de signature Apple. KEYZ
n’enregistre pas les frappes.

Si une commande ne répond plus, Ctrl + C l’arrête ; débrancher puis rebrancher le clavier
si elle reste bloquée.
