// Command migrate applies the embedded SQL migrations in order, each in its own
// transaction, recording applied versions in schema_migrations.
package main

import (
	"context"
	"fmt"
	"net/url"
	"os"

	migrations "elenchi/db/migrations"
	"elenchi/internal/config"
)

func main() {
	dbURL := config.DatabaseURL() // reads .env like the API and worker
	fmt.Println("migrating", redact(dbURL))
	applied, err := migrations.Apply(context.Background(), dbURL)
	for _, v := range applied {
		fmt.Println("applied", v)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "migrate:", err)
		os.Exit(1)
	}
	if len(applied) == 0 {
		fmt.Println("up to date")
	}
}

// redact hides the password when printing the connection target.
func redact(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return "(unparsable DATABASE_URL)"
	}
	return u.Redacted()
}
