// Copyright 2026 BWI GmbH and Dependency Controller contributors
// SPDX-License-Identifier: Apache-2.0

package fieldpath

import "strings"

// segment is one dot-separated step of a path. each is set when the step
// ends in "[*]" and the value at key is a list to step into.
type segment struct {
	key  string
	each bool
}

// Resolve returns every string value found in a nested map at a dot-notation
// path, e.g. ".spec.vpcRef.name" (leading dot is optional). A segment ending in
// "[*]" steps into every element of a list, e.g. ".spec.subnetRefs[*].name" or
// ".spec.subnetNames[*]". Missing fields, values of the wrong type and empty
// strings yield no value; a path with no match returns nil.
func Resolve(obj map[string]any, path string) []string {
	return walk(obj, parse(path))
}

func parse(path string) []segment {
	parts := strings.Split(strings.TrimPrefix(path, "."), ".")
	segs := make([]segment, 0, len(parts))
	for _, part := range parts {
		key, each := strings.CutSuffix(part, "[*]")
		segs = append(segs, segment{key: key, each: each})
	}

	return segs
}

func walk(node any, segs []segment) []string {
	if len(segs) == 0 {
		return leaf(node)
	}
	m, ok := node.(map[string]any)
	if !ok {
		return nil
	}
	if segs[0].each {
		return walkEach(m[segs[0].key], segs[1:])
	}

	return walk(m[segs[0].key], segs[1:])
}

func walkEach(node any, segs []segment) []string {
	items, _ := node.([]any)
	var out []string
	for _, item := range items {
		out = append(out, walk(item, segs)...)
	}

	return out
}

func leaf(node any) []string {
	if s, ok := node.(string); ok && s != "" {
		return []string{s}
	}

	return nil
}
