package main

import (
	"encoding/binary"
	"log"
	"os"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"
)

// english reads the compressed English DELA of Unitex: an automaton of word forms (.bin), whose
// final states point to a line of the .inf file that gives lemma and codes. It calls f with each
// form and its line, written as in a plain DELA, "form,lemma.N:p".
func english(bin, inf string, f func(line string)) {
	b, err := os.ReadFile(bin)
	if err != nil {
		log.Fatal(err)
	}
	raw, err := os.ReadFile(inf)
	if err != nil {
		log.Fatal(err)
	}
	u := make([]uint16, len(raw)/2)
	for i := range u {
		u[i] = binary.LittleEndian.Uint16(raw[2*i:])
	}
	codes := strings.Split(string(utf16.Decode(u[1:])), "\n")[1:] // without the mark of the encoding and the count
	at := func(i int) int { return int(b[i])<<16 | int(b[i+1])<<8 | int(b[i+2]) }
	var walk func(state int, form []uint16)
	walk = func(state int, form []uint16) {
		n := int(binary.BigEndian.Uint16(b[state:]))
		state += 2
		if n&0x8000 == 0 {
			word := string(utf16.Decode(form))
			for _, c := range strings.Split(strings.TrimRight(codes[at(state)], "\r"), ",") {
				if rule, tags, ok := strings.Cut(c, "."); ok && !strings.ContainsAny(word, " -',.") {
					f(word + "," + lemma(word, rule) + "." + tags)
				}
			}
			state += 3
		}
		for range n & 0x7fff {
			walk(at(state+2), append(slices.Clone(form), binary.BigEndian.Uint16(b[state:])))
			state += 5
		}
	}
	walk(4, nil)
}

// lemma applies "3y" to "countries": three letters less, then "y".
func lemma(form, rule string) string {
	digits := len(rule) - len(strings.TrimLeft(rule, "0123456789"))
	n, _ := strconv.Atoi(rule[:digits])
	r := []rune(form)
	if n > len(r) {
		log.Fatalf("%q: rule %q", form, rule)
	}
	return string(r[:len(r)-n]) + rule[digits:]
}
