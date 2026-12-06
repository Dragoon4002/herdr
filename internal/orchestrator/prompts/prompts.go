package prompts

import "embed"

//go:embed *.md
var FS embed.FS

func Get(name string) string {
	raw, err := FS.ReadFile(name + ".md")
	if err != nil {
		panic("prompts: missing " + name)
	}
	return string(raw)
}
