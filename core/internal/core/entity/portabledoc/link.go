package portabledoc

import (
	"net/url"
	"regexp"
	"strings"
)

// hrefVariablePattern matches a variable token inside a link mark's href, such as
// {{rbd}} in "https://example.cl/establecimiento/{{rbd}}". The id is the same one an
// injector node carries in attrs.variableId, dynamic "group:code" ids included.
var hrefVariablePattern = regexp.MustCompile(`\{\{\s*([A-Za-z0-9_.:-]+)\s*\}\}`)

// linkSafeSchemes are the only schemes a link may resolve to once variables are
// substituted into its href.
var linkSafeSchemes = NewSet([]string{"http", "https", "mailto", "tel"})

// LinkHref returns the href of a link mark, or "" when the mark is not a link.
func LinkHref(mark Mark) string {
	if mark.Type != MarkTypeLink {
		return ""
	}
	href, _ := mark.Attrs["href"].(string)
	return href
}

// HrefVariableIDs returns the variable ids referenced by tokens in href, in order of
// appearance and without duplicates.
func HrefVariableIDs(href string) []string {
	matches := hrefVariablePattern.FindAllStringSubmatch(href, -1)
	if len(matches) == 0 {
		return nil
	}
	ids := make([]string, 0, len(matches))
	seen := make(map[string]struct{}, len(matches))
	for _, m := range matches {
		if _, ok := seen[m[1]]; ok {
			continue
		}
		seen[m[1]] = struct{}{}
		ids = append(ids, m[1])
	}
	return ids
}

// ResolveHref substitutes the variable tokens in href with the values valueOf returns.
//
// A token that is the whole href is replaced by its raw value, so a variable can hold a
// full URL; anywhere else the value is percent-encoded as a URL path component. A missing
// value becomes the empty string.
//
// The second result says whether the href may be rendered as a link. An href without
// tokens is returned unchanged and is linkable when non-empty. An href with tokens is
// linkable only when it resolves to an http(s), mailto or tel URL: anything else would
// be a broken or unsafe link, and callers render the text without one.
func ResolveHref(href string, valueOf func(variableID string) string) (string, bool) {
	if !hrefVariablePattern.MatchString(href) {
		return href, href != ""
	}

	var resolved string
	if m := hrefVariablePattern.FindStringSubmatch(href); len(m) > 1 && m[0] == strings.TrimSpace(href) {
		resolved = strings.TrimSpace(valueOf(m[1]))
	} else {
		resolved = hrefVariablePattern.ReplaceAllStringFunc(href, func(token string) string {
			id := hrefVariablePattern.FindStringSubmatch(token)[1]
			return url.PathEscape(valueOf(id))
		})
	}

	if !isSafeLinkURL(resolved) {
		return "", false
	}
	return resolved, true
}

func isSafeLinkURL(raw string) bool {
	if raw == "" {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	scheme := strings.ToLower(u.Scheme)
	if !linkSafeSchemes.Contains(scheme) {
		return false
	}
	if scheme == "http" || scheme == "https" {
		return u.Host != ""
	}
	return u.Opaque != "" || u.Path != ""
}
