package buildsmokerunner

import (
	"regexp"
	"testing"
)

// The lines come from real engine logs; the Unity one was missed by an earlier pattern.
func TestDefaultErrorPattern(t *testing.T) {
	re := regexp.MustCompile(defaultErrorPattern)
	for line, want := range map[string]bool{
		`FileNotFoundException: Could not find file "content.json"`: true,
		"NullReferenceException: Object reference not set":          true,
		"Exception: boom":                       true,
		"LogStreaming: Error: Couldn't find it": true,
		"Fatal error!":                          true,
		"Assertion failed":                      true,
		"SMOKE:menu_ready":                      false,
		"Terrorize the exceptional player":      false,
		"[Physics::Module] Initialized":         false,
	} {
		if got := re.MatchString(line); got != want {
			t.Errorf("%q: matched %v, want %v", line, got, want)
		}
	}
}
