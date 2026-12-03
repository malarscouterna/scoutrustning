package handler

import (
	"reflect"
	"testing"
)

func TestMergeShareChange(t *testing.T) {
	added := func(targetType, name, permission string) shareChange {
		return shareChange{Action: "added", TargetType: targetType, Name: name, Permission: permission}
	}
	removed := func(targetType, name string) shareChange {
		return shareChange{Action: "removed", TargetType: targetType, Name: name}
	}

	t.Run("distinct targets are appended", func(t *testing.T) {
		got := mergeShareChange([]shareChange{added("user", "Anna", "edit")}, added("team", "Spindlarna", "view"))
		want := []shareChange{added("user", "Anna", "edit"), added("team", "Spindlarna", "view")}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	})

	t.Run("two additions of the same target keep one entry with the latest permission", func(t *testing.T) {
		got := mergeShareChange([]shareChange{added("user", "Anna", "view")}, added("user", "Anna", "edit"))
		want := []shareChange{added("user", "Anna", "edit")}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	})

	t.Run("two removals of the same target keep one entry", func(t *testing.T) {
		got := mergeShareChange([]shareChange{removed("user", "Erik")}, removed("user", "Erik"))
		want := []shareChange{removed("user", "Erik")}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	})

	t.Run("an addition followed by a removal cancels out", func(t *testing.T) {
		got := mergeShareChange([]shareChange{added("user", "Anna", "edit")}, removed("user", "Anna"))
		if len(got) != 0 {
			t.Fatalf("expected an empty list, got %+v", got)
		}
	})

	t.Run("a removal followed by an addition becomes one addition in place", func(t *testing.T) {
		start := []shareChange{removed("user", "Erik"), added("team", "Spindlarna", "view")}
		got := mergeShareChange(start, added("user", "Erik", "edit"))
		want := []shareChange{added("user", "Erik", "edit"), added("team", "Spindlarna", "view")}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	})

	t.Run("same name with different target types are tracked separately", func(t *testing.T) {
		got := mergeShareChange([]shareChange{added("user", "Kårlaget", "edit")}, added("team", "Kårlaget", "view"))
		want := []shareChange{added("user", "Kårlaget", "edit"), added("team", "Kårlaget", "view")}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	})
}
