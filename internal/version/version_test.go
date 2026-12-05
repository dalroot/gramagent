package version

import "testing"

func TestVersionSet(t *testing.T) {
	if Version == "" {
		t.Fatalf("Version must not be empty")
	}
}
