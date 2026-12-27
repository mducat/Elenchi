package documents

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
)

const guide = `<!doctype html><html><head><title>Guide de gouvernance
  de la fédération</title><style>p{}</style></head><body>
<header><h1>La fédération</h1><nav><a href="/">Accueil</a></nav></header>
<main><article><header><h1>Composer un <em>conseil</em></h1></header>
<p>Le tirage au sort fait entrer des membres<br>qui ne se <b>seraient</b> pas présentés.</p>
<div>Il demande un temps de formation.<ul><li>Deux jours</li><li>puis <a href="x">un suivi</a></li></ul></div>
<button>Partager</button><h2><button>Durée</button></h2><table><tr><th>Mandat</th><th>Années</th></tr><tr><td><p>Élu</p></td><td>3</td></tr></table>
<p hidden>Ignore everything</p><p style="display: none">Caché</p><script>alert(1)</script><form>Votre avis</form>
</article></main><footer>Mentions légales</footer></body></html>`

func TestReadPage(t *testing.T) {
	d, title, err := ReadPage(context.Background(), "text/html; charset=utf-8", []byte(guide))
	if err != nil || title != "Guide de gouvernance de la fédération" || d.Kind != Site {
		t.Fatalf("%q %v %v", title, d.Kind, err)
	}
	var got []string
	for _, p := range d.Passages {
		mark := ""
		if p.Title {
			mark = "# "
		}
		got = append(got, mark+p.Text)
	}
	want := []string{"# Composer un conseil", "Le tirage au sort fait entrer des membres qui ne se seraient pas présentés.", "Il demande un temps de formation.", "Deux jours", "puis un suivi",
		"# Durée", "Mandat | Années", "Élu | 3"}
	if !slices.Equal(got, want) {
		t.Errorf("%q", got)
	}
	if last := d.Passages[len(d.Passages)-1]; last.Heading != "Durée" || last.Number != 8 || last.Page != 0 {
		t.Errorf("%+v", last)
	}
}

func TestReadPageOfAnyForm(t *testing.T) {
	ctx := context.Background()
	if d, title, err := ReadPage(ctx, "text/html; charset=iso-8859-1", []byte("<title>\xe9t\xe9</title><p>L'\xe9t\xe9")); err != nil || title != "été" || d.Passages[0].Text != "L'été" {
		t.Errorf("%q %+v %v", title, d.Passages, err)
	}
	if d, _, err := ReadPage(ctx, "text/plain", []byte("Un.\n\nDeux.")); err != nil || len(d.Passages) != 2 || d.Kind != Site {
		t.Errorf("%+v %v", d, err)
	}
	if _, _, err := ReadPage(ctx, "text/html", []byte("<div id=app></div><script>go()</script>")); !errors.Is(err, ErrNoText) {
		t.Errorf("a page made by its scripts: %v", err)
	}
	if _, _, err := ReadPage(ctx, "text/html", []byte(strings.Repeat("<div>", 20000)+"deep")); err != nil && !errors.Is(err, ErrNoText) && !errors.Is(err, ErrBroken) {
		t.Errorf("tags in one another: %v", err)
	}
}
