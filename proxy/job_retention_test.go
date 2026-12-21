package proxy

import (
	"strconv"
	"testing"
)

func TestOldestHexJobID(t *testing.T) {
	tests := []struct {
		name string
		ids  []string
		want string
	}{
		{"numeric order", []string{"f", "10", "2", "a"}, "2"},
		{"oldest sequence", []string{"42", "40", "41"}, "40"},
		{"invalid ID fallback", []string{"z", "bad"}, "bad"},
		{"empty", nil, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := oldestHexJobID(tt.ids); got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestJobRetentionKeepsNewest64(t *testing.T) {
	jobs := make(map[string]struct{})
	for i := 1; i <= 65; i++ {
		id := strconv.FormatUint(uint64(i), 16)
		jobs[id] = struct{}{}
		for len(jobs) > 64 {
			ids := make([]string, 0, len(jobs))
			for key := range jobs {
				ids = append(ids, key)
			}
			delete(jobs, oldestHexJobID(ids))
		}
	}
	if len(jobs) != 64 {
		t.Fatalf("retained %d jobs, want 64", len(jobs))
	}
	if _, ok := jobs["1"]; ok {
		t.Fatal("oldest job 1 was not evicted")
	}
	for i := 2; i <= 65; i++ {
		id := strconv.FormatUint(uint64(i), 16)
		if _, exists := jobs[id]; !exists {
			t.Fatalf("newer job %s was evicted", id)
		}
	}
}
