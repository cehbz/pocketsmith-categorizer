// Package wording reads what the program says to the user from Markdown files they can edit.
package wording

import "strings"

// Read is the wording under each name in text, whose lines "- name: wording" give them.
func Read(text string) map[string]string {
	m := map[string]string{}
	for line := range strings.Lines(text) {
		if item, ok := strings.CutPrefix(line, "- "); ok {
			name, words, _ := strings.Cut(strings.TrimSpace(item), ": ")
			m[name] = words
		}
	}
	return m
}
