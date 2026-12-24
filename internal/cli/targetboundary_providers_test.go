package cli

// The provider table of the target boundary test. Examples name the targets outside; every case binds the
// connection to something no example names.

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strings"
)

// boundaryProvider says how the target boundary test drives one provider.
type boundaryProvider struct {
	// secrets are synthetic secrets by role, for a provider that checks their form. A value ending in six
	// zeros gets the number of the run there.
	secrets map[string]string
	baseURL string
	// addresses replace the base URL of a provider that has none.
	addresses map[string]string
	cases     []boundaryCase
	// reads matches the requests that only read although their method does not say so.
	reads *regexp.Regexp
	// answers are tried in order; a request none of them matches gets an empty object.
	answers []boundaryAnswer
	// fix holds members, as JSON, for a tool whose example or derived arguments cannot run as they are.
	fix map[string]string
	// prepare changes the arguments of every plan; serial is the number of the plan.
	prepare func(serial int64, arguments map[string]any)
	// single makes one run at a time, for a provider whose concurrent connection attempts are merged.
	single bool
}

// boundaryCase is one way to be outside the targets of a connection.
type boundaryCase struct {
	name string
	// targets is the narrow binding, control one that takes in what the arguments name; nil is no target.
	targets, control []string
	// marks are what a change to the bound targets contains, outside what one to something else contains.
	marks, outside []string
	// set replaces arguments the tool has; a case that sets some fits only a tool that has one of them.
	// fill does the same without a say in what the case fits.
	set, fill map[string]any
	// drop removes arguments, and without lists arguments a tool of the case does not have.
	drop, without []string
	// only names the tools of the case by the start of their ID, skip those another case covers.
	only, skip []string
	// watch marks a case whose arguments name no target, so the connection supplies its own. It shows a
	// violation but proves no check.
	watch bool
}

// boundaryAnswer replies to the requests whose method and decoded address, or body, match. The body may name
// groups of the match.
type boundaryAnswer struct {
	match  *regexp.Regexp
	status int
	body   string
}

func replyTo(match, body string) boundaryAnswer {
	return boundaryAnswer{match: regexp.MustCompile(match), status: http.StatusOK, body: body}
}

func (p *boundaryProvider) reply(r boundaryRequest) (int, string) {
	text := r.String()
	for _, a := range p.answers {
		if groups := a.match.FindStringSubmatchIndex(text); groups != nil {
			return a.status, string(a.match.ExpandString(nil, a.body, text, groups))
		}
	}
	return http.StatusOK, "{}"
}

func (p *boundaryProvider) isRead(r boundaryRequest) bool {
	switch r.method {
	case "GET", "HEAD", "OPTIONS", "PROPFIND", "REPORT", "SEARCH", boundaryDial:
		return true
	}
	return p.reads != nil && p.reads.MatchString(r.text)
}

// complete finishes the arguments of one plan after its case has changed them.
func (p *boundaryProvider) complete(tool string, serial int64, arguments map[string]any) {
	if members, ok := p.fix[tool]; ok {
		if err := json.Unmarshal([]byte(members), &arguments); err != nil {
			panic(fmt.Sprintf("fix of %s: %v", tool, err))
		}
	}
	if p.prepare != nil {
		p.prepare(serial, arguments)
	}
}

// fits reports whether the case is one for a tool with these properties.
func (c boundaryCase) fits(tool string, properties map[string]json.RawMessage) bool {
	has := func(name string) bool { _, ok := properties[name]; return ok }
	starts := func(prefix string) bool { return strings.HasPrefix(tool, prefix) }
	if slices.ContainsFunc(c.skip, starts) || slices.ContainsFunc(c.without, has) {
		return false
	}
	return (len(c.only) == 0 || slices.ContainsFunc(c.only, starts)) &&
		(len(c.set) == 0 || slices.ContainsFunc(slices.Collect(maps.Keys(c.set)), has))
}

// apply changes the arguments of a tool to those of the case.
func (c boundaryCase) apply(properties map[string]json.RawMessage, arguments map[string]any) {
	for _, values := range []map[string]any{c.set, c.fill} {
		for name, value := range values {
			if _, ok := properties[name]; ok {
				arguments[name] = value
			}
		}
	}
	for _, name := range c.drop {
		delete(arguments, name)
	}
}

var boundaryProviders = map[string]*boundaryProvider{
	"aws":                       boundaryAWS,
	"baserow":                   boundaryBaserow,
	"bookstack":                 boundaryBookStack,
	"dav":                       boundaryDAV,
	"excalidraw-plus":           boundaryExcalidraw,
	"forgejo":                   boundaryForge,
	"gitea":                     boundaryForge,
	"github":                    boundaryGitHub,
	"google.ads":                boundaryAds,
	"google.analytics":          boundaryAnalytics,
	"google.business-profile":   boundaryBusinessProfile,
	"google.cloud":              boundaryGoogleCloud,
	"google.merchant":           boundaryMerchant,
	"google.route-optimization": boundaryRoute,
	"google.search-console":     boundarySearchConsole,
	"google.tag-manager":        boundaryTagManager,
	"infomaniak.chat":           boundaryChat,
	"infomaniak.dav":            boundaryDAV,
	"infomaniak.drive":          boundaryDrive,
	"infomaniak.mail":           boundaryMail,
	"lexware":                   boundaryLexware,
	"mail":                      boundaryOtherMail,
	"make":                      boundaryMake,
	"matomo":                    boundaryMatomo,
	"n8n":                       boundaryN8n,
	"nextcloud":                 boundaryNextcloud,
	"penpot":                    boundaryPenpot,
	"seatable.account":          boundarySeaTableAccount,
	"seatable.base":             boundarySeaTable,
	"telegram":                  boundaryTelegram,
	"todoist":                   boundaryTodoist,
	"twenty-crm":                boundaryTwenty,
}
