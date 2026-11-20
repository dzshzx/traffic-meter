// Package thirdparty carries the PawnIO IntelMSR module the executable
// embeds; NOTICE.md lists it and the other third-party components.
package thirdparty

import _ "embed"

// IntelMSR is the unmodified upstream PawnIO module. A file of the same name
// beside the executable takes precedence over it (see NOTICE.md).
//
//go:embed IntelMSR.bin
var IntelMSR []byte

// IntelMSRFileName is the module's name both here and beside the executable.
const IntelMSRFileName = "IntelMSR.bin"
