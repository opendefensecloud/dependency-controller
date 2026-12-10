// Copyright 2026 BWI GmbH and Dependency Controller contributors
// SPDX-License-Identifier: Apache-2.0

package fieldpath

import (
	"slices"
	"testing"
)

func TestResolve(t *testing.T) {
	obj := map[string]any{
		"spec": map[string]any{
			"vpcRef": map[string]any{
				"name": "my-vpc",
			},
			"count":       int64(3),
			"nested":      "not-a-map",
			"subnetRefs":  []any{map[string]any{"name": "a"}, map[string]any{"name": "b"}},
			"subnetNames": []any{"x", "y"},
			"nics": []any{
				map[string]any{"subnetRefs": []any{map[string]any{"name": "n1"}, map[string]any{"name": "n2"}}},
				map[string]any{"subnetRefs": []any{map[string]any{"name": "n3"}}},
			},
			"empty": []any{},
			"mixed": []any{
				map[string]any{"name": "ok"},
				"str",
				nil,
				int64(1),
				map[string]any{"name": int64(2)},
				map[string]any{"other": "x"},
				map[string]any{"name": ""},
			},
			"emptyName": "",
		},
	}

	tests := []struct {
		name string
		path string
		want []string
	}{
		{name: "simple nested path", path: ".spec.vpcRef.name", want: []string{"my-vpc"}},
		{name: "without leading dot", path: "spec.vpcRef.name", want: []string{"my-vpc"}},
		{name: "missing field", path: ".spec.missing.name", want: nil},
		{name: "non-string leaf", path: ".spec.count", want: nil},
		{name: "intermediate not a map", path: ".spec.nested.deep", want: nil},
		{name: "top-level missing", path: ".nothing", want: nil},
		{name: "empty path", path: "", want: nil},
		{name: "list of objects", path: ".spec.subnetRefs[*].name", want: []string{"a", "b"}},
		{name: "plain list", path: ".spec.subnetNames[*]", want: []string{"x", "y"}},
		{name: "nested lists", path: ".spec.nics[*].subnetRefs[*].name", want: []string{"n1", "n2", "n3"}},
		{name: "empty list", path: ".spec.empty[*].name", want: nil},
		{name: "mixed elements", path: ".spec.mixed[*].name", want: []string{"ok"}},
		{name: "wildcard on non-list", path: ".spec.vpcRef[*].name", want: nil},
		{name: "list without wildcard", path: ".spec.subnetRefs.name", want: nil},
		{name: "wildcard ends on objects", path: ".spec.subnetRefs[*]", want: nil},
		{name: "empty string leaf", path: ".spec.emptyName", want: nil},
		{name: "double wildcard", path: ".spec.subnetNames[*][*]", want: nil},
		{name: "missing list", path: ".spec.nope[*].name", want: nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Resolve(obj, tt.path)
			if !slices.Equal(got, tt.want) {
				t.Errorf("Resolve(%q) = %q, want %q", tt.path, got, tt.want)
			}
		})
	}
}

func TestResolve_NilObj(t *testing.T) {
	got := Resolve(nil, ".spec.name")
	if got != nil {
		t.Errorf("Resolve on nil obj = %q, want nil", got)
	}
}

func FuzzResolve(f *testing.F) {
	for _, seed := range []string{
		".spec.vpcRef.name",
		"spec.vpcRef.name",
		".spec.missing.name",
		".spec.count",
		".spec.nested.deep",
		".nothing",
		"",
		".",
		"..",
		".spec..name",
		".spec.subnetRefs[*].name",
		".spec.list[*]",
		"[*]",
		".a[*][*]",
		".a.[*]",
		".spec.list[*].x[*]",
	} {
		f.Add(seed)
	}

	obj := map[string]any{
		"spec": map[string]any{
			"vpcRef": map[string]any{"name": "my-vpc"},
			"count":  int64(3),
			"nested": "not-a-map",
			"list":   []any{"a", "b"},
			"refs":   []any{map[string]any{"name": "r"}},
			"deep": map[string]any{
				"deeper": map[string]any{"deepest": "leaf"},
			},
		},
	}

	f.Fuzz(func(_ *testing.T, path string) {
		_ = Resolve(obj, path)
		_ = Resolve(nil, path)
	})
}
