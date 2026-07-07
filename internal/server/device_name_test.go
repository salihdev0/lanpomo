package server

import "testing"

func TestCleanDeviceName(t *testing.T) {
	tests := map[string]string{
		"MacBook-Pro.local.": "MacBook-Pro",
		"office-imac.local":  "office-imac",
		"localhost":          "",
		"":                   "",
	}
	for input, want := range tests {
		if got := cleanDeviceName(input); got != want {
			t.Fatalf("cleanDeviceName(%q) = %q, want %q", input, got, want)
		}
	}
}
