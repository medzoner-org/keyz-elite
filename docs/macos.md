# Essayer la version macOS

La version macOS est expérimentale et se limite à la ligne de commande. **Elle lit le
clavier et n’y écrit jamais** : son accès USB refuse tout autre envoi que les quatre
demandes de lecture connues. Elle n’a pas encore été essayée avec un vrai clavier, et
aucune version publiée ne la contient.

La CI la compile pour les Mac Apple Silicon et la teste sans clavier. Le programme est
l’artefact `keyz-macos-…` de la dernière
[exécution réussie sur `main`](https://github.com/medzoner-org/keyz-elite/actions/workflows/ci.yml?query=branch%3Amain+event%3Apush+is%3Asuccess),
gardé sept jours et réservé aux personnes connectées à GitHub. Pour le compiler soi-même, il faut
Go et les outils en ligne de commande de Xcode, puis `make cli-macos`, qui crée
`bin/keyz-macos`.

**Ne pas prendre celui d’une autre branche ou d’une pull request :** son code n’est pas
forcément relu, et la commande ci-dessous lève une protection de macOS.

Le programme n’est pas signé par un compte développeur Apple : macOS le bloque s’il
vient d’un navigateur. Dans le dossier où il est décompressé :

```sh
chmod +x keyz-macos
xattr -d com.apple.quarantine keyz-macos   # lève le blocage, pour ce fichier seulement
```

Brancher le clavier avec son câble, interrupteur `WIN/IOS` sur `WIN`, puis :

```sh
./keyz-macos discover      # n’ouvre rien : liste les interfaces de réglage trouvées
./keyz-macos status        # effet et luminosité
./keyz-macos keys status   # touches modifiées
```

Si macOS refuse l’accès, autoriser le Terminal dans **Réglages Système →
Confidentialité et sécurité → Surveillance de l’entrée**, puis le rouvrir. Retirer cette
autorisation après l’essai : elle vaut pour tout ce que le Terminal lance. KEYZ
n’enregistre pas les frappes.

Si une commande ne répond plus, Ctrl + C l’arrête ; débrancher puis rebrancher le clavier
si elle reste bloquée.
