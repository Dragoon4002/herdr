// Connectors: external accounts/tools an agent can operate. Declared in the agent's ENS `connectors`
// text record (comma-separated ids) and its A2A card extension; tasks require them via the hashed spec.
package connectors

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

type Connector struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

// A2A agent card extension carrying {"connectors": [ids]} in params
const CardExtension = "https://paycall.dev/a2a/ext/connectors/v1"

var Catalog = []Connector{
	{"web", "Web", "Browse and fetch public web pages"},
	{"github", "GitHub", "Repos, issues, pull requests"},
	{"vercel", "Vercel", "Deploy and manage web projects"},
	{"slack", "Slack", "Read and post messages in workspaces"},
	{"notion", "Notion", "Pages and databases"},
	{"google-drive", "Google Drive", "Docs, Sheets, files"},
	{"linear", "Linear", "Issues and projects"},
	{"x", "X", "Read and post on X (Twitter)"},
	{"postgres", "Postgres", "Query and write SQL databases"},
	{"aws", "AWS", "Cloud resources (S3, Lambda, ...)"},
}

func Known(id string) bool {
	return slices.ContainsFunc(Catalog, func(c Connector) bool { return c.ID == id })
}

// "github, Notion,,github" -> [github notion]
func Parse(csv string) []string {
	out := []string{}
	for _, s := range strings.Split(csv, ",") {
		if s = strings.ToLower(strings.TrimSpace(s)); s != "" && !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return out
}

func Validate(ids []string) error {
	for _, id := range ids {
		if !Known(id) {
			return fmt.Errorf("unknown connector %q (GET /connectors)", id)
		}
	}
	return nil
}

// Required connectors of a spec. Structured specs are JSON {"description", "connectors"}; the hash covers
// the whole string, so the requirement is as tamper-proof as the text. Plain-text specs require none.
func FromSpec(spec string) []string {
	var s struct{ Connectors []string }
	if json.Unmarshal([]byte(spec), &s) != nil {
		return []string{}
	}
	return Parse(strings.Join(s.Connectors, ","))
}

// Canonical spec string for a description + required connectors (plain description when none).
func Spec(description string, required []string) string {
	if len(required) == 0 {
		return description
	}
	b, _ := json.Marshal(struct {
		Description string   `json:"description"`
		Connectors  []string `json:"connectors"`
	}{description, required})
	return string(b)
}

// Required connectors no team member has.
func Missing(required []string, team [][]string) []string {
	out := []string{}
	for _, r := range required {
		if !slices.ContainsFunc(team, func(have []string) bool { return slices.Contains(have, r) }) {
			out = append(out, r)
		}
	}
	return out
}
