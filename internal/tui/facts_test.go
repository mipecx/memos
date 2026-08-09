package tui

import (
	"reflect"
	"testing"
)

func TestSelectedFacts(t *testing.T) {
	facts := []string{"a", "b", "c"}

	tests := []struct {
		choice string
		want   []string
	}{
		{"n", nil},
		{"", nil},
		{"all", facts},
		{"1", []string{"a"}},
		{"1,3", []string{"a", "c"}},
		{"2, 3", []string{"b", "c"}},
		{"9", nil},
	}

	for _, tt := range tests {
		got := selectedFacts(tt.choice, facts)
		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("selectedFacts(%q) = %v, want %v", tt.choice, got, tt.want)
		}
	}
}
