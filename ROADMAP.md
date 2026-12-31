# KEYZ Elite 400 — feuille de route

État au 31 décembre 2026, avec la `v0.13.0`. Les essais matériels cités portent
sur **un seul clavier filaire**.

## Livré

| Version | Contenu |
| --- | --- |
| `0.3.0` | CLI Go et application de bureau, effets avec sauvegarde et annulation, profils et historique locaux, paquet Debian amd64. |
| `0.4.0` | Touches, macros et couleurs par touche enregistrées dans le clavier, luminosité depuis le bureau, lecture par le dongle, veille et anti-rebond, règle udev facultative. |
| `0.5.0` | Schéma complet du clavier, peinture en glissant, éclairage par jeu Steam en ligne de commande. |
| `0.6.0` | Écran **Steam games**, service utilisateur facultatif, page **About**, `keyz version`. |
| `0.7.0` | Effets et luminosité sans option de lancement, bouton **Keep the current lighting**. |
| `0.8.0` | Dépôt public. Prototype Python retiré ([ADR 0002](docs/adr/0002-migration.md)), import DCT porté dans `keyz profile import-dct`. |
| `0.9.0` | **Rupture :** `keyz sleep` retirée. Relecture automatique après un délai USB dépassé, README français réécrit, les 15 effets essayés sur le clavier. |
| `0.10.0` | Application de bureau en français et en anglais, icône du lanceur et de la fenêtre. |
| `0.11.0` | Première version Windows, expérimentale : effets, luminosité, installateur. `keyz restore` annule ensemble un effet et une luminosité. |
| `0.12.0` | **Rupture :** `KEYZ_DESKTOP_APPLY` remplacée par une autorisation dans l’application. Sous Windows : profils locaux, touches, macros et couleurs par touche. |
| `0.13.0` | Première version macOS, expérimentale, pour les Mac Apple Silicon : éclairage, couleurs par touche, touches, macros et profils locaux. |

Détail dans les
[notes de version](https://github.com/medzoner-org/keyz-elite/releases).
Les versions antérieures à la `0.8.0` datent d’avant l’ouverture du dépôt et n’y
figurent pas.

## À faire avant la 1.0

| Sujet | État | Reste à faire |
| --- | --- | --- |
| Éclairage par jeu | [Validé avec deux jeux](docs/games.md#hardware-trial) sous Proton, Steam en Flatpak, avec un effet ou une luminosité | Essayer sur le clavier un jeu natif, une reprise après incident et un changement pendant la partie. |
| Effets | [Les 15 effets essayés](docs/retro-engineering.md#essai-des-effets-et-du-hub-usb) sur le clavier ; `static` conservé après débranchement du câble | Vérifier la conservation après une coupure complète, batterie comprise. |
| Import DCT | Testé avec des fichiers synthétiques, effet **Respire** uniquement | Essayer un vrai `profile.dct`. |
| Anti-rebond | Réglage enregistré, effet non établi | Le mesurer, ou retirer la commande. |
| Récupération | Testée sur clavier simulé, restauration simple validée sur le clavier | Vérifier sur le clavier la procédure complète décrite dans la documentation. |
| Windows | Éclairage, touches, macros et profils essayés sous Windows 11, publiés à titre expérimental | Ligne de commande (`make cli-windows`) : lecture, sauvegarde, luminosité, effet et retour exact au réglage de départ, dans une machine virtuelle avec le vrai clavier. Application (`make desktop-windows`) : effet, luminosité, annulation et « garder ce réglage » confirmés sur le clavier. Icône et installateur contrôlés en CI et essayés à la main (`make installer-windows`). Profils locaux : export, import, annulation et suppression essayés à la main, sans clavier. Une touche changée, une macro et le retour aux touches d’usine confirmés sur le clavier depuis l’application, après autorisation ; `keyz keys apply` et `reset` testés avec un clavier simulé seulement. Envoi d’un dessin par touche et retour à l’éclairage précédent confirmés sur le clavier depuis l’application. |
| macOS | [Publié à titre expérimental](docs/macos.md) : lecture, effet, luminosité, macro, touches d’usine, dessin par touche et retour à l’éclairage précédent confirmés sur le clavier | `keyz keys apply` et `reset` non essayés sur macOS. Ne bloque pas la `1.0`. |

La `1.0.0` demande que les parcours publics soient documentés et validés sur le
clavier, procédure de récupération comprise.

## Bloqué ou écarté

| Sujet | Raison |
| --- | --- |
| AppImage | [Provenance du runtime](docs/appimage.md) non établie. Aucun fichier distribué. |
| Écriture par le dongle, Bluetooth | Aucune preuve propre au 400. Le dongle reste en lecture seule ; seul le profil y est relu. |
| Remappage par Linux ([ADR 0003](docs/adr/0003-linux-keymap.md)) | Annulation non sûre avec une touche maintenue. `keyz keys` remappe dans le clavier. |
| Sauvegarde des couleurs par touche et de toutes les touches | Le clavier ne permet pas de tout relire. Leur perte doit être acceptée avant l’envoi. |
| Palette, vitesse et multicolore permanents | Palette non relisible en entier ; vitesse et multicolore disponibles en aperçu de cinq secondes. |
| Mise en veille | [Valeur enregistrée, aucun effet constaté](docs/protocol/receiver.md#veille-et-anti-rebond) avec ou sans dongle. Commande retirée dans la `0.9.0`. |
| Audio réactif | Simulation seulement. Pas de micro ni de capture audio. |
| Firmware | Ni mise à jour, ni modification. |
| Écran LCD et GIF du 450 WB, autres modèles | Hors périmètre tant qu’aucun équipement correspondant n’est confirmé sur le 400. |

## Règles pour toute nouvelle écriture

1. Tester d’abord sur un clavier simulé, y compris échecs, interruption et
   changement concurrent.
2. Sauvegarder avant, relire après. Si la sauvegarde complète est impossible,
   faire accepter la perte explicitement.
3. Valider ensuite sur le clavier réel, un seul client à la fois.
4. Ne rien activer d’office : ni service, ni permission, ni écriture au démarrage.

Les observations matérielles sont dans les
[notes de rétrodéveloppement](docs/retro-engineering.md).

## Versionnement

SemVer, tags `vMAJEUR.MINEUR.CORRECTIF`. Avant 1.0, signaler les ruptures
dans les notes de version et incrémenter la version mineure. Après 1.0,
une rupture du contrat public requiert une version majeure. Les formats
sur disque évoluent indépendamment : lecteur compatible avant nouveau
producteur, conservation de l'original, migration et retour arrière testés.
