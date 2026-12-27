// Package probe embeds the Intel fallback sampler script.
package probe

import _ "embed"

// Intel is a POSIX shell script that emits mactop-shaped NDJSON on Intel
// Macs, where mactop itself refuses to run. See intel.sh for the fields it
// can populate.
//
//go:embed intel.sh
var Intel []byte

// Extras is a POSIX shell script that lists every process and the network
// addresses, neither of which mactop's stream has.
//
//go:embed extras.sh
var Extras string
