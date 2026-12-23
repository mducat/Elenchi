// Command definitions reports how the definitions of the dictionary rest on one another:
// words nothing defines, circles, and the distance to the basic notions, those
// adopted or, to try another list, those given as arguments.
package main

import (
	"fmt"
	"log"
	"os"
	"strings"

	"elenchi/analysis/meaning"
)

func main() {
	d, err := meaning.French()
	if err != nil {
		log.Fatal(err)
	}
	basic := os.Args[1:]
	if len(basic) == 0 {
		basic = meaning.Basic()
	}
	for _, id := range basic {
		if d.Entry(id) == nil {
			log.Fatalf("unknown entry %q", id)
		}
	}
	links := 0
	for _, id := range d.IDs() {
		links += len(d.Uses(id))
		if u := d.Unknown(id); len(u) > 0 {
			fmt.Printf("unknown words in %s: %s\n", id, strings.Join(u, ", "))
		}
	}
	for _, c := range d.Circles(basic) {
		fmt.Printf("circle of %d: %s\n", len(c), strings.Join(c, " "))
	}
	depths := d.Depths(basic)
	deepest := 0
	for _, n := range depths {
		deepest = max(deepest, n)
	}
	fmt.Printf("%d entries, %d links, %d basic, %d resting on them, at most %d steps\n", len(d.IDs()), links, len(basic), len(depths)-len(basic), deepest)
}
