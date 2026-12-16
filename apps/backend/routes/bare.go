package routes

import (
	"go.laravel.com/config"
	"go.laravel.com/routing"

	"app/handlers/connect"
	"app/handlers/jobpages"
)

// Bare serves the public job sitemap and OAuth discovery without sessions
// or CSRF. The issuer (API_URL) has no path, so its
// metadata is at the root (RFC 8414, OpenID discovery); the MCP's resource
// metadata is also under the resource's path (RFC 9728), where apps look first.
func Bare(route *routing.Router, cfg *config.Config) {
	route.Get("/sitemap-jobs.xml", jobpages.Sitemap)
	route.Get("/sitemap-browse.xml", jobpages.BrowseSitemap)
	route.Get("/.well-known/oauth-authorization-server", connect.AuthorizationServer)
	route.Get("/.well-known/openid-configuration", connect.AuthorizationServer)
	route.Get("/.well-known/oauth-protected-resource", connect.ProtectedResource)
	route.Get("/.well-known/oauth-protected-resource/v1/mcp", connect.ProtectedResource)
}
