// Package cloudflarepack embeds the Cloudflare content pack. Its files are
// laid out as they are installed under .pudl/.
package cloudflarepack

import "embed"

//go:embed schema populators
var Files embed.FS
