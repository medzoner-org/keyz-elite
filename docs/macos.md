# Essayer la version macOS

La version macOS est expérimentale : une application et une ligne de commande. Comme
sous Windows, elles changent l’effet, la luminosité, les touches et les macros ; l’application
dessine aussi les couleurs par touche. Aucune version publiée ne les contient.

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
sous Linux. L’application a affiché le même éclairage.

Le 31 décembre, `effect`, `brightness` et `restore` ont changé puis remis l’éclairage. Le
même jour, l’application a changé l’effet et la luminosité, les a annulés, a envoyé une
macro sur F9 et remis les touches d’usine, puis a envoyé un dessin par touche et remis
l’éclairage précédent. Des lectures séparées ont retrouvé l’éclairage de départ et les
touches d’usine. `keys apply` et `keys reset` n’ont pas été essayés sur macOS.

Pour changer l’éclairage, fermer d’abord l’application et tout autre logiciel du clavier.
Lancer les commandes une par une et **s’arrêter à la première erreur** :

```sh
avant="avant-$(date +%Y%m%d-%H%M%S).json"    # un nouveau fichier à chaque essai
./keyz-macos backup "$avant"
./keyz-macos effect breathe "$avant"
./keyz-macos restore "$avant"
./keyz-macos brightness 40 "$avant"
./keyz-macos restore "$avant"
./keyz-macos status                         # comme au départ
```

Garder la sauvegarde jusqu’à ce que `status` confirme l’état de départ. `restore` rend tout
le profil sauvegardé, anti-rebond et mise en veille compris.

Un changement n’est accepté que si le clavier est encore dans l’état de la sauvegarde. Un
verrou écarte les autres programmes KEYZ du même utilisateur, mais pas les autres
logiciels. Pendant un changement, le premier Ctrl + C demande le retour à l’éclairage de
départ, qui peut échouer ; un second arrête tout de suite, sans retour. Dans les deux cas,
vérifier avec `status`, puis utiliser `restore` si besoin.

Dans l’application, l’effet et la luminosité s’annulent avec le bouton prévu. **Envoyer des
touches, une macro ou un dessin remplace définitivement ceux du clavier**, que KEYZ ne peut
pas sauvegarder : l’application demande une autorisation, puis une confirmation à chaque
envoi. Les jeux et le récepteur sans fil restent propres à Linux.

Si macOS refuse l’accès, autoriser le Terminal, ou **KEYZ Elite 400**, dans **Réglages Système →
Confidentialité et sécurité → Surveillance de l’entrée**, puis le
rouvrir. Retirer celle du Terminal après l’essai : elle vaut pour tout ce qu’il lance. Celle
de l’application est à redonner après chaque nouvelle version, faute de signature Apple. KEYZ
n’enregistre pas les frappes.

Si une commande ne répond plus, deux Ctrl + C l’arrêtent ; débrancher puis rebrancher le
clavier si elle reste bloquée.
