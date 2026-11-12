package compose

import (
	"os"
	"regexp"
	"testing"
)

// docs/architecture.md cites fixtures by name. A rename or deletion must fail a
// test, so the documented behaviours stay tied to real captured output.
func TestArchitectureDocCitesExistingFixtures(t *testing.T) {
	b, err := os.ReadFile("../../docs/architecture.md")
	if err != nil {
		t.Fatal(err)
	}
	cited := regexp.MustCompile("`([A-Za-z0-9_]+\\.(?:json|ndjson|txt|err))`").FindAllStringSubmatch(string(b), -1)
	if len(cited) == 0 {
		t.Fatal("expected the doc to cite fixtures")
	}
	for _, m := range cited {
		if _, err := os.Stat("testdata/" + m[1]); err != nil {
			t.Errorf("docs/architecture.md cites %s, which is missing", m[1])
		}
	}
}
