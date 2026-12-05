package connectors

import (
	"slices"
	"testing"
)

func TestMissing(t *testing.T) {
	for _, c := range []struct {
		name     string
		required []string
		team     [][]string
		want     []string
	}{
		{"none required", nil, [][]string{{"web"}}, []string{}},
		{"covered by one", []string{"github"}, [][]string{{"web"}, {"github", "notion"}}, []string{}},
		{"covered across team", []string{"github", "postgres"}, [][]string{{"github"}, {"postgres"}}, []string{}},
		{"partially covered", []string{"github", "aws"}, [][]string{{"github"}, {"web"}}, []string{"aws"}},
		{"empty team", []string{"slack"}, nil, []string{"slack"}},
	} {
		if got := Missing(c.required, c.team); !slices.Equal(got, c.want) {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
}

func TestSpec(t *testing.T) {
	for _, c := range []struct {
		desc     string
		required []string
		spec     string
	}{
		{"plain", nil, "plain"},
		{"ship it", []string{"github", "vercel"}, `{"description":"ship it","connectors":["github","vercel"]}`},
	} {
		s := Spec(c.desc, c.required)
		if s != c.spec {
			t.Errorf("Spec(%q) = %s", c.desc, s)
		}
		if got := FromSpec(s); !slices.Equal(got, c.required) && len(got)+len(c.required) > 0 {
			t.Errorf("FromSpec(%s) = %v", s, got)
		}
	}
	if got := Parse(" GitHub,,notion,github "); !slices.Equal(got, []string{"github", "notion"}) {
		t.Errorf("Parse: %v", got)
	}
	if Validate([]string{"github", "nope"}) == nil || Validate([]string{"aws"}) != nil {
		t.Error("Validate")
	}
}
