// Package schemas embeds the JSON Schemas (Draft 2020-12) used for deterministic
// validation of structured statements (§4.3–4.6) and of extraction output (§6.3).
package schemas

import "embed"

//go:embed *.json
var FS embed.FS
