# Contrat filaire de référence

Portée : KEYZ Elite 400 filaire, `258a:019d`, interface USB 1, collection
`FF02:0002`. Les [notes de recherche](../retro-engineering.md) distinguent
les observations matérielles des hypothèses issues du logiciel Windows.
Le [profil local hors ligne](local-profile.md) utilise un autre format et
ne remplace pas une sauvegarde matérielle.
L’[import DCT expérimental](dct-import.md) produit uniquement ce format local.

Rapport Feature `09`, 520 octets identifiant inclus. Une lecture envoie
l'en-tête par SET_FEATURE puis récupère la réponse par GET_FEATURE.
Vérifier l'en-tête et la taille réellement renvoyée, sans compléter les
réponses courtes avec des zéros.

| Bloc | En-tête ou commande | Contrat constaté |
| --- | --- | --- |
| Identité | `09 82 01 00 01 00 06 00` | Préfixe de réponse : en-tête puis `06 00 00 00 00 40`. |
| Profil | `09 84 00 00 01 00 80 00` | 128 octets après l'en-tête, fin `5a a5`. |
| Écriture profil | `09 04 00 00 01 00 80 00` | Bloc entier, relecture obligatoire. |
| Matrice / palette | `83` / `8a` | Préfixes de 252 octets seulement, pas de restauration. |
| RGB par touche | `86` | Réponses instables ; exclu des écritures. |

Décalages relatifs au profil : `0x09 = 0`, effet à `0x0a`, marqueurs
`ff ff` à `0x38`. Luminosité à `0x3a + 2 × (effet − 1)`, valeur brute
0 à 20 par pas de 4, multipliée par 5 pour obtenir le pourcentage.
Les effets ordinaires ont les identifiants 1–5, 7–13 et 15–17.

`keyz animation` lit le profil sans écrire de réglages et examine l’octet
qui suit la luminosité de l’effet actif. D’après le pilote, le quartet
haut est un palier de vitesse (0 à 5) et le bas vaut 0 (désactivé) ou 7
(multicolore). Pour toute autre combinaison, `recognized` vaut `false` :
seul `raw` est alors interprétable. Cette lecture expérimentale ne prouve
pas que l’effet actif utilise ces réglages. Le contrat de `keyz status`
est inchangé.

Sur le clavier filaire, deux aperçus expérimentaux de cinq secondes ont
validé Neon Stream (effet 11) : `0x17 → 0x57` accélère l’animation et
`0x17 → 0x10` désactive le multicolore à vitesse inchangée. L’utilisateur
a confirmé les deux changements visuellement. Le profil de 128 octets
a été restauré et relu à l’identique après chaque aperçu. Les autres
effets et la persistance après reconnexion ne sont pas validés.

La CLI propose `keyz preview-speed 5 BACKUP` et
`keyz preview-colorful off BACKUP` pour cinq secondes. Ces commandes
exigent un profil de référence identique au clavier, Neon Stream actif et
un octet reconnu avec une vitesse initiale de 1 à 5. Chaque aperçu ne modifie
qu’un quartet de cet octet et réutilise la restauration vérifiée du moteur.
Les deux commandes Go ont été validées sur le clavier filaire avec une
relecture Python indépendante des 128 octets après chacune. Un premier
essai avait rencontré un timeout USB : le second aperçu n’a alors pas été
lancé et la relecture après reconnexion a retrouvé le profil initial.
Il n’existe pas de commande d’application permanente. Ne pas débrancher le
clavier ni forcer l’arrêt du processus : la restauration automatique peut
échouer. `keyz restore BACKUP` refuse les différences d’animation ; sans
journal persistant de l’aperçu, il ne peut pas les attribuer à celui-ci.
Conserver la sauvegarde et ne pas réessayer à l’aveugle si le moteur ne
confirme pas la restauration.

## Vecteurs de parité

[`testdata/hid-v1.json`](../../testdata/hid-v1.json) contient une réponse
d'identification et un profil fictif en huit lignes de 16 octets hexadécimaux.
Concaténer les lignes après `profile_header`. Chaque changement attendu
est une paire `[offset, valeur]` décimale appliquée **séparément** au profil
initial, sans l'en-tête. Comparer les 128 octets puis le préfixe `write_header`.
L’objet `backup` représente ce même profil au format de sauvegarde v1 ;
les tests Go vérifient sa lecture.
Ce jeu de test n'est **jamais** destiné à être envoyé à un clavier.
