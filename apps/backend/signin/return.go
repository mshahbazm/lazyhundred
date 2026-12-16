package signin

import (
	"net/url"
	"strings"
)

// LocalPath is raw as an address on this site ("/app/profile?x=1"), the only
// kind of place a sign-in may send the person on to, so no one can make our
// sign-in an open redirect. Anything else (another host, "//host", "/\host",
// which a browser reads as another site) is not.
func LocalPath(raw string) (string, bool) {
	to, err := url.Parse(raw)
	if err != nil || to.Scheme != "" || to.Host != "" || !strings.HasPrefix(to.Path, "/") ||
		strings.HasPrefix(to.Path, "//") || strings.Contains(to.Path, `\`) {
		return "", false
	}
	return to.RequestURI(), true
}
