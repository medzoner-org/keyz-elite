# Historique local des profils — magasin v1

Portée : stockage et historique append-only des documents du
[profil local hors ligne](local-profile.md), implémentés dans
[`internal/localprofile/history_linux.go`](../../internal/localprofile/history_linux.go).
Aucun accès matériel. Restaurer une révision via la CLI, c’est la
réimporter avec `Load` puis réémettre le JSON — jamais changer le clavier.

## Magasin

Le dossier est fourni par l'appelant. Il doit exister, ne pas être un lien
symbolique, être privé (aucun droit groupe ou autre) et appartenir à
l'utilisateur courant ; ces conditions sont revérifiées à chaque opération,
puis tout accès est confiné par `os.Root`.

| Élément | Forme | Rôle |
| --- | --- | --- |
| `history.lock` | fichier 0600 | verrou `flock` non bloquant : un `Append` exclusif ou des `List` partagés |
| `rev-0000000001.json` | fichier 0600 | une révision : les octets exacts de `Profile.Export()` |
| `.tmp-0000000002` | transitoire, 0600 | écriture en cours, jamais lu, purgé au prochain `Append` |

Le nom d'une révision ne dépend que de son identifiant typé
`RevisionID` : le nom affiché du profil et toute autre donnée d'affichage
ne servent jamais à construire un chemin.

## Invariants

- **Append-only.** Une révision publiée n'est jamais remplacée : la
  publication se fait par lien dur, qui refuse un chemin déjà existant. Un
  fichier abîmé reste en place et visible, il n'est pas réécrit.
- **Borne d'historique.** `List` retourne au plus `MaxRevisions` (64)
  révisions. La plus ancienne n’est purgée qu’après publication durable
  de la nouvelle. Une interruption entre publication et purge peut
  laisser une 65ᵉ révision sur disque ; le prochain `Append` vérifie le
  magasin puis reprend la purge. Ne pas relancer à l’aveugle si la
  persistance ou la rétention n’a pas été confirmée : consulter `list`.
- **Lectures bornées.** Chaque révision est lue avec une limite de
  `MaxBytes` (1024, borne du codec) ; chaque parcours du dossier s'arrête à
  `MaxRevisions + 8` entrées et refuse au-delà au lieu de lire sans borne.
- **Écriture exclusive.** `Append` prend le verrou en écriture, `List`
  le prend en lecture ; une opération incompatible échoue avec `ErrBusy`
  au lieu d'attendre. `Load` n'a pas besoin de verrou : les fichiers sont
  immuables et une purge concurrente laisse un descripteur ouvert valide.
  Si la purge précède l’ouverture, la révision peut être inconnue.
  Le système de fichiers doit prendre en charge les liens physiques
  et `flock`.
- **Fichiers privés et réguliers.** Toute révision doit être un fichier
  régulier ouvert sans suivre les liens symboliques, de perm 0600 et de
  taille 1 à `MaxBytes` ; le contrôle est refait sur le descripteur ouvert.
- **Contenu strict.** Le fichier est exactement le document du codec local ;
  un contenu que `Import` refuse signale `ErrStoreIntegrity`. Une entrée
  hors mise en page (nom inattendu, lien symbolique, répertoire) fait de
  même : `Append` et `List` refusent le magasin altéré, sans correction
  automatique ni suppression du document. `Load` peut encore lire une
  révision valide par son identifiant connu.

## API Go

```go
type RevisionID uint64            // String() : 10 chiffres fixes, valeurs 1 à 9999999999
func ParseRevisionID(digits string) (RevisionID, error)
type Revision struct {            // une entrée réimportée
	ID      RevisionID
	Profile Profile
}
const MaxRevisions = 64
var ErrBusy, ErrUnknownRevision, ErrUnsafeStore, ErrStoreIntegrity error

type History struct{ /* dossier du magasin, sans descripteur ouvert */ }
func NewHistory(dir string) (*History, error)
func (h *History) Append(profile Profile) (RevisionID, error)
func (h *History) Load(id RevisionID) (Profile, error)  // restauration = réimport local
func (h *History) List() ([]Revision, error)            // du plus récent au plus ancien
```

`History` ne garde aucun descripteur : chaque opération rouvre le magasin
et revérifie ses invariants, donc une valeur peut être utilisée en
concurrence.

## Rejets

`NewHistory` refuse un dossier absent, un fichier, un lien symbolique ou un
dossier non privé (`ErrUnsafeStore`, `fs.ErrNotExist` pour l'absent).
`Append` refuse, dans cet ordre : profil invalide à l'export, magasin
altéré ou non privé, verrou déjà pris (`ErrBusy`), entrée inattendue ou
trop d’entrées (`ErrStoreIntegrity`), identifiant épuisé, puis tout échec
d'écriture ou de publication. `Load` refuse un identifiant hors bornes ou
absent (`ErrUnknownRevision`), puis un fichier non régulier, non privé, de
taille hors borne ou un document refusé par le codec
(`ErrStoreIntegrity`). `List` applique les mêmes refus que `Append` pour
le parcours et que `Load` pour chaque révision.

## Évolution

Le magasin évolue indépendamment du reste ([ROADMAP](../../ROADMAP.md),
section « Versionnement ») : les entrées non reconnues étant refusées, un
nouveau type de fichier exige un lecteur compatible déployé avant le
producteur. `MaxRevisions`, la borne de parcours et la forme des noms sont
des contrats de lecture : les modifier exige une nouvelle version du
magasin et un lecteur compatible en premier. Le format des documents reste
celui du [profil local](local-profile.md) ; l'historique ne porte ni
métadonnée d'auteur, ni horodatage, ni identité matérielle.
