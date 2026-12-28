# KEYZ Elite 400 for Linux

This unofficial configurator targets the **wired** KEYZ Elite 400.
The dongle is read-only; Bluetooth and other models are not supported. The desktop
requires GTK 3 and WebKitGTK 4.1.

## Build and try it offline

Install the prerequisites listed in the [README](../README.md), then
run:

```sh
make deps
make check
KEYZ_HID_MODE=off ./bin/keyz diagnose
KEYZ_HID_MODE=off ./bin/keyz-desktop
```

The keyboard diagram, local profiles, and input plans do not require a USB
device. Input plans **do not** read keystrokes, inject events, or remap the
keyboard. To store keys and macros in a wired keyboard, see
[`keyz keys`](protocol/keys.md). A development Debian package can be built with
`make deb VERSION=0.3.0~dev1`; it does not install permissions or a service.

## Read a connected keyboard

Run `./bin/keyz discover` to find the candidate node and follow the
[temporary ACL instructions](../README.md#connect-the-keyboard).
Confirm the path again after reconnecting. Never run the desktop as root.

```sh
KEYZ_HID_MODE=read-only ./bin/keyz status
```

The desktop can permanently change the effect and brightness, after a
confirmation. Five-second previews, and sending keys, macros or per-key colors,
are disabled by default. Read the
[recovery instructions](../README.md#lighting-and-recovery) first. Keep the private RGB backup until the original profile has
been verified. It covers the 128-byte RGB profile only, not the entire
keyboard, and should only be used with the same physical keyboard.
