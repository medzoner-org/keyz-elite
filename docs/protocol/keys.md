# Keys and macros run by the keyboard (`keyz-keys-v1`)

Experimental, wired USB only. The keyboard stores the result: no program needs
to run on the computer afterwards. See the [example](../examples/keys-trial.json).

```sh
keyz keys status
keyz keys apply --accept-key-loss FILE
keyz keys reset --accept-key-loss
```

- `keys` maps a key of the diagram (`k-caps`, `k-f9`…) to either
  `{"key": CODE}`, a Linux key code, or `{"macro": "ID"}`. Every key that is not
  listed returns to its factory action.
- `macros` holds [v1 macro documents](macro-library.md). The delay of the first
  event is played between cycles, not before the first one.
- Only keys whose setting can be read back are accepted: Esc, F1 to F10, Tab,
  Caps Lock, left-hand modifiers, Space, AltGr, and most letters and digits.
  Arrows and keypad keys can only be targets.
- All macros together must fit in 252 bytes, about 60 key transitions.

**`apply` and `reset` replace every assignment and macro in the keyboard.** The
keyboard only accepts its complete table of 128 slots but returns 63 of them.
The others are always sent with their factory value, so an assignment made there
with other software is lost and cannot be backed up.

Macros are written and compared first, then the keys. The lighting profile must
not change. If a step fails, the previous readable state is sent back; the key
table is only sent again if its write was submitted. The final readback decides
whether the restore succeeded; a lighting difference is reported separately. If that also
fails, `keys not restored` is shown: run
`keyz keys reset --accept-key-loss`.

## Desktop

In **Keys → Keys in the keyboard**, choose **Allow until the app closes**. The app then
sends the same document after a confirmation. Select a key on the diagram, then another key or a
macro from the collection saved in **Macros**. The last verified document is
kept in the private file `keys-configuration.json`, next to the drawing history.
It is not a reading of the keyboard.

## Hardware trial

On 26 December 2026, the user ran `keys apply` with the
[example](../examples/keys-trial.json) from version `0.4.0-rc.2` on one wired
keyboard. They confirmed that F8, F9 and Caps Lock played their assignments,
including after unplugging and reconnecting the cable. After `keys reset`, a
separate read showed the factory keys and no macro. The same day, the user confirmed
that remapping Caps Lock to F5 and restoring the factory keys also worked from
the desktop screen. A complete power loss, with
the battery empty or switched off, was not tested.

On 29 December 2026, the user did the same from the Windows app, in a Windows 11
virtual machine: Caps Lock wrote `b`, F9 played a two-key macro, then the factory keys
came back. A separate read from Linux showed the factory keys and no macro.

On 30 December 2026, the user sent a two-key macro on F9 from the Linux app, version
`0.12.0`, and confirmed that it played. A separate read showed only F9 changed and a
stored macro, then the factory keys and no macro after **Restore factory keys**.

On 31 December 2026, the user did the same from the macOS app, before its first release, on an M5
Pro Mac. A separate read then showed the factory keys and no macro.

Keep the `WIN/IOS` switch on `WIN`: `IOS` swaps modifier keys.
