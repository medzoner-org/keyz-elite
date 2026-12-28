# Document de macro local v1

Un fichier UTF-8 de **8 192 octets maximum** représente une seule macro.
Il reste distinct des profils RGB et des fichiers du configurateur Windows.
Le codec interne n’ouvre aucun périphérique et n’exécute rien.

```json
{
  "format": "keyz-macro-v1",
  "id": "exemple-f5",
  "name": "Exemple F5",
  "cycles": 1,
  "events": [
    { "code": 63, "action": 1, "delay_ms": 0 },
    { "code": 63, "action": 0, "delay_ms": 20 }
  ]
}
```

- `id` : 1 à 48 caractères ASCII minuscules, chiffres ou tirets ; le premier
  caractère doit être une lettre ou un chiffre. `name` : 1 à 100 octets,
  sans caractères de contrôle ni espaces aux extrémités.
- Les codes Linux doivent être autorisés par le planificateur. `action` vaut
  `1` pour un appui ou `0` pour un relâchement. Le délai s’applique avant la
  transition. Les champs d’action et de délai doivent figurer même à zéro.
- Le validateur commun impose 1 à 64 événements par cycle, 1 à 3 cycles,
  0 à 1 000 ms par délai, 5 s au total et aucune touche maintenue en fin de
  cycle. Champs inconnus et contenu après le document sont refusés.

La CLI lit l’entrée standard et écrit le résultat sur la sortie standard :

```sh
KEYZ_HID_MODE=off keyz macro normalize < macro.json > macro-normalisee.json
KEYZ_HID_MODE=off keyz macro preview < macro.json
```

Utiliser un fichier de sortie distinct de l’entrée : c’est le shell qui
ouvre le fichier de destination. `preview` affiche uniquement le plan et
les délais ; aucun événement n’est émis. Dans Wails, la section **Offline
planning** permet aussi de coller un document v1, modifier les événements,
calculer le plan et exporter le JSON dans un champ à copier. Le brouillon
n'est pas enregistré automatiquement. **Simulated macro assignment** associe
un instantané validé du brouillon à une touche du schéma AZERTY. Seul le
bouton d’aperçu affiche le plan associé ; appuyer sur la touche réelle ne
déclenche rien. L’affectation est temporaire, indépendante du JSON et ne
change pas si le brouillon est modifié. La section **Session macro collection**
conserve jusqu’à 16 documents validés en mémoire. Un ID déjà présent est
refusé, sans écrasement. Charger un document remplace le brouillon ; le
retirer de la collection ne modifie pas le brouillon. Recharger ou fermer
l’application vide la session. Pour conserver la collection, utiliser
**Save collection to disk**, puis **Load collection from disk** pour la
relire. La lecture remplace la collection de session, pas le brouillon ni
l’affectation simulée. Aucune lecture ou sauvegarde automatique.

L’enveloppe interne de collection `keyz-macro-collection-v1` contient un
tableau `macros` de 0 à 16 documents v1 complets, dans leur ordre d’origine et
avec des identifiants uniques. L’enveloppe et chaque document ont une limite
de taille ; si un document est invalide, tout le lot est refusé. Le codec ne
lit ni n’écrit de fichier par lui-même. La CLI ne gère que le document de
macro individuel.

Sous Linux, Wails utilise le fichier privé
`$XDG_STATE_HOME/keyz-elite-400/macro-collection-v1/collection.json`
(`~/.local/state` si `XDG_STATE_HOME` n’est pas absolu). La sauvegarde compare
la révision relue sous verrou à celle fournie, puis remplace atomiquement le
fichier ; un fichier illisible n’est jamais écrasé. Si une version plus
récente existe, la sauvegarde est refusée et la session reste intacte.
Exporter ses brouillons en JSON avant de remplacer la session si nécessaire.
