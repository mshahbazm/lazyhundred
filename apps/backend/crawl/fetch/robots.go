package fetch

import (
	"context"
	"regexp"
	"strings"

	"app/crawl/fail"
)

// robots.txt, read the way the big crawlers do (RFC 9309): the group naming
// our user agent wins over `*`, the longest matching rule wins, Allow wins a
// tie, `*` and a trailing `$` are wildcards. No robots.txt (4xx) = all allowed.

const robotsAgent = "lazyhundredjobcrawler"

// A longer rule is junk (or hostile): skipped.
const maxRobotsPattern = 512

// maxSitemaps: the sitemaps of one robots.txt that are kept.
const maxSitemaps = 5

// Robots says whether a path (with its query) may be fetched.
type Robots func(pathAndQuery string) bool

type robotsRule struct {
	allow   bool
	pattern string
}

var (
	robotsLine = regexp.MustCompile(`(?i)^([a-z-]+)\s*:\s*(.*)$`)
	stars      = regexp.MustCompile(`\*+`)
)

// ParseRobots reads a robots.txt.
func ParseRobots(text string) Robots {
	type group struct {
		agents []string
		rules  []robotsRule
	}
	var groups []*group
	var current *group
	lastWasAgent := false
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(strings.SplitN(strings.TrimSuffix(raw, "\r"), "#", 2)[0])
		m := robotsLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		field, value := strings.ToLower(m[1]), strings.TrimSpace(m[2])
		if field == "user-agent" {
			if current == nil || !lastWasAgent {
				current = &group{}
				groups = append(groups, current)
			}
			current.agents = append(current.agents, strings.ToLower(value))
			lastWasAgent = true
			continue
		}
		lastWasAgent = false
		if current == nil || (field != "allow" && field != "disallow") || value == "" || len(value) > maxRobotsPattern {
			continue
		}
		current.rules = append(current.rules, robotsRule{allow: field == "allow", pattern: stars.ReplaceAllString(value, "*")})
	}
	pick := func(match func(agent string) bool) []robotsRule {
		var rules []robotsRule
		for _, g := range groups {
			for _, a := range g.agents {
				if match(a) {
					rules = append(rules, g.rules...)
					break
				}
			}
		}
		return rules
	}
	rules := pick(func(a string) bool { return strings.SplitN(a, "/", 2)[0] == robotsAgent })
	if len(rules) == 0 {
		rules = pick(func(a string) bool { return a == "*" })
	}
	return func(path string) bool {
		var best *robotsRule
		for i := range rules {
			r := &rules[i]
			if !robotsMatch(r.pattern, path) {
				continue
			}
			if best == nil || len(r.pattern) > len(best.pattern) || (len(r.pattern) == len(best.pattern) && r.allow) {
				best = r
			}
		}
		return best == nil || best.allow
	}
}

// robotsMatch says whether a rule matches the start of path (`*` = any run, a
// trailing `$` = the end). Two pointers with one backtrack point: at most
// pattern × path steps, never the blow-up a regex can have on a hostile file.
func robotsMatch(pattern, path string) bool {
	anchored := strings.HasSuffix(pattern, "$")
	p := strings.TrimSuffix(pattern, "$")
	i, j, star, mark := 0, 0, -1, 0
	for i < len(path) {
		switch {
		case j < len(p) && p[j] != '*' && p[j] == path[i]:
			i++
			j++
		case j < len(p) && p[j] == '*':
			j++
			star, mark = j, i
		case j == len(p) && !anchored:
			return true // a rule matches a prefix
		case star >= 0:
			j = star
			mark++
			i = mark
		default:
			return false
		}
	}
	for j < len(p) && p[j] == '*' {
		j++
	}
	return j == len(p)
}

// ParseSitemaps is the sitemap addresses a robots.txt names (https or http, at most maxSitemaps).
func ParseSitemaps(text string) []string {
	var out []string
	for _, raw := range strings.Split(text, "\n") {
		m := robotsLine.FindStringSubmatch(strings.TrimSpace(strings.SplitN(strings.TrimSuffix(raw, "\r"), "#", 2)[0]))
		if m == nil || !strings.EqualFold(m[1], "sitemap") {
			continue
		}
		if v := strings.TrimSpace(m[2]); (strings.HasPrefix(v, "https://") || strings.HasPrefix(v, "http://")) && len(v) <= maxRobotsPattern {
			out = append(out, v)
		}
		if len(out) == maxSitemaps {
			break
		}
	}
	return out
}

// FetchRobots reads the rules for one origin (https://host). An error means
// robots.txt couldn't be read for another reason than "there is none".
func (c *Client) FetchRobots(ctx context.Context, origin string) (Robots, error) {
	robots, _, err := c.FetchRobotsFile(ctx, origin)
	return robots, err
}

// FetchRobotsFile is FetchRobots with the sitemaps the file names (none when there is no file).
func (c *Client) FetchRobotsFile(ctx context.Context, origin string) (Robots, []string, error) {
	text, err := c.Text(ctx, origin+"/robots.txt", Header("Accept", "text/plain, */*;q=0.5"))
	if err != nil {
		if s := fail.Status(err); fail.Is404(err) || (s >= 400 && s < 500) {
			return func(string) bool { return true }, nil, nil
		}
		return nil, nil, err
	}
	return ParseRobots(text), ParseSitemaps(text), nil
}
