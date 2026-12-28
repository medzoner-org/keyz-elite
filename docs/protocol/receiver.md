# Récepteur 2,4 GHz — état RGB en lecture seule

Linux a détecté le dongle sous `258a:0150` (`SINOWEALTH Gaming KB`),
conformément à `VID_Wireless` et `PID_Wireless` dans `KB.ini`. Cela
confirme l’énumération USB du récepteur, pas une liaison active avec
le clavier ni un canal de configuration.

Le modèle filaire `258a:019d` expose les interfaces HID `00` et `01`
(descripteurs de 67 et 304 octets observés). La CLI exige le PID
filaire, l’interface `01`, la collection constructeur et une signature
HID. Ces critères restent inchangés. Le fichier officiel contient à
la fois `Psd` finissant par `fd` et `Psd2` finissant par `40`. Le
récepteur testé répond avec `Psd2` comme le filaire, et non `Psd`.

## Relevé du dongle, câble filaire débranché

| Interface | Descripteur | Observations |
| --- | --- | --- |
| `00` | 67 octets | Clavier HID, comme sur le filaire. |
| `01` | 418 octets | La collection `FF02:0002` déclare le rapport `0x13`, en entrée **et** en sortie, avec 19 octets de données par sens (20 avec l'identifiant). |

Le descripteur du dongle ne déclare pas de rapport Feature `0x09`. Il
déclare les Feature `0x05`, `0x06` et `0x0a` (respectivement 5, 1031 et
7 octets hors identifiant). Leur fonction n’a pas été testée. La
collection `FF02:0002` partage donc son identifiant d’usage avec le
filaire, **pas son type, sa taille ni son identifiant de rapport**.
Le rapport `0x13` est un candidat pour le chemin de configuration,
pas une commande d’identification déjà validée.

## Reproduire le relevé

Brancher le dongle et débrancher le câble de données du clavier.
Le relevé ci-dessous inspecte uniquement les métadonnées sysfs du
récepteur. Il n’ouvre ni `hidraw` ni `evdev`, n’envoie aucun rapport,
ne lit pas les frappes et ne nécessite pas `sudo`.

```sh
for device in /sys/bus/usb/devices/*; do
    test "$(cat "$device/idVendor" 2>/dev/null)" = 258a || continue
    test "$(cat "$device/idProduct" 2>/dev/null)" = 0150 || continue
    for interface in "$device"/"${device##*/}":*; do
        test -f "$interface/bInterfaceNumber" || continue
        printf 'Interface %s, classe %s\n' \
            "$(cat "$interface/bInterfaceNumber")" \
            "$(cat "$interface/bInterfaceClass")"
        for descriptor in "$interface"/*/report_descriptor; do
            test -r "$descriptor" || continue
            printf '  Descripteur HID : %s octets\n' "$(wc -c < "$descriptor")"
            od -An -v -tx1 "$descriptor"
        done
    done
done
```

## Requête d’identification candidate (analyse statique)

Le pilote 2.0 reconnaît à `0x40c85d`–`0x40c891` la collection
`FF02:0002` avec entrée/sortie de 20 octets, sans Feature pour
**cette collection**, et le rapport `0x13`. Le type renvoyé est
`0x13632` ; sa partie basse `0x3632` sélectionne le chemin
`Watcher_Thread_3632` (`0x40cb86`–`0x40cbc9`, puis `0x40c260`).

- Le watcher envoie d’abord l’opcode `0x07` pour le chemin de
  détection de liaison, puis utilise l’opcode `0x05` à `0x40c366`–
  `0x40c38f` pour obtenir les six octets d’identification. En cas de
  succès, `0x40c3cb` passe ces octets à `OnNewDongle`. Ne pas confondre
  l’opcode `0x05` dans `0x13` avec le rapport Feature `0x05`.
- `0x4971a0` construit le rapport. Le candidat d’identification
  commence par `13 05 01 00 00`, avec les octets 5 à 18 nuls et
  `19` (hexadécimal) en fin de trame. `0x496de0` calcule le contrôle
  additif sur 20 octets, dernier octet nul lors du calcul. Pas de
  réémission ni de visite d’autres opcodes prévue pour un premier essai.
- Le chemin `0x496fd4`–`0x49700d` utilise `WriteFile` sur le rapport
  de sortie, tandis que `0x496e30` lit avec `ReadFile`. Sous Linux,
  l’interface 01 du dongle expose l’endpoint interrupt IN `0x82`
  (25 octets max), mais aucun endpoint interrupt OUT. Le rapport de
  sortie devrait passer par le contrôle HID, pas par un Feature ;
  le transport Linux reste à vérifier.
- `0x497293`–`0x497345` filtre l’opcode de réponse avec `& 0x7f`,
  écarte les réponses dont le bit haut est levé et assemble les segments.
  Le compte de segments est également masqué avec `& 0x7f`. Pour
  une réponse unique attendue de six octets, la longueur annoncée
  dans le quartet bas à l’octet 4 et les six octets à partir de
  l’octet 5 seront vérifiés avant de comparer au modèle. Ni
  l’association `Psd`/`Psd2` ni la réponse n’étaient établies par
  l’analyse statique. Le chemin d’entrée consulté ne recalcule pas la somme de sortie ;
  comparer la somme de réponse reste un diagnostic, pas un critère OEM.

Le nœud `hidraw` Linux peut partager cette interface avec des
collections de saisie. Un premier essai actif doit ne conserver
que le rapport constructeur `0x13`, ne rien afficher des autres
rapports et se faire sans frappe pendant une fenêtre bornée.
## Premier essai actif — inconclusif

Un seul rapport de sortie a été envoyé par `hidraw`, après vérification
du VID/PID, de l’interface et de la collection. Un rapport d’entrée de
20 octets, ID `0x13`, opcode exact `0x05`, est arrivé dans la fenêtre
de deux secondes. Le filtre expérimental a refusé la réponse sur un
contrôle groupé de segment, d’index, de longueur ou de somme. Il n’a pas
indiqué lequel ; aucun octet d’identité ni autre rapport n’a été affiché.

## Second essai actif — identification confirmée

Avec une seule nouvelle requête, le dongle a renvoyé un segment unique
d’index zéro, de longueur annoncée six, dont le contenu correspond à
`Psd2`, comme en filaire. Le seul contrôle négatif est la somme calculée
selon la convention de sortie. Elle ne sert donc pas de filtre de
réponse ; cela ne suffit pas à déduire une autre règle de somme de
contrôle. Aucun réglage ni rapport Feature n’ont été envoyés.

## Profil RGB — double lecture confirmée

Le chemin filaire `0x49c750` délègue à la méthode virtuelle `+0x70`
lorsqu’un récepteur est utilisé. Pour le type `0x3632`, cette méthode
est `0x496ab0` : elle appelle `0x496530` avec l’opcode `0x44` et la
banque zéro. Le rapport de sortie commence par `13 44 01 00 00` ;
les octets 5 à 18 sont nuls et le contrôle additif de sortie vaut `58`
(hexadécimal).

Sur le dongle `258a:0150` appairé, après contrôle de `Psd2`, deux
requêtes successives ont chacune renvoyé dix fragments d’index 0 à 9 :
neuf de 14 octets utiles, puis un de 2. Les données commencent à l’octet
5 de chaque réponse. Les deux blocs de 128 octets sont identiques et se
terminent par `5a a5`. Le test n’a affiché ni contenu brut ni frappes et
n’a envoyé aucune commande d’écriture de réglages.

Cette observation valide la lecture du profil sur le récepteur testé,
pas l’interchangeabilité des sauvegardes filaire/sans fil ni la
restauration via le dongle. Le décodeur Go `internal/receiver` vérifie
les fragments manquants, dupliqués, hors ordre, invalides ou divergents.

## CLI Linux

```sh
KEYZ_HID_MODE=read-only keyz receiver-status
```

Cette commande explicite ne concerne que le récepteur ; `status`,
`backup` et `restore` restent filaires. Elle ne produit que les champs RGB
décodés (`effect`, `name`, `brightness` en pourcentage) si les deux profils
concordent et si leur structure RGB est reconnue. Elle ne crée aucune
sauvegarde, ne propose aucune restauration ni écriture de réglages et
n’utilise pas d’identification cryptographique.

- `KEYZ_HID_MODE=off` coupe l’accès avant la découverte. Le mode
  `read-only` autorise les requêtes de lecture ; Linux exige néanmoins
  l’accès en lecture **et** écriture au nœud `hidraw` pour émettre ces
  requêtes. Exécuter sans privilèges élevés.
- Le transport exige un seul candidat USB `258a:0150` / interface `01`
  avec le descripteur observé de 418 octets et la collection exacte
  `FF02:0002` / `0x13` entrée-sortie. Après ouverture, il prend un verrou
  exclusif non bloquant et compare l’identité du nœud et le descripteur
  du noyau à sysfs avant tout envoi.
- Il envoie au plus trois rapports de sortie, sans relance : identification
  `0x05` (2 s), puis deux lectures `0x44` successives (5 s chacune).
  Cette fenêtre inclut l’envoi, dont le délai USB synchrone relève du
  noyau une fois démarré. Au plus 64 rapports sont lus par requête,
  y compris ceux immédiatement ignorés car leur ID n’est pas `0x13`.
  Un rapport constructeur inattendu arrête l’échange ; aucun rapport
  brut, ni aucune frappe, n’est conservé ou affiché.

La commande Go et le bouton **Read receiver status** de l’application
Wails ont été vérifiés sur le dongle appairé, en mode `read-only` :
Neon Stream (effet 11), luminosité 100 %. Dans le test Wails, l’utilisateur
a accordé un accès temporaire au seul nœud `hidraw` de l’interface `01`,
puis l’a retiré. Aucune commande de modification des réglages n’a été émise.

## Commandes du pilote OEM (analyse statique)

La classe `CDev3632` (table virtuelle `0x62580c`) porte les mêmes méthodes que
le filaire. Les noms viennent de ses messages de journal. Sauf `0x05`, `0x07`
et la lecture `0x44`, rien n’a été essayé sur le clavier.

| Donnée | Écriture | Lecture | Taille |
| --- | --- | --- | --- |
| Touches (`SetMatrix`, banque = couche) | `0x01` | `0x41` | 512 |
| Couleurs par touche (`SetGame`, banque) | `0x02` | `0x42` | 378 |
| Macros (`SetMacro`, banque = page) | `0x03` | `0x43` | pages de 512 |
| Profil (`SetLED`) | `0x04` | `0x44` | 128 |
| Identité | — | `0x05` | 6 |
| Réinitialisation (`ResetDevice`), **ne pas envoyer** | `0x06` | — | 0 |
| Liaison avec le clavier | — | `0x07` | 1 |
| Palette (`SetLedRgbTab`) | `0x09` | `0x49` | 420 ou 512 |
| `SetOnBoard` / `ReadPower` | `0x0a` | `0x4a` | 1 / 2 |
| `SetScreenParam`, `SendSelfData` | `0x0b`, `0x0f` | — | — |

- **Trame** : `13 <commande> <fragments> <index> <banque << 4 | longueur>`,
  14 octets de données, puis la somme des 19 octets précédents.
- **Écriture** (`0x4961a0`) : le pilote attend 15 ms avant chaque fragment, puis
  une réponse de même commande et de même index. Le bit `0x80` de l’octet 2
  signale une erreur de somme. Il renvoie alors le fragment, cinq fois au plus.
  Le délai de réponse est de 2 ou 7 s selon la configuration.
- **Lecture** (`0x496530`) : une seule requête, puis tous les fragments. Le pilote
  ignore ceux dont l’octet 2 porte le bit `0x80` (`0x495d9d`) ; `receiver-status`
  ne tient pas compte de ce bit.
- **Notifications** : le récepteur envoie de lui-même des trames `0x0a`.
- La lecture filaire des touches s’arrête à 63 emplacements, car la taille tient
  sur un octet. Ici les fragments sont comptés : le dongle pourrait relire
  les 128. C’est une hypothèse à vérifier.
- **Batterie** : `ReadPower` lit deux octets, journalisés sans légende. Le
  premier semble être le niveau ; le second code un état sur deux quartets
  (`0x496d35`). Leur sens n’est pas vérifié.
  `KB.ini` contient `ShowPower=0` : le configurateur ne l’affiche pas pour ce
  modèle, et le clavier peut ne pas répondre.

## Veille et anti-rebond

Ce ne sont pas des commandes séparées : ce sont deux octets du profil de 128
octets, aussi accessible en filaire (`0x49e950`).

| Octet | Réglage | Valeurs du pilote |
| --- | --- | --- |
| `0x03` | Anti-rebond | `0` à `4`, affichés `1` à `5` (`ShowDebounce=0x04000101`) ; unité non établie |
| `0x18` | Veille en mode sans fil | pas de 30 s : `1` à `4`, `6`, `8`, `10`, `20`, `30`, `40` ; `0` = jamais |

Les emplacements et l’unité viennent seulement de l’analyse statique. Sur le
clavier testé, jamais réglé avec le logiciel officiel, la lecture filaire donne
`0` à `0x03` (niveau 1) et `12` à `0x18`, soit 360 s si l’unité est bien de 30 s.
`12` ne fait pas partie des choix du pilote : cette lecture ne confirme donc pas
le sens de l’octet. Une première version de cette page annonçait 120 s et le
niveau 4 ; c’était une erreur de lecture.

`keyz power` affiche donc seulement la valeur brute. En USB filaire :

```sh
keyz power

keyz backup avant-rebond.json
keyz debounce 4 avant-rebond.json
keyz restore avant-rebond.json
```

Une sauvegarde doit correspondre exactement à l’état actuel. Après un réglage
conservé, il en faut donc une nouvelle avant le suivant. KEYZ n’écrit
plus la veille, mais `restore` remet encore une ancienne valeur : celles du
tableau et le `12` observé.

Le profil est relu après l’écriture. En cas d’échec, la commande ne remet l’ancien
profil que si elle relit deux fois exactement celui qu’elle voulait écrire. Si le
retour arrière n’est pas confirmé, garder la sauvegarde. `restore` peut aussi
refuser si le profil diffère par d’autres réglages. Une relecture correcte ne prouve pas l’effet réel.

**Octet `0x36`.** Il est passé de `1` à `0` pendant les essais sans fil du
26 décembre 2026, sans écriture de KEYZ ; il valait aussi `0` le 21 décembre. Son
rôle est inconnu et l’encodeur OEM (`0x49e950`) ne le modifie pas. `restore`
conserve donc sa valeur actuelle au lieu de refuser la sauvegarde.

**Essai de l’anti-rebond, 26 décembre 2026.** Niveau 4 écrit et relu en USB, puis
niveau 1 restauré et relu. L’effet à la frappe n’est pas établi.

**Essais de la veille.** Le 26 décembre 2026, `keyz sleep 30` a été écrit et relu en
USB, puis relu par le dongle : la valeur est conservée après débranchement. Mais
le clavier, en 2,4 GHz et sans frappe, est resté allumé pendant 442 s. Le
28 décembre, avec la même valeur mais le dongle débranché du PC, l’utilisateur n’a
pas constaté de mise en veille non plus (essai prévu sur 3 minutes). Aucun effet
n’est donc établi, le sens de l’octet reste inconnu et la commande `keyz sleep` a
été retirée après la `v0.8.0`.

## Diagnostic des lectures

```sh
KEYZ_HID_MODE=read-only keyz receiver-diagnose
```

Dongle branché, câble débranché, clavier réveillé. La commande lit deux fois le
profil, les touches, les macros, les couleurs et la batterie. Pour chaque bloc,
elle affiche la taille de chaque réponse, si les deux concordent (`matching`) et si
elles portent le bit d’erreur (`flagged`). Les réponses n’ont pas de numéro de
transaction : deux contenus égaux ne prouvent pas qu’ils sont récents. Deux
réponses plus courtes que prévu peuvent aussi concorder : comparer les tailles. La palette
(`0x49`) n’est pas lue. Aucun octet brut du profil, des touches, des macros ou des
couleurs n’est affiché, sauf la valeur brute de veille ; les deux octets de batterie le sont. Elle indique aussi
la veille, l’anti-rebond et les emplacements différents des touches d’usine.
Le transport refuse toute requête hors de cette liste de lectures. Une réponse
incomplète est marquée `timed_out`, avec une taille partielle et sans seconde
lecture si c’était la première, puis la commande passe au bloc suivant ; toute
autre erreur arrête la commande.

Essai du 26 décembre 2026, câble débranché : le profil est relu deux fois à
l’identique et montre la veille `1` écrite auparavant en USB. Les touches (`0x41`),
macros (`0x43`), couleurs (`0x42`) et batterie (`0x4a`) n’ont renvoyé aucun octet
en 5 s chacune. Seules les touches ont été demandées juste après une lecture
réussie ; les autres suivaient un échec et n’ont pas été essayées isolément. Cet
essai n’a donc pas permis de lire les touches ; il ne prouve pas que le dongle en
soit incapable. Le clavier envoie aussi environ 17 rapports
multimédia vides par seconde (`0x02`, usage `0x0000`), sans action de l’utilisateur.
