package store

import (
	"context"
	"os"
	"slices"
	"testing"

	"github.com/google/uuid"

	"elenchi/db/migrations"
)

// A small graph: a → (I1) → b → (I2) → c ; x rebuts c ; y rebuts x ; z undercuts I2.
func TestTraversalsSQLAndAGE(t *testing.T) {
	url := os.Getenv("ELENCHI_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("set ELENCHI_TEST_DATABASE_URL to run database-backed tests")
	}
	ctx := context.Background()
	if _, err := migrations.Apply(ctx, url); err != nil {
		t.Fatal(err)
	}
	age := os.Getenv("ELENCHI_TEST_AGE") == "1"
	st, err := Open(ctx, url, age)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	var user uuid.UUID
	if err := st.Pool.QueryRow(ctx, `INSERT INTO app_user (id, handle) VALUES ($1, 'traversal-test')
		ON CONFLICT (handle) DO UPDATE SET handle = EXCLUDED.handle RETURNING id`, uuid.New()).Scan(&user); err != nil {
		t.Fatal(err)
	}
	debate := uuid.New()
	ids := map[string]uuid.UUID{}
	for _, k := range []string{"a", "b", "c", "x", "y", "z", "I1", "I2"} {
		ids[k] = uuid.New()
	}
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := st.Pool.Exec(ctx, q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	exec(`INSERT INTO debate (id, title, question, kind, created_by) VALUES ($1, 'traversal', 'q', 'INQUIRY', $2)`, debate, user)
	for _, k := range []string{"a", "b", "c", "x", "y", "z"} {
		exec(`INSERT INTO statement (id, text, kind, language, granularity, created_by) VALUES ($1, $2, 'FACT', 'en', 'CANONICAL', $3)`, ids[k], k, user)
		exec(`INSERT INTO debate_statement (debate_id, statement_id) VALUES ($1, $2)`, debate, ids[k])
	}
	for _, inf := range [][3]string{{"I1", "a", "b"}, {"I2", "b", "c"}} {
		exec(`INSERT INTO inference (id, debate_id, scheme, scheme_version, conclusion_id, created_by, review_status)
			VALUES ($1, $2, 'sign', '1', $3, $4, 'VALIDATED')`, ids[inf[0]], debate, ids[inf[2]], user)
		exec(`INSERT INTO inference_premise (inference_id, statement_id) VALUES ($1, $2)`, ids[inf[0]], ids[inf[1]])
	}
	exec(`INSERT INTO conflict (id, debate_id, kind, source_statement_id, target_statement_id, created_by, review_status)
		VALUES ($1, $2, 'REBUT', $3, $4, $5, 'VALIDATED')`, uuid.New(), debate, ids["x"], ids["c"], user)
	exec(`INSERT INTO conflict (id, debate_id, kind, source_statement_id, target_statement_id, created_by, review_status)
		VALUES ($1, $2, 'REBUT', $3, $4, $5, 'VALIDATED')`, uuid.New(), debate, ids["y"], ids["x"], user)
	exec(`INSERT INTO conflict (id, debate_id, kind, source_statement_id, target_inference_id, created_by, review_status)
		VALUES ($1, $2, 'UNDERCUT', $3, $4, $5, 'VALIDATED')`, uuid.New(), debate, ids["z"], ids["I2"], user)

	names := map[string]string{}
	for k, v := range ids {
		names[v.String()] = k
	}
	label := func(got []string) []string {
		out := make([]string, 0, len(got))
		for _, g := range got {
			out = append(out, names[g])
		}
		slices.Sort(out)
		return out
	}
	cases := []struct {
		t     Traversal
		start string
		want  []string
	}{
		{Downstream, "a", []string{"b", "c"}},
		{Upstream, "c", []string{"a", "b"}},
		{Attackers, "c", []string{"x", "y"}},
		{Attackers, "I2", []string{"z"}},
		{Neighbourhood, "b", []string{"I1", "I2", "a", "c", "z"}},
	}
	if age {
		snap, err := LoadSnapshot(ctx, st.Q, debate)
		if err != nil {
			t.Fatal(err)
		}
		if err := EnsureAGESchema(ctx, st); err != nil {
			t.Fatal(err)
		}
		if _, err := ProjectToAGE(ctx, st, snap); err != nil {
			t.Fatal(err)
		}
		if res, err := ProjectToAGE(ctx, st, snap); err != nil || !res.Skipped {
			t.Fatalf("unchanged snapshot must not be re-projected: %+v %v", res, err)
		}
	}
	for _, c := range cases {
		got, err := st.TraverseSQL(ctx, c.t, debate, ids[c.start])
		if err != nil {
			t.Fatal(err)
		}
		if l := label(got); !slices.Equal(l, c.want) {
			t.Errorf("SQL %s(%s) = %v, want %v", c.t, c.start, l, c.want)
		}
		if age {
			got, err := st.TraverseAGE(ctx, c.t, debate, ids[c.start])
			if err != nil {
				t.Fatal(err)
			}
			if l := label(got); !slices.Equal(l, c.want) {
				t.Errorf("AGE %s(%s) = %v, want %v", c.t, c.start, l, c.want)
			}
		}
	}
}
