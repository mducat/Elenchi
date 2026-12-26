package migrations

import (
	"os"
	"strings"
	"testing"
)

// The site says when the API that answers it is older: it has to know the last migration too.
func TestTheSiteKnowsTheLastMigration(t *testing.T) {
	src, err := os.ReadFile("../../../frontend/src/lib/session.svelte.ts")
	if err != nil {
		t.Fatal(err)
	}
	if want := "const BUILD = '" + Latest() + "'"; !strings.Contains(string(src), want) {
		t.Fatalf("frontend/src/lib/session.svelte.ts must say %s", want)
	}
}
