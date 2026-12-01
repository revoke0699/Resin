package platform

import (
	"fmt"
	"net"
	"regexp"
	"strings"
)

// DomainRouteTable is a compiled, ordered list of "domain pattern -> platform"
// rules. Requests entering through the owning platform whose target host
// matches a rule are routed through the rule's target platform instead.
type DomainRouteTable struct {
	rules   []domainRoute
	targets []string
}

type domainRoute struct {
	exact  string
	suffix string // ".example.com": matches example.com and all subdomains.
	glob   *regexp.Regexp
	target string
}

// ParseDomainRoute splits one "<pattern> <platform>" rule line.
func ParseDomainRoute(rule string) (pattern, target string, err error) {
	fields := strings.Fields(rule)
	if len(fields) != 2 {
		return "", "", fmt.Errorf("must be \"<domain pattern> <platform name>\"")
	}
	pattern = strings.ToLower(strings.TrimSuffix(fields[0], "."))
	target = fields[1]
	if pattern == "" || pattern == "." {
		return "", "", fmt.Errorf("domain pattern must be non-empty")
	}
	for _, c := range pattern {
		switch {
		case c >= 'a' && c <= 'z', c >= '0' && c <= '9':
		case c == '-', c == '_', c == '.', c == '*', c == '?', c == ':':
		case c > 0x7f:
		default:
			return "", "", fmt.Errorf("domain pattern contains invalid character %q", c)
		}
	}
	if err := ValidatePlatformName(target); err != nil {
		return "", "", fmt.Errorf("platform name %v", err)
	}
	return pattern, target, nil
}

// CompileDomainRoutes compiles rule lines. It returns nil for an empty list.
func CompileDomainRoutes(rules []string) (*DomainRouteTable, error) {
	if len(rules) == 0 {
		return nil, nil
	}
	table := &DomainRouteTable{rules: make([]domainRoute, 0, len(rules))}
	seen := make(map[string]struct{})
	for i, rule := range rules {
		pattern, target, err := ParseDomainRoute(rule)
		if err != nil {
			return nil, fmt.Errorf("domain_routes[%d]: %v", i, err)
		}
		route := domainRoute{target: target}
		switch {
		case strings.ContainsAny(pattern, "*?"):
			quoted := regexp.QuoteMeta(pattern)
			quoted = strings.ReplaceAll(quoted, `\*`, ".*")
			quoted = strings.ReplaceAll(quoted, `\?`, ".")
			route.glob = regexp.MustCompile("^" + quoted + "$")
		case strings.HasPrefix(pattern, "."):
			route.suffix = pattern
		default:
			route.exact = pattern
		}
		table.rules = append(table.rules, route)
		if _, ok := seen[target]; !ok {
			seen[target] = struct{}{}
			table.targets = append(table.targets, target)
		}
	}
	return table, nil
}

// Targets returns the distinct target platform names in rule order.
func (t *DomainRouteTable) Targets() []string {
	if t == nil {
		return nil
	}
	return t.targets
}

// Match returns the target platform name of the first rule matching target,
// where target is a host, host:port or bracketed IPv6 literal.
func (t *DomainRouteTable) Match(target string) (string, bool) {
	if t == nil || len(t.rules) == 0 {
		return "", false
	}
	host := domainRouteHost(target)
	if host == "" {
		return "", false
	}
	for i := range t.rules {
		rule := &t.rules[i]
		switch {
		case rule.exact != "":
			if host == rule.exact {
				return rule.target, true
			}
		case rule.suffix != "":
			if strings.HasSuffix(host, rule.suffix) || host == rule.suffix[1:] {
				return rule.target, true
			}
		case rule.glob != nil:
			if rule.glob.MatchString(host) {
				return rule.target, true
			}
		}
	}
	return "", false
}

func domainRouteHost(target string) string {
	host := strings.TrimSpace(target)
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.TrimSuffix(strings.Trim(host, "[]"), ".")
	return strings.ToLower(host)
}
