# Third-party components

The Windows executable is a Go program. It statically links the Go standard
library and Go modules (mygo and its dependencies, `golang.org/x/sys`), whose
versions and checksums are fixed by `go.mod` and `go.sum`, and embeds the PawnIO
`IntelMSR.bin` module. Licence texts kept here: `LICENSE.Go.txt` (the Go
standard library and every `golang.org/x` module), `LICENSE.mygo.txt` (MIT),
`LICENSE.purego.txt` (Apache-2.0), `LICENSE.go-text-typesetting.txt` (used under
BSD-3-Clause) and `LICENSE.LGPL-2.1.txt`.

## IntelMSR.bin

A PawnIO module that exposes a whitelisted set of Intel MSRs, including
`IA32_THERM_STATUS` (`0x19C`) and `MSR_TEMPERATURE_TARGET` (`0x1A2`). This
program uses it to read the CPU core temperatures.

|                       |                                                                    |
| --------------------- | ------------------------------------------------------------------ |
| Upstream              | https://github.com/namazso/PawnIO.Modules                          |
| Release               | `0.2.10`                                                           |
| File                  | `IntelMSR.bin`                                                     |
| SHA-256               | `d6ed85d65ab17a22f813ef98207d6d537155ee2ded5976a21cb48413c9b92e5f` |
| Licence               | LGPL-2.1-or-later                                                  |
| Source bundle         | `PawnIO.Modules-0.2.10-source.zip`                                 |
| Source bundle SHA-256 | `afb96a3d6f562350d3cd0b0af1ca3dc5c3d53ff6dc4d28b15d23f015b2a4030d` |

The file is used unmodified and embedded into the executable. Placing a file
named `IntelMSR.bin` beside the executable overrides the embedded copy, which
is how the LGPL requirement to allow replacing the library is satisfied.

## PawnIO driver and PawnIOLib

Not redistributed. The driver is installed separately by the user from
https://pawnio.eu/ and `PawnIOLib.dll` is loaded from that installation.
PawnIO is GPL-2.0 with an exception for independent modules that communicate
with it solely through its device IO control interface, which is what
`PawnIOLib` does on this program's behalf.
