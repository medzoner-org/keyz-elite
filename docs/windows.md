# Essayer la version Windows

La version Windows est expérimentale. Une machine
virtuelle Windows 11, dans Docker, permet de l’essayer sans PC Windows.

Il faut les outils de compilation du projet (Go et Node, puis `make deps`), Docker
avec Compose, KVM (`/dev/kvm`), 8 Go de mémoire libre et environ 64 Go de disque.
Au premier lancement, l’image
[dockurr/windows](https://github.com/dockur/windows) télécharge et installe
Windows, dont la licence s’applique. Compter une demi-heure ou plus.

## Sans le clavier

```sh
make windows       # fabrique les programmes et ouvre Windows
make windows-stop  # l’arrête
```

Windows s’affiche sur <http://127.0.0.1:8006>, accessible depuis ce PC seulement.
Les programmes sont dans le dossier **Shared** du bureau, qui correspond à
`bin/windows` dans le dépôt.

## Avec le clavier

Brancher le clavier directement sur le PC, fermer l’application KEYZ et ouvrir la
page ci-dessus, puis :

```sh
make windows-keyboard
```

**Le clavier quitte Linux pendant l’essai : continuer à la souris.** Dans
**Shared**, lancer `try.bat`. Il sauvegarde l’éclairage, ouvre l’application, puis
remet l’éclairage quand elle est fermée. Windows s’arrête ensuite et le clavier
revient. Les mesures sont dans `bin/windows/result.txt` et la sauvegarde dans
`bin/windows/before.json`.

`try.bat` note aussi les touches modifiées avant et après. **Il ne les sauvegarde pas
et ne les remet pas :** envoyer des touches, ou choisir **Restore factory keys**, efface
toutes celles déjà enregistrées dans le clavier. De même, envoyer un dessin efface
définitivement les couleurs par touche : remettre l’éclairage ne les rend pas.

`try.bat` ne sert qu’une fois : pour un autre essai, relancer la commande `make`.

Sans résultat au bout de deux heures, ou si le terminal est fermé, Windows
s’arrête aussi. Dans ce cas l’éclairage n’est pas remis. De retour sous Linux, si
`before.json` existe :

```sh
chmod 600 bin/windows/before.json
bin/keyz restore bin/windows/before.json   # après « make cli »
```

Si Windows ne s’arrête pas, `docker kill keyz-windows` libère le clavier. S’il ne
répond toujours pas, le débrancher puis le rebrancher.

Pendant l’essai, le conteneur a accès aux périphériques USB du PC, mais Windows ne
reçoit que le clavier.

Le disque de Windows est dans le volume Docker `keyz-windows_storage`. Le
supprimer efface cette installation de Windows.

## Essais sur le clavier

Essais de décembre 2026, dans une machine virtuelle Windows 11, avec un seul clavier :

- **Ligne de commande :** lecture, sauvegarde, luminosité, effet et retour exact au réglage de
  départ. `keyz keys apply` et `keyz keys reset` n’ont été testés qu’avec un clavier simulé.
- **Application :** effet, luminosité, annulation et **Garder l’éclairage actuel** ; une touche
  changée, une macro, puis retour aux touches d’usine ; envoi d’un dessin par touche, puis
  retour à l’éclairage précédent.
- **Sans clavier :** installateur, et export, import, annulation et suppression de profils
  locaux.

## Fabriquer l’installateur

Docker n’est pas nécessaire. En plus des outils de compilation, il faut `makensis`
(`sudo apt install nsis`) :

```sh
make installer-windows VERSION=1.0.1~dev1
```

Le fichier `bin/keyz-elite-400_…_setup.exe` installe KEYZ sur un
Windows 64 bits (x64), pour l’utilisateur courant, sans droits administrateur, avec un raccourci dans le menu Démarrer. La
désinstallation se fait depuis les paramètres de Windows et conserve les
sauvegardes d’éclairage dans `%LOCALAPPDATA%\keyz-elite-400`.
Fermer KEYZ avant de le mettre à jour ou de le désinstaller.

L’installateur n’est pas signé : Windows peut afficher un avertissement
SmartScreen. L’application a besoin de WebView2, présent dans Windows 11.
