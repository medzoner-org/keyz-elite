# KEYZ Elite 400 for Linux, Windows and macOS

[Français](README.fr.md)

An unofficial configurator for the **wired** The G-Lab KEYZ Elite 400, for Linux.
Experimental versions for [Windows](#install-on-windows-11-experimental) and
[macOS](#install-on-macos-experimental) cover lighting, local profiles, keys and macros.

On Linux, it includes a desktop application and a CLI for reading the keyboard's RGB
profile, changing supported lighting settings, and previewing an effect.
The project is not affiliated with The G-Lab and does not distribute its
driver or assets. The wireless dongle has an experimental read-only
`receiver-status` command; configuration still requires a wired connection.
Bluetooth and other models are not supported.

![Desktop lighting menu with the simulated AZERTY keyboard](docs/screenshots/lighting.png)

More views: [settings](docs/screenshots/settings.png),
[keys](docs/screenshots/keys.png),
[per-key colors](docs/screenshots/per-key.png) and
[macros](docs/screenshots/macros.png).

## Install on Ubuntu 24.04

Download the `amd64` `.deb` and `SHA256SUMS` from the same
[GitHub release](https://github.com/medzoner-org/keyz-elite/releases).
Then run these commands from the download directory:

```sh
sha256sum -c SHA256SUMS
sudo apt install ./keyz-elite-400_1.0.0_amd64.deb
KEYZ_HID_MODE=off keyz diagnose
KEYZ_HID_MODE=off keyz-desktop
```

The package enables no service and no udev rule. It does not grant
device access; an [optional rule](#optional-permanent-access) is included. To uninstall it, run `sudo apt remove keyz-elite-400`.
The development AppDir is not a finished or portable AppImage.

## Install on Windows 11 (experimental)

Download `keyz-elite-400_1.0.0_setup.exe` from the same
[GitHub release](https://github.com/medzoner-org/keyz-elite/releases) and open it. It
installs KEYZ for your account, without administrator rights. The file is not signed, so
Windows may show a SmartScreen warning. To check your download, compare the result of
this PowerShell command with the `.sha256` file:

```powershell
Get-FileHash keyz-elite-400_1.0.0_setup.exe
```

Plug the keyboard in with its cable and close the manufacturer's software. The app changes
effects, brightness, per-key colors, keys and macros, and keeps local profiles. Game
lighting and reading through the dongle are only on Linux for now. It was tried with one
keyboard, on Windows 11 in a virtual machine.

Uninstall it from the Windows settings. Lighting backups, profiles and macros stay in
`%LOCALAPPDATA%\keyz-elite-400`.

## Install on macOS (experimental)

This version needs a Mac with Apple silicon and macOS 13 or later. Download
`keyz-elite-400_1.0.0_macos_arm64.zip` from the same
[GitHub release](https://github.com/medzoner-org/keyz-elite/releases), unpack it and move
**KEYZ Elite 400** to **Applications**. To check your download, run this command next to the
zip and its `.sha256` file:

```sh
shasum -a 256 -c keyz-elite-400_1.0.0_macos_arm64.zip.sha256
```

The app is not signed with an Apple developer account, so macOS refuses the first opening:
go to **System Settings > Privacy & Security** and choose **Open Anyway**. Plug the keyboard
in with its cable, read its lighting, then allow KEYZ in **Privacy & Security > Input
Monitoring** and open it again. KEYZ does not record what you type.

After an update, the old permission no longer works, even if it still looks active. Close
KEYZ, clear it with this command, then allow KEYZ again:

```sh
tccutil reset ListenEvent io.github.medzoner-org.keyz-elite
```

The app has the same features and limits as the Windows one. It was tried with one keyboard,
on an M5 Pro Mac. To uninstall it, move it to the Bin; lighting backups, profiles and macros
stay in `~/Library/Application Support/keyz-elite-400`.

## Build from source

Install GTK 3 and WebKitGTK 4.1 development headers (`libgtk-3-dev` and
`libwebkit2gtk-4.1-dev` on Ubuntu), a C toolchain, `pkg-config`,
and the Go and Node versions in [`mise.toml`](mise.toml).

```sh
make deps
make check
(cd frontend && npm exec -- playwright install chromium --only-shell)
make e2e
KEYZ_HID_MODE=off ./bin/keyz-desktop
```

The browser tests use simulated Wails bindings and never touch USB.
`make cli` builds the CLI independently of Node and the GTK headers.
`make deb VERSION=0.3.0~dev1` builds a local package; `make appdir
VERSION=0.3.0~dev1` prepares an AppDir.

The CLI uses English. The desktop app follows the language of the system, in English or
French, and **Settings > Language** changes it. Plain-text CLI messages are meant for
people; scripts should use the existing JSON output where available.

### Release pipeline

GitHub Actions runs Linux checks, browser tests, and package builds in
parallel. A version tag adds two independent tests on clean Ubuntu
containers: a fresh installation and an upgrade from a previous release. The Windows
installer is installed, updated and removed on a Windows machine without a keyboard. The
macOS app is unpacked, opened and closed on a Mac, also without a keyboard.
Only after all checks pass does CI upload a draft GitHub release, verify
its downloads against the tested files, and publish it. `vX.Y.Z-rc.N` tags
produce prereleases; `vX.Y.Z` tags produce stable releases. Nothing is
installed on a user's machine by this workflow.

Never move or delete a published tag. If an upload is interrupted, choose
**Re-run failed jobs**, never **Re-run all jobs**: only the tested files which are missing
are then uploaded, while a new build would differ. If existing files do not match the
verified build, the draft stays private.

## Connect the keyboard

Keep only one compatible wired keyboard connected and close other
configuration clients: the lock KEYZ takes only stops programs which use it too. Run
`keyz discover` and confirm the candidate node. The Linux HID node may change
after reconnecting.

```sh
# Replace N with the confirmed hidraw number. Do not run keyz as root.
sudo setfacl -m "u:$(id -un):rw" /dev/hidrawN
KEYZ_HID_MODE=read-only keyz status
sudo setfacl -x "u:$(id -un)" /dev/hidrawN
```

From a source build, replace `keyz` with `./bin/keyz` in every command.

If the right-hand Ctrl types AltGr characters, check the `WIN/IOS` switch on
the keyboard. Linux needs the `WIN` position; `IOS` swaps modifier keys.

### Optional permanent access

Development packages include an inactive udev rule. It gives the active
local user access to the wired configuration interface, without `sudo`:

```sh
sudo install -m644 /usr/share/keyz-elite-400/70-keyz-elite-400.rules /etc/udev/rules.d/
sudo udevadm control --reload
# Unplug and reconnect the keyboard.
```

**This is broader than lighting.** Any program running in your session could
then change keyboard settings, including stored key assignments. The same
interface also declares media keys and an additional keyboard report, so some
key presses might be readable. It may also accept firmware update commands;
this has not been tested. Prefer temporary access if that is a concern.

To revoke access, remove the rule, reload, and reconnect the keyboard:

```sh
sudo rm /etc/udev/rules.d/70-keyz-elite-400.rules
sudo udevadm control --reload
```

Removing the package does not remove a rule you copied yourself.

The protocol requires both read and write permissions even to request
read-only status. `KEYZ_HID_MODE=read-only` prevents configuration writes
in the Go tools. `KEYZ_HID_MODE=off` also disables HID discovery; the
keyboard diagram, local profiles, and input plans still work.

For the paired 2.4 GHz dongle, run `KEYZ_HID_MODE=read-only keyz receiver-status`.
It reports the effect and brightness only after two matching RGB reads.
In the desktop app, use **Read receiver status** for the dongle or **Read
status** for wired USB. There is no automatic fallback between transports.
See the [receiver protocol notes](docs/protocol/receiver.md).

## Lighting and recovery

- The desktop **Per-key RGB draft** colors the AZERTY diagram,
  one key at a time or by dragging with **Paint**. **Erase** returns keys to the
  **Uncolored keys** color; it does not turn them off. Once
  allowed, **Send drawing to the keyboard** writes it to a
  wired keyboard after confirmation. This permanently replaces the per-key
  colors stored in the keyboard, which cannot be read back or restored. The
  last 20 drawings are saved locally just before sending, so one may be listed even
  if it failed; they can be sent again. The write
  was confirmed on hardware from the desktop. In one trial, the
  drawing was still shown after unplugging and reconnecting the cable.
- The desktop **Audio-reactive RGB demo** animates three simulated lighting
  zones with a short synthetic signal. It does not use a microphone, system
  audio, or the keyboard.
- The CLI supports six brightness levels and 15 ordinary effects, all
  tried on one keyboard. Five-second speed and multicolor
  previews have been verified through the CLI on wired Neon Stream only.
  Some effects flash rapidly.
- `keyz power` shows the raw sleep value and the debounce level. Their
  commands were removed: in our trials, the keyboard stored both values without any
  established effect. `keyz restore` can still put back those of a backup.
  See the [notes](docs/protocol/receiver.md#veille-et-anti-rebond).
- **Hardware lighting** in the desktop app permanently applies one effect or
  sets the active effect’s brightness, with a confirmation, a private backup and
  a confirmed readback. You can try several brightness levels on the same
  connection; **Restore the original profile** goes back to
  the lighting from before the first change, in the same session and on the same
  connection only. **Keep the
  current lighting** ends the change instead: the backup is set aside as
  `previous-lighting-*.json`, next to the recovery file, and never deleted.
  Applying `static` and undoing it were verified on hardware by comparing all 128
  profile bytes.
- Sending keys, macros or per-key colors cannot be undone, so it stays locked
  until you choose **Allow until the app closes** in the app. Each sending still asks
  for a confirmation. The simulated settings never change the keyboard.
- `KEYZ_DESKTOP_PREVIEW=1`
  enables five-second previews, including speed and multicolor when the
  connected keyboard is already running Neon Stream with recognized
  settings. On wired hardware, Wails reported a completed animation
  preview and an independent read confirmed the original 128-byte
  profile. The visual change was not confirmed in that desktop test.
  Every write respects `KEYZ_HID_MODE` and requires confirmation.
- Take a private backup before testing: `keyz backup PATH` expects
  a new filename in a private directory. It only stores the 128-byte RGB
  profile, not the whole keyboard. Use it with the same physical device.

### Recovery

The desktop app keeps a backup in `recovery-backup.json`, in
`$XDG_STATE_HOME/keyz-elite-400` (by default `~/.local/state/keyz-elite-400`). While
it exists, the app starts no new lighting change and game lighting neither applies
nor restores anything. The only exception is a verified brightness or per-key drawing,
which you can still adjust until you close the app or reconnect the keyboard, if
nothing else changed. `preview-backup.json`, left by an old preview version, has the
same effect. Sending keys and the CLI commands are not blocked.

During a write or a preview, do not unplug the keyboard or force-quit. Closing the
window or pressing `Ctrl+C` **once** requests cancellation; let the operation finish.
A second signal can interrupt the restore.

If the result is uncertain:

1. Keep the backup and do not repeat the operation blindly.
2. Read the keyboard with `KEYZ_HID_MODE=read-only keyz status`. If it does not
   answer, reconnect it, then check the node and its access again
   ([Connect the keyboard](#connect-the-keyboard)).
   After repeated timeouts, plug it directly into the computer, without a USB hub.
3. If the lighting looks right, choose **Keep the current lighting** in the desktop
   app. After a restart, the button is under **Lighting > Steam games**.
4. Otherwise, close the app and, **on the same physical keyboard**, run:

   ```sh
   KEYZ_HID_MODE=enabled keyz restore ~/.local/state/keyz-elite-400/recovery-backup.json
   ```

   Adapt the path if `XDG_STATE_HOME` is set to an absolute path, or if the file is
   `preview-backup.json`. Once the restore is confirmed, move the file elsewhere. Changes stay blocked while either file
   remains.

`keyz restore` undoes a lighting change (the effect, and the brightness of the effects
shown before and after it) or known sleep and debounce values, but not both at once. It
refuses anything else, including speed and multicolor, and never restores per-key colors. If
it refuses, keep the backup. KEYZ recognizes the model, not your own keyboard: a
backup from another one can be accepted.

If a game was running, its own [recovery file](docs/games.md#recovery) is separate:
the lighting from before the game may still come back.

## Keys and macros in the keyboard

`keyz keys`, or **Keys in the keyboard** in the desktop app once
allowed there, can remap keys and store macros that the wired keyboard
runs by itself. It replaces every assignment already stored; read
[the format and its limits](docs/protocol/keys.md) first.

## Lighting per Steam game

`keyz games watch FILE` applies an effect or a brightness while a Steam game
runs, then restores the previous lighting. It was
confirmed on hardware with three games, two through Proton and a native one; see the [format and its limits](docs/games.md).
Set it up in the desktop app, under **Lighting > Steam games**.
An optional user service can [start it with your session](docs/games.md#start-with-your-session).

## Version details

Since `1.0.0`, a change which breaks the Linux commands, their JSON output or the files KEYZ
reads and writes needs a new major version. This does not cover what is still experimental:
the Windows and macOS versions, the dongle, the DCT import, and the
`KEYZ_DESKTOP_PREVIEW` option.

`keyz version` prints the version and commit. **Settings > About** in the desktop
app also shows the system details useful in a bug report; **Copy details** copies
them without your user name or custom paths. Read them before posting: a custom
system or kernel name is shown as it is.

## Offline tools

```sh
./bin/keyz profile create Office static 60 > office.json
./bin/keyz profile import office.json
./bin/keyz input-plan remap
./bin/keyz input-plan macro 2 63:1:0 63:0:100
```

The CLI can also keep a local [profile history](docs/protocol/local-history.md).
The experimental [DCT importer](docs/protocol/dct-import.md),
`keyz profile import-dct NAME PROFILE_DCT`, only converts
the selected **Respire** effect. Remapping and macros are plans only:
they do not read keystrokes, inject input, or modify the system.

See the [roadmap](ROADMAP.md), [protocol notes](docs/protocol/README.md),
[development AppImage instructions](docs/appimage.md),
[Windows trial instructions](docs/windows.md)
and [macOS trial instructions](docs/macos.md). These detailed
references are currently in French.

## License

[Apache License 2.0](LICENSE).
