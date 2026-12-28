# ADR 0002 — Migrer par comparaison, pas par remplacement immédiat

**Accepté, migration terminée le 27 décembre 2026.** Le prototype Python était fonctionnel. Une réécriture complète
sans référence indépendante risquerait de modifier des octets inconnus.

## Décision

Garder `keyz.py`, `inspect_dct.py` et leurs tests à la racine pendant la
migration. Ne pas appeler Python depuis le desktop. Partager des vecteurs
synthétiques versionnés entre les suites Python et Go. Ne jamais utiliser
une sauvegarde personnelle comme fixture ni ouvrir le clavier en CI.

Valider les lectures avant les écritures. Chaque opération matérielle
prend un verrou exclusif, vérifie l'identité et compare deux lectures.
Avant modification : sauvegarde privée, relecture de la référence et
limitation aux champs autorisés. Après : relecture et comparaison complète.
Un échec de restauration doit rester visible ; ne pas écraser une modification
concurrente. Jamais de flashage ni d'exécution du desktop en root.

## Conséquences et retour arrière

Deux suites sont maintenues temporairement. Les versions Go sans parité
restent expérimentales. Arrêter le client Go avant de reprendre la CLI
Python avec sa sauvegarde compatible. La sauvegarde v1 ne couvre que les
128 octets du profil RGB, pas l'intégralité du clavier.

## Fin de la migration

Le client Go lit, écrit et relit lui-même le clavier ; il a été validé sur le
clavier filaire. `keyz.py`, `inspect_dct.py` et leurs tests sont donc retirés.
Ils ne font pas partie de l’historique public.

- L’import DCT est porté dans `keyz profile import-dct`.
- Les autres analyses de fichiers `.dct` et les diagnostics bas niveau
  (palette, pagination, macros) ne sont pas portés.
- `testdata/hid-v1.json` reste la référence des tests Go.
- Il n’y a plus de second client pour vérifier une écriture de façon
  indépendante. Pour un nouveau bloc du protocole, prévoir une autre preuve.
