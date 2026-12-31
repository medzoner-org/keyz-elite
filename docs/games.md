# Lighting per Steam game

Experimental, wired USB only. `keyz games watch` applies one setting while a
listed Steam game runs, then restores the previous lighting.

```sh
keyz games running        # numbers of the Steam games running now
keyz games watch FILE     # runs until Ctrl+C
```

`FILE` gives each Steam number either an effect name (`keyz effects`) or a
brightness of 0, 20, 40, 60, 80 or 100. See the [example](examples/games.json):
Half-Life, Counter-Strike 2 and Cyberpunk 2077. A game's number is in the address
of its store page.

- The first listed game keeps its lighting until it closes.
- If you change the lighting during the game, KEYZ is meant to keep your change.
  Going back to exactly the game's lighting cannot be told apart.
- A normal game session writes twice to the keyboard: at the start and at the end.
- `Ctrl+C` tries to restore the lighting. If the keyboard is unplugged, or after a
  crash, the next `keyz games watch` tries again.
- Nothing identifies one keyboard among several of the same model: restore on the
  one which was used for the game.
- If KEYZ is killed during the short write itself, and you then choose exactly the
  game's lighting, the next run replaces it with the original.
- Restoring stops after three writes which the keyboard does not confirm.
- Per-key colors, keys and macros are never written.

## From the desktop app

**Lighting > Steam games** lists the installed Steam games, edits
`~/.config/keyz-elite-400/games.json` and turns the service below on or off.
The app reads only Steam's local library files. The service, not
the window, writes to the keyboard. With
`KEYZ_HID_MODE=read-only` or `off`, it cannot turn the service on.

A change made in **Hardware lighting** keeps its recovery backup until you undo
it or choose **Keep the current lighting**. Until then, it blocks game lighting and
the screen says so. If you keep a lighting while a game runs, it stays when the game
closes, and the lighting from before the game is saved as
`previous-lighting-*-game.json`.

To go back to it, close the game, then run `keyz restore` with that file, in
`~/.local/state/keyz-elite-400/`. `keyz restore` refuses a file when other
settings changed too, for example the brightness of a third effect. In that case,
restore the `previous-lighting-*-0.json` file with the same date first, then the
`-game.json` file.

## Start with your session

The Debian package includes a user service, disabled by default. Save the games
file as `~/.config/keyz-elite-400/games.json`, stop any `keyz games watch` already
running, then:

```sh
systemctl --user enable --now keyz-games    # start now and at each login
journalctl --user -u keyz-games             # what it did
systemctl --user disable --now keyz-games   # stop it and restore the lighting
```

Changes to the games file, from the app or by hand, are read between two games: a
running game keeps its lighting. After a package upgrade, close your game and run
`systemctl --user restart keyz-games`.

Disable it before removing the package. It does not start without the games file,
and does not restart after an error. The keyboard must be accessible at login: see
the [optional udev rule](../README.md#optional-permanent-access).

## Recovery

The original lighting is kept in `game-lighting.json`, in
`$XDG_STATE_HOME/keyz-elite-400` (by default `~/.local/state/keyz-elite-400`).
Do not delete it: `keyz games watch` removes it after restoring.

`recovery-backup.json`, in the same directory, blocks game lighting:

- after a change from the desktop app, undo it there, choose **Keep the
  current lighting**, or follow its
  [recovery procedure](../README.md#recovery);
- after an interrupted game lighting which cannot be identified, KEYZ writes the
  original there and says so. Try `keyz restore` with that file. It
  refuses if other settings differ too: keep the file in that case. Move it away
  only once the lighting is right.

## Detection

KEYZ reads the command lines of your own processes, where Steam puts
`SteamLaunch AppId=N`. It does not open the game or its memory. No statement is
made on behalf of anti-cheat software.

## Hardware trial

On 27 December 2026, with version 0.5.0, one wired keyboard and Steam installed as
a Flatpak, Cyberpunk 2077 (Proton) switched the keyboard from `neon-stream` to
`breathe`. The previous lighting came back when the game closed. Grand Theft Auto V
Enhanced did the same with `rainbow`, through the user service. The service also
started by itself after a reboot, at login.

On 28 December 2026, with version 0.8.0, Grand Theft Auto V Enhanced was set to a
brightness instead of an effect. The user confirmed the result, and the service log
shows the lighting applied, then restored, in three runs in a row.

On 31 December 2026, with version 0.12.0 and the user service, the native Linux version of
Half-Life switched the keyboard from `neon-stream` to `static`. The user confirmed three
cases, which the service log and separate reads agree with:

- the previous lighting came back when the game closed;
- a brightness changed with Fn + ↓ during the game was kept when it closed;
- after the service was killed with `SIGKILL` during the game, the lighting stayed as it was,
  then the original came back when the service started again.

A crash during the write itself, and unplugging the keyboard during a game, have only been
tested with a simulated keyboard.
