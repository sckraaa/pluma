// Package schema holds the TL schemas the codec is generated from: a copy of
// tdesktop's api.tl for every layer served (api_<layer>.tl), Pluma's own
// fields of Telegram's constructors (pluma.tl) and Pluma's own constructors
// and methods (pluma_own.tl). Tests read them from here, so that they check
// the very text tools/tllayergen was run on.
package schema

import "embed"

// Files are the schemas, by file name.
//
//go:embed api_*.tl pluma.tl pluma_own.tl
var Files embed.FS

// Own is the name of the file of Pluma's own constructors and methods.
const Own = "pluma_own.tl"
