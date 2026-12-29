// Command analyze tries the analysis module from a terminal.
//
//	analyze parse   "Fermer le centre aux voitures réduit le trafic"
//	analyze read    "Le trafic baisse, donc l’air est meilleur"
//	analyze reply   "Il faut fermer le centre" "Non, c’est trop cher"
//	analyze compare "Le trafic a baissé" "La circulation a diminué"
//	analyze shift   "La taxe réduit le trafic" "La taxe réduit le trafic pourvu que les bus suivent"  # how a claim moved
//	analyze case    "En Norvège, l'impôt a fait fuir"  # the real case that a claim rests on
//	analyze find    statements.json "Un texte…"     # [{"id": "…", "text": "…"}]
//	analyze deduce  statements.json                 # what follows from them
//	analyze answers "Faut-il fermer le centre ou instaurer un péage ?"
//
// -en reads English (a trial); -vocab adds a JSON concept dictionary; -json prints the full result.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"

	"elenchi/analysis"
	"elenchi/analysis/concept"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "analyze:", err)
		os.Exit(1)
	}
}

func run() error {
	vocab := flag.String("vocab", "", "extra concept dictionary (JSON)")
	en := flag.Bool("en", false, "read English")
	asJSON := flag.Bool("json", false, "print JSON")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: analyze [-en] [-vocab file] [-json] parse TEXT | read TEXT | reply CLAIM TEXT | compare TEXT TEXT | shift BEFORE AFTER | case TEXT | find STATEMENTS.json TEXT | deduce STATEMENTS.json | answers QUESTION")
		flag.PrintDefaults()
	}
	flag.Parse()
	var extra []concept.Dictionary
	if *vocab != "" {
		var d concept.Dictionary
		if err := readJSON(*vocab, &d); err != nil {
			return err
		}
		extra = append(extra, d)
	}
	open := analysis.French
	if *en {
		open = analysis.English
	}
	a, err := open(extra...)
	if err != nil {
		return err
	}
	var out any
	var text strings.Builder
	switch args := flag.Args(); {
	case len(args) == 2 && args[0] == "parse":
		cs := a.Parse(args[1])
		for _, c := range cs {
			fmt.Fprintf(&text, "%s\n  → %s\n", c.Text, c.Frame)
		}
		out = cs
	case len(args) == 2 && args[0] == "read", len(args) == 3 && args[0] == "reply":
		b := a.Read(args[1])
		if args[0] == "reply" {
			b = a.Reply(args[2], args[1])
		}
		for i, c := range b.Claims {
			fmt.Fprintf(&text, "%d. %s\n", i+1, c.Text)
		}
		for _, l := range b.Links {
			for _, f := range l.From {
				fmt.Fprintf(&text, "  %d %s %d (« %s »)\n", f+1, l.Kind, l.To+1, l.Cue)
			}
		}
		out = b
	case len(args) == 2 && args[0] == "answers":
		as := a.Answers(args[1])
		for _, x := range as {
			fmt.Fprintf(&text, "%s\n", x)
		}
		out = as
	case len(args) == 3 && args[0] == "compare":
		r := a.Compare(args[1], args[2])
		for _, s := range args[1:] {
			for _, c := range a.Parse(s) {
				fmt.Fprintf(&text, "%s\n  → %s\n", c.Text, c.Frame)
			}
		}
		fmt.Fprintf(&text, "%s\n", r.Verdict)
		for _, why := range r.Reasons {
			fmt.Fprintf(&text, "  - %s\n", why)
		}
		out = r
	case len(args) == 3 && args[0] == "shift":
		moves := a.Shifts(args[1], args[2])
		for _, m := range moves {
			fmt.Fprintf(&text, "%s « %s »\n", m.Kind, m.Words)
		}
		out = moves
	case len(args) == 2 && args[0] == "case":
		c := a.Case(args[1])
		fmt.Fprintln(&text, c)
		out = c
	case len(args) == 3 && args[0] == "find":
		var st []analysis.Statement
		if err := readJSON(args[1], &st); err != nil {
			return err
		}
		links := a.Find(args[2], st)
		for _, l := range links {
			fmt.Fprintf(&text, "« %s »\n  %s %s : %s\n", l.Passage.Text, l.Verdict, l.Statement.ID, l.Statement.Text)
			for _, why := range l.Reasons {
				fmt.Fprintf(&text, "  - %s\n", why)
			}
		}
		out = links
	case len(args) == 2 && args[0] == "deduce":
		var st []analysis.Statement
		if err := readJSON(args[1], &st); err != nil {
			return err
		}
		cs := a.Deduce(st)
		for _, c := range cs {
			fmt.Fprintf(&text, "%s\n  %s, from %s\n", c.Text, c.Strength, strings.Join(c.From, ", "))
			for _, s := range c.Steps {
				fmt.Fprintf(&text, "  - %s\n", s)
			}
			if len(c.Proposals) > 0 {
				fmt.Fprintf(&text, "  brought about by %s\n", strings.Join(c.Proposals, ", "))
			}
			for _, x := range c.Against {
				fmt.Fprintf(&text, "  %s %s: %s\n", x.Verdict, x.ID, strings.Join(x.Reasons, " ; "))
			}
			for _, x := range c.Disputed {
				fmt.Fprintf(&text, "  rests on a claim disputed by %s\n", x.ID)
			}
		}
		out = cs
	default:
		flag.Usage()
		os.Exit(2)
	}
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		enc.SetEscapeHTML(false)
		return enc.Encode(out)
	}
	_, err = os.Stdout.WriteString(text.String())
	return err
}

func readJSON(path string, v any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, v); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}
