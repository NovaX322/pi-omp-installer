package main

import (
	"fmt"
	"strings"
)

const extensionVersion = "1.7.0"

func validateExtensions(raw, version string) ([]string, error) {
	if raw == "" {
		return nil, nil
	}
	if version != extensionVersion {
		return nil, fmt.Errorf("optional extensions require Pi %s", extensionVersion)
	}
	var ids []string
	seen := make(map[string]bool)
	for _, id := range strings.Split(raw, ",") {
		if id != "context-meter" && id != "prompt-checklist" {
			return nil, fmt.Errorf("unknown Pi extension %q", id)
		}
		if !seen[id] {
			ids = append(ids, id)
			seen[id] = true
		}
	}
	return ids, nil
}
