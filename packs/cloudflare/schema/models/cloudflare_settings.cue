package models

// Cloudflare pack settings. Both have a default, so the live collectors
// need only the token in PUDL_CLOUDFLARE_TOKEN. Override them in another
// file of package models, e.g. .pudl/schema/settings.cue.

// The Cloudflare API origin. pudl sends the token there and nowhere else.
_cloudflareAPI: *"https://api.cloudflare.com" | =~"^https://[^/?#@]+$"

// The request that verifies the token. The default is for a user API
// token. For an account API token, name its account:
//
//	_cloudflareTokenVerify: "/client/v4/accounts/<account id>/tokens/verify"
_cloudflareTokenVerify: *"/client/v4/user/tokens/verify" |
	=~"^/client/v4/accounts/[0-9a-f]{32}/tokens/verify$"
