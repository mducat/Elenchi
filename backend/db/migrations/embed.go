// Package migrations embeds the SQL migrations applied by cmd/migrate.
package migrations

import (
	"embed"
	"io/fs"
	"strings"
)

//go:embed *.sql
var FS embed.FS

// Latest is the number of the last migration, such as "0036": the age of a build. The API gives it with
// every answer, so that the site can tell when one of the two is older than the other.
func Latest() string {
	names, _ := fs.Glob(FS, "*.sql") // sorted
	number, _, _ := strings.Cut(names[len(names)-1], "_")
	return number
}
