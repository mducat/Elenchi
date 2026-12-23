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
	"elenchi/internal/store"
	"elenchi/internal/vocabulary"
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
	if err := syncVocabulary(context.Background(), dbURL); err != nil {
		fmt.Fprintln(os.Stderr, "migrate: vocabulary:", err)
		os.Exit(1)
	}
}

// syncVocabulary brings the shared dictionary up to the version of this binary.
func syncVocabulary(ctx context.Context, dbURL string) error {
	st, err := store.Open(ctx, dbURL, false)
	if err != nil {
		return err
	}
	defer st.Close()
	return vocabulary.Sync(ctx, st)
}

// redact hides the password when printing the connection target.
func redact(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return "(unparsable DATABASE_URL)"
	}
	return u.Redacted()
}
