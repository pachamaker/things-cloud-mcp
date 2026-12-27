package main

import (
	"fmt"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"
)

const maxTagNames = 100

func tagNamesOption() mcp.ToolOption {
	return mcp.WithArray("tag_names", mcp.WithStringItems(), mcp.MinItems(1), mcp.MaxItems(maxTagNames), mcp.UniqueItems(true),
		mcp.Description("Existing tag names, matched exactly ignoring case. Use instead of tags. On edit this replaces all tags. Unknown or ambiguous names fail without writing."))
}

func requestedTagNames(req mcp.CallToolRequest) ([]string, error) {
	args := req.GetArguments()
	if _, ok := args["tag_names"]; !ok {
		return nil, nil
	}
	if _, ok := args["tags"]; ok {
		return nil, invalidInputf("use either tags or tag_names")
	}
	names, err := req.RequireStringSlice("tag_names")
	if err != nil || len(names) == 0 || len(names) > maxTagNames {
		return nil, invalidInputf("tag_names must contain 1 to %d strings", maxTagNames)
	}
	for i, name := range names {
		if strings.TrimSpace(name) == "" || len(name) > maxRelatedTitleBytes {
			return nil, invalidInputf("tag_names entries must be nonblank and at most %d bytes", maxRelatedTitleBytes)
		}
		for _, prev := range names[:i] {
			if strings.EqualFold(name, prev) {
				return nil, invalidInputf("duplicate tag name at position %d", i+1)
			}
		}
	}
	return names, nil
}

// Resolve inside writeMirror so a concurrent rename invalidates the checked ancestor.
func resolveWriteTags(m mirrorLookup, ids, names []string) ([]string, error) {
	if names == nil {
		return ids, nil
	}
	if len(ids) != 0 || len(names) == 0 {
		return nil, invalidInputf("supply only one nonempty tag selection")
	}
	catalog, err := m.AllTags()
	if err != nil {
		return nil, fmt.Errorf("read tag catalog: %w", err)
	}
	resolved := make([]string, 0, len(names))
	for i, name := range names {
		var id string
		matches := 0
		for _, tag := range catalog {
			if strings.EqualFold(name, tag.Title) {
				id = tag.UUID
				matches++
			}
		}
		if matches > 1 {
			return nil, invalidInputf("tag name %d is ambiguous; use things_list_tags and supply tags by UUID", i+1)
		}
		if matches == 0 {
			var hints []string
			needle := strings.ToLower(name)
			for _, tag := range catalog {
				if len(tag.Title) <= 128 && strings.Contains(strings.ToLower(tag.Title), needle) {
					hints = append(hints, fmt.Sprintf("%q", tag.Title))
					if len(hints) == 3 {
						break
					}
				}
			}
			if len(hints) > 0 {
				return nil, invalidInputf("unknown tag name %d; possible matches: %s", i+1, strings.Join(hints, ", "))
			}
			return nil, invalidInputf("unknown tag name %d; use things_list_tags to choose an existing tag", i+1)
		}
		if err := validateUUID("tag", id); err != nil {
			return nil, err
		}
		resolved = append(resolved, id)
	}
	return resolved, nil
}
