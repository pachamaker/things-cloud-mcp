package main

import (
	things "github.com/arthursoares/things-cloud-sdk"
	"testing"
)

func TestKI39ParentChain(t *testing.T) {
	a, b, c := generateUUID(), generateUUID(), generateUUID()
	for _, tc := range []struct {
		name, parent string
		parents      []string
		valid        bool
	}{
		{"self", a, nil, false}, {"descendant", b, []string{a}, false}, {"existing loop", b, []string{b}, false},
		{"unknown", b, []string{generateUUID()}, false}, {"unrelated", b, []string{c}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := fakeMirror{tasks: map[string]*things.Task{a: {UUID: a}, b: {UUID: b, ParentTaskIDs: tc.parents}, c: {UUID: c, Type: things.TaskTypeProject}}}
			err := checkAncestry(m, a, tc.parent)
			if (err == nil) != tc.valid {
				t.Fatalf("validation: %v", err)
			}
		})
	}
}
func TestKI39HeadingRequiresProject(t *testing.T) {
	for _, id := range []string{"", "none"} {
		if _, err := createHeading("Example", id); !isInvalidInput(err) {
			t.Fatal("missing project accepted")
		}
	}
}
