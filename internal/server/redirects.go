package server

import (
	"encoding/csv"
	"fmt"
	"io"
	"strings"
)

// Action is what should happen to a URL from the old site.
type Action string

const (
	// ActionKeep marks a URL that the new site still serves with a 200.
	ActionKeep Action = "keep"
	// Action301 marks a URL that moved; Target holds the new path.
	Action301 Action = "301"
	// Action410 marks a URL whose content is gone for good.
	Action410 Action = "410"
)

// Rule is one row of redirects.csv.
type Rule struct {
	// OldPath is the path as it appeared on the old site. A "/*" suffix in
	// the CSV marks a subtree rule and is stripped here, setting Prefix.
	OldPath string
	Action  Action
	Target  string
	Note    string

	// Prefix reports whether the rule covers OldPath and everything below it.
	Prefix bool

	// QueryKey and QueryValue are set for non-pretty permalinks written as
	// "/?page_id=3" in the CSV. Such rules match on the query string because
	// http.ServeMux patterns cannot.
	QueryKey   string
	QueryValue string
}

// Rules is the parsed redirect table.
type Rules []Rule

// LoadRules parses redirects.csv.
//
// Blank lines and lines starting with "#" are ignored, so the file can carry
// the reasoning next to the data.
func LoadRules(r io.Reader) (Rules, error) {
	cr := csv.NewReader(r)
	cr.Comment = '#'
	cr.TrimLeadingSpace = true
	cr.FieldsPerRecord = 4

	records, err := cr.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("redirects: parse csv: %w", err)
	}
	if len(records) == 0 {
		return nil, fmt.Errorf("redirects: file is empty")
	}
	if got, want := records[0][0], "old_path"; got != want {
		return nil, fmt.Errorf("redirects: first column of header is %q, want %q", got, want)
	}

	var rules Rules
	for i, rec := range records[1:] {
		line := i + 2
		rule := Rule{
			OldPath: strings.TrimSpace(rec[0]),
			Action:  Action(strings.TrimSpace(rec[1])),
			Target:  strings.TrimSpace(rec[2]),
			Note:    strings.TrimSpace(rec[3]),
		}

		switch rule.Action {
		case ActionKeep, Action301, Action410:
		default:
			return nil, fmt.Errorf("redirects: line %d: unknown action %q", line, rule.Action)
		}
		if rule.Action == Action301 && rule.Target == "" {
			return nil, fmt.Errorf("redirects: line %d: action 301 needs a target", line)
		}
		if rule.Action != Action301 && rule.Target != "" {
			return nil, fmt.Errorf("redirects: line %d: action %q must not have a target", line, rule.Action)
		}
		if !strings.HasPrefix(rule.OldPath, "/") {
			return nil, fmt.Errorf("redirects: line %d: old_path %q must start with /", line, rule.OldPath)
		}

		if strings.HasPrefix(rule.OldPath, "/?") {
			kv := strings.SplitN(strings.TrimPrefix(rule.OldPath, "/?"), "=", 2)
			if len(kv) != 2 || kv[0] == "" {
				return nil, fmt.Errorf("redirects: line %d: %q is not a ?key=value rule", line, rule.OldPath)
			}
			rule.QueryKey, rule.QueryValue = kv[0], kv[1]
		} else if strings.HasSuffix(rule.OldPath, "/*") {
			rule.Prefix = true
			rule.OldPath = strings.TrimSuffix(rule.OldPath, "*")
		}

		rules = append(rules, rule)
	}
	return rules, nil
}

// Keep returns the rules whose action is keep.
func (rs Rules) Keep() Rules { return rs.withAction(ActionKeep) }

// Redirects returns the rules whose action is 301.
func (rs Rules) Redirects() Rules { return rs.withAction(Action301) }

// Gone returns the rules whose action is 410.
func (rs Rules) Gone() Rules { return rs.withAction(Action410) }

func (rs Rules) withAction(a Action) Rules {
	var out Rules
	for _, r := range rs {
		if r.Action == a {
			out = append(out, r)
		}
	}
	return out
}

// QueryRules returns the rules that match on a query string.
func (rs Rules) QueryRules() Rules {
	var out Rules
	for _, r := range rs {
		if r.QueryKey != "" {
			out = append(out, r)
		}
	}
	return out
}

// PathRules returns the rules that match on the path.
func (rs Rules) PathRules() Rules {
	var out Rules
	for _, r := range rs {
		if r.QueryKey == "" {
			out = append(out, r)
		}
	}
	return out
}
