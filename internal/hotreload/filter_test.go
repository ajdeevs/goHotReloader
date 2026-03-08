package hotreload

import "testing"

func TestShouldIgnoreDir(t *testing.T) {
	tests := []struct {
		path string
		want bool
	}{
		{".git", true},
		{"node_modules", true},
		{"vendor", true},
		{"bin", true},
		{".idea", true},
		{".vscode", true},
		{".cache", true},
		{"normal", false},
		{".", false},
		{"..", false},
	}

	for _, tt := range tests {
		if got := shouldIgnoreDir(tt.path); got != tt.want {
			t.Errorf("shouldIgnoreDir(%q) = %v, want %v", tt.path, got, tt.want)
		}
	}
}

func TestIsTemporaryFile(t *testing.T) {
	tests := []struct {
		name string
		want bool
	}{
		{".swp", true},
		{"#foo#", true},
		{"foo~", true},
		{"foo.tmp", true},
		{".hidden", true},
		{"normal.go", false},
	}

	for _, tt := range tests {
		if got := isTemporaryFile(tt.name); got != tt.want {
			t.Errorf("isTemporaryFile(%q) = %v, want %v", tt.name, got, tt.want)
		}
	}
}

