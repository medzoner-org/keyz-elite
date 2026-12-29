# Profil local hors ligne — format v1

Le codec dans [`internal/localprofile`](../../internal/localprofile/localprofile.go)
est indépendant du stockage, de l'interface et du matériel. La CLI et le
bureau l'utilisent tel quel. Le format décrit ici est **distinct**
de la sauvegarde matérielle v1 (`keyz-filaire-profile-v1`, champ `profile_hex`,
128 octets de profil) : les deux documents ne sont jamais interchangeables.

## Document

```json
{"format":"keyz-local-profile-v1","version":1,"name":"bureau","effect":"static","level":80}
```

| Champ | Type | Obligatoire | Contrat |
| --- | --- | --- | --- |
| `format` | chaîne | oui | `keyz-local-profile-v1` exactement. Toute autre valeur est refusée, dont la sauvegarde matérielle. |
| `version` | entier | oui | `1` exactement. Absente ou inconnue : refus, jamais de devinette ni de migration silencieuse. |
| `name` | chaîne | oui | 1 à 32 octets UTF-8 valides, sans caractère de contrôle, de format Unicode ni séparateur de ligne ou de paragraphe ; sans espace en début ou fin. |
| `effect` | chaîne | oui | Nom d’un des 15 effets pris en charge, table de `keyz.Effects()` (`static`, `breathe`, `rainbow`, `flash-away`, `raindrops`, `ripples`, `stars`, `shadow`, `snake`, `neon-stream`, `reaction`, `sine-wave`, `windmill`, `waterfall`, `blossoming`). |
| `level` | entier | oui | Palier de luminosité `0`, `20`, `40`, `60`, `80` ou `100` (pourcentage). |

Cinq clés attendues : un champ absent, `null`, inconnu ou dupliqué est refusé. La taille
totale est bornée à 1024 octets à l’import comme à l’export ; l’export reste
borné par la limite de 32 octets du nom.

## Rejets

`Import` refuse, dans cet ordre : document vide ou de plus de 1024 octets, JSON
absent ou non objet, format absent ou inconnu, version absente ou inconnue,
champ obligatoire absent ou `null`, champ inconnu, puis valeur hors invariants.
`Export` refuse un profil invalide et un document de plus de 1024 octets.

## Invariants repris

Aucune table dupliquée : l’effet et le palier sont validés par les contrats
exposés de `internal/keyz` (`EffectChange`, `BrightnessChange`), qui restent la
source de vérité, sans dépendance au transport ni à `internal/engine`. La forme
du document ne dépend que de `encoding/json` et de ces invariants.

## API Go

`Profile{Name, Effect, Level}` avec `Name` et `Effect` typés ; `Validate()`,
`Export() ([]byte, error)` et `Import([]byte) (Profile, error)` ; constantes
`Format`, `Version`, `MaxBytes`, `MaxNameBytes`. Aucune fonction n’ouvre un
fichier ni un périphérique.

## Contenu exclu

Le format ne porte ni trame ni identité matérielle, ni macros, ni chemin de
fichier, ni métadonnées d’auteur : uniquement le nom, l’effet et le palier.

## Gestion locale dans l’application de bureau

Dans **Local lighting profiles**, **Create from draft** enregistre l'effet
et la luminosité du brouillon de simulation sous le nom saisi. La liste
**Saved profile** sélectionne le document à gérer ; **Load into simulation**
copie ses deux réglages dans le brouillon, sans les appliquer, même au clavier
simulé. La sélection n'est pas persistée.

**Save draft to profile** enregistre les nouveaux réglages sans renommer le
profil ; **Rename profile** modifie uniquement le nom. **Duplicate profile**
crée un document indépendant au nom saisi, sans copier l'historique. Plusieurs
profils peuvent avoir le même nom. **Show history** affiche les révisions de
la plus récente à la plus ancienne ; **Restore revision** réenregistre le
contenu de la révision choisie, nom inclus, comme état courant. Une opération
qui ne change pas le document ne crée pas de révision. **Delete profile**
demande confirmation et supprime le document ainsi que son historique.

**Import JSON profile** ouvre le dialogue natif et lit uniquement le contenu (1 à 1024 octets) du fichier
choisi, le valide par le codec Go et crée un profil indépendant. **Export JSON**
valide la révision courante et ouvre le dialogue natif pour enregistrer le même
document v1. Le fichier est privé, un nom déjà pris n'est jamais écrasé et
l'export dans le répertoire d'état de l'application est refusé.
Ni le nom du fichier importé ni un chemin d'export n'est fourni au pont
Wails. La CLI peut importer le fichier exporté et inversement ; les sauvegardes
matérielles et le flux expérimental DCT restent distincts.

Le magasin du bureau est distinct des historiques gérés directement par la
CLI : `$XDG_STATE_HOME/keyz-elite-400/local-profiles-v1` (ou
`~/.local/state/keyz-elite-400/local-profiles-v1`). Il contient au plus
32 profils, sous des identifiants opaques générés et jamais sous les noms
affichés. Chaque profil réutilise le [magasin d'historique v1](local-history.md)
et garde au plus 64 révisions. La liste lit uniquement la révision courante
de chaque profil. Le magasin est privé et les opérations concurrentes
incompatibles sont refusées sans attendre. Une action sur une révision devenue
périmée est refusée : utiliser **Refresh profiles** avant de la relancer.
Après une interruption ou une opération non confirmée, actualiser la liste
avant de réessayer. Ne pas modifier le magasin géré par le bureau avec la CLI ;
échanger les documents individuels via import/export.

Ces actions fonctionnent avec `KEYZ_HID_MODE=off`. Il n'existe aucun appel
matériel implicite, et les confirmations et opt-ins des commandes d'aperçu
et d'application matériels restent inchangés. Dans le navigateur sans pont
Wails, seule la simulation est disponible.

## Évolution

Les formats sur disque évoluent indépendamment du reste ([ROADMAP](../../ROADMAP.md),
section « Versionnement ») : un lecteur accepte d’abord la nouvelle version,
l’original est conservé et un retour arrière reste possible. Une version
inconnue est refusée à l’import. Comme l’ancien lecteur refuse les champs
inconnus, une nouvelle clé émise ou un changement du sens d’un champ exige
une nouvelle version et un lecteur compatible déployé avant le producteur.
