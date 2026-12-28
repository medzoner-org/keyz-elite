# Import DCT expérimental hors ligne

```sh
(umask 077; keyz profile import-dct Exemple profile.dct > profil-local.json)
```

Le nom du fichier de sortie doit être distinct de la source : la redirection
du shell tronque son fichier avant de démarrer KEYZ. La commande ouvre la source
en lecture seule et émet sur la sortie standard un seul document [profil
local v1](local-profile.md) ou, en cas de refus, laisse cette sortie vide et
écrit un diagnostic sur la sortie d’erreur (code 1).
Si le fichier de sortie existe déjà, vérifier ses permissions avant de le
passer à `keyz profile import` : cette commande refuse les fichiers modifiables
par le groupe ou les autres utilisateurs.

## Périmètre démontré

La structure et les offsets viennent des [essais hors ligne du
configurateur 2.0](../retro-engineering.md). Les décalages ci-dessous sont
relatifs au début d’un enregistrement, sauf indication contraire.

| Élément | Règle d’import et preuve |
| --- | --- |
| Conteneur `profile.dct` | Un identifiant de sélection LE32 à l’offset 0 du fichier, puis 1 à 256 enregistrements de `0x34d4` octets (256 est une borne du lecteur). Chaque enregistrement commence par `45 12 aa fc`, puis son identifiant LE32. L’essai à deux profils a confirmé cette taille et la sélection du second par identifiant. |
| Sélection | Les identifiants doivent être distincts et non nuls. L’identifiant d’en-tête doit désigner exactement un enregistrement : aucun repli sur le premier profil. |
| `effect` | L’octet `+0x243c` égal à `1` est **Respire**. Les essais différentiels l’identifient, et le rapprochement avec le mode 2 décrit dans les notes donne le nom `breathe` du profil local. |
| `level` | Pour Respire, `+0x2fac` ouvre le deuxième groupe. L’éditeur et le vecteur `01 02 00` isolent l’indice de luminosité à `+0x2fad`. La table de conversion du logiciel officiel donne `indice × 4` en valeur brute et le [contrat de référence](README.md) `valeur brute × 5` en pourcentage. Les indices 0 à 5 donnent donc 0, 20, 40, 60, 80 et 100 %. |
| `name` | Fourni explicitement et validé selon le contrat v1. Aucun champ de nom DCT n’est interprété. |

Le vecteur synthétique à deux profils, dont le second est sélectionné et
contient `01 02 00` pour Respire, produit :

```json
{"format":"keyz-local-profile-v1","version":1,"name":"Exemple","effect":"breathe","level":40}
```

## Refus et ambiguïtés

- Une taille incorrecte, une signature absente, une sélection ambiguë, un
  palier hors plage ou un mode autre que Respire entraîne un refus. Le fichier
  doit être ordinaire ; un lien symbolique en position finale est refusé.
- Le groupe d’éclairage est commun aux effets ordinaires, mais les notes
  n’établissent pas l’usage de tous les champs pour chacun d’eux. Le vecteur
  Fixed_on démontre une couleur, pas la luminosité de cet effet. Les indices
  masqués, inconnus, Self-define et OFF ne donnent pas de profil local v1.
- La projection ne conserve ni vitesse, Colorful, palettes, affectations,
  macros, identifiants d’origine ni les autres profils. `mac.dct` n’est pas
  une entrée d’import et aucune correspondance K → touche n’est supposée.

Le résultat est un profil local et ne constitue pas une sauvegarde du
clavier. La commande ne recherche aucun appareil. Les tests ne lisent que
des fichiers temporaires synthétiques :

```sh
go test ./internal/dct ./cmd/cli
```
