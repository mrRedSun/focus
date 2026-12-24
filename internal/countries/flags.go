package countries

import (
	"embed"
	"fmt"
	"strings"
)

// The files are unchanged copies from flag-icons; flags/README.md has the
// version. The licence text ships inside the binary with them.
//
//go:embed flags/*.svg flags/LICENSE
var flagFiles embed.FS

// Flag returns the SVG flag of a country. The country's code, which the
// source uses in its element IDs, is taken out, so the image does not say
// whose flag it is.
func Flag(code string) ([]byte, error) {
	lower := strings.ToLower(code)
	b, err := flagFiles.ReadFile("flags/" + lower + ".svg")
	if err != nil {
		return nil, fmt.Errorf("flag of %q: %w", code, err)
	}
	return []byte(strings.NewReplacer(
		`id="flag-icons-`+lower+`"`, `id="flag"`,
		`id="`+lower+`-`, `id="`,
		`#`+lower+`-`, `#`,
	).Replace(string(b))), nil
}

// lookAlikes are the pairs of flags that cannot be told apart by looking,
// only by their shades or proportions.
var lookAlikes = [][2]string{
	{"ID", "MC"}, // Indonesia, Monaco
	{"LU", "NL"}, // Luxembourg, Netherlands
	{"RO", "TD"}, // Romania, Chad
}

// FlagsLookAlike reports whether two countries' flags look the same.
func FlagsLookAlike(a, b string) bool {
	for _, p := range lookAlikes {
		if p == [2]string{a, b} || p == [2]string{b, a} {
			return true
		}
	}
	return false
}
