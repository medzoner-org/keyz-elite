# Essayer la version macOS

La version macOS est expérimentale et réservée aux Mac Apple Silicon, à partir de
macOS 13. Un seul fichier, `keyz-elite-400_…_macos_arm64.zip`, contient l’application
**KEYZ Elite 400** et la ligne de commande `keyz`. Comme sous Windows, elles changent
l’effet, la luminosité, les touches et les macros ; l’application dessine aussi les
couleurs par touche. Les jeux et le récepteur sans fil restent propres à Linux.

## Obtenir l’application

Hors d’une version publiée, la CI compile l’application, la teste sans clavier et la garde
sept jours pour les personnes connectées à GitHub : prendre l’artefact `keyz-macos-…` de la
dernière
[exécution réussie sur `main`](https://github.com/medzoner-org/keyz-elite/actions/workflows/ci.yml?query=branch%3Amain+event%3Apush+is%3Asuccess).
**Ne pas prendre celui d’une autre branche ou d’une pull request :** son code n’est pas
forcément relu.

Pour la compiler, il faut Go, Node et les outils en ligne de commande de Xcode, puis
`make deps desktop-macos` ; le résultat est dans `bin/macos`.

Le fichier `.sha256` permet de vérifier le téléchargement :

```sh
shasum -a 256 -c keyz-elite-400_*_macos_arm64.zip.sha256
```

## Ouvrir l’application

Décompresser le fichier et déplacer l’application dans **Applications**. Elle n’est pas
signée par un compte développeur Apple : macOS refuse la première ouverture. Aller alors
dans **Réglages Système → Confidentialité et sécurité** et choisir **Ouvrir quand même**.
Dans le Terminal, cette commande a le même but, pour cette application seulement :

```sh
xattr -dr com.apple.quarantine "/Applications/KEYZ Elite 400.app"
```

Brancher le clavier avec son câble, interrupteur `WIN/IOS` sur `WIN`, et lire l’éclairage.
macOS demande d’autoriser KEYZ dans **Confidentialité et sécurité → Surveillance de
l’entrée** ; le rouvrir ensuite. KEYZ n’enregistre pas les frappes.

**Après une mise à jour**, l’ancienne autorisation ne vaut plus, même si elle semble encore
active. Fermer KEYZ, l’effacer avec cette commande, puis autoriser de nouveau :

```sh
tccutil reset ListenEvent io.github.medzoner-org.keyz-elite
```

L’effet et la luminosité s’annulent avec le bouton prévu. **Envoyer des touches, une macro
ou un dessin remplace définitivement ceux du clavier**, que KEYZ ne peut pas sauvegarder :
l’application demande une autorisation, puis une confirmation à chaque envoi.

Pour désinstaller, mettre l’application à la corbeille. Les sauvegardes, les profils et les
macros restent dans `~/Library/Application Support/keyz-elite-400`.

## Ligne de commande

C’est alors le Terminal qui doit avoir l’autorisation **Surveillance de l’entrée**. La lui
retirer après usage : elle vaut pour tout ce qu’il lance. Fermer d’abord l’application et
tout autre logiciel du clavier, lancer les commandes une par une et **s’arrêter à la première
erreur** :

```sh
alias keyz="'/Applications/KEYZ Elite 400.app/Contents/MacOS/keyz'"
avant="avant-$(date +%Y%m%d-%H%M%S).json"    # un nouveau fichier à chaque essai
keyz status
keyz keys status
keyz backup "$avant"
keyz effect breathe "$avant"
keyz restore "$avant"
keyz status                                 # comme au départ
```

Garder la sauvegarde jusqu’à ce que `restore` ait réussi : `status` ne montre que l’effet et la
luminosité. `restore` peut aussi remettre l’anti-rebond et la mise en veille sauvegardés, mais
refuse de les changer en même temps que l’éclairage.

Un changement n’est accepté que si le clavier est encore dans l’état de la sauvegarde. Un
verrou écarte les autres programmes KEYZ du même utilisateur, mais pas les autres
logiciels. Pendant un changement, le premier Ctrl + C demande le retour à l’éclairage de
départ, qui peut échouer ; un second arrête tout de suite, sans retour. Dans les deux cas,
vérifier avec `status`, puis utiliser `restore` si besoin.

Si une commande ne répond plus, deux Ctrl + C l’arrêtent ; débrancher puis rebrancher le
clavier si elle reste bloquée.

## Essais sur le clavier

Les 30 et 31 décembre 2026, un utilisateur a essayé cette version avec un clavier branché à
un Mac M5 Pro :

- **Ligne de commande :** lecture de l’éclairage et des touches, `effect`, `brightness` et
  `restore`.
- **Application :** effet et luminosité puis annulation, macro sur F9 puis retour aux touches
  d’usine, dessin par touche puis retour à l’éclairage précédent.

Des lectures séparées ont retrouvé l’éclairage de départ et les touches d’usine.
`keyz keys apply` et `keyz keys reset` n’ont pas été essayés sur macOS.
