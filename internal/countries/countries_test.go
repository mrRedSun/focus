package countries

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestTheDataIsCompleteAndConsistent(t *testing.T) {
	codes, names, capitals := map[string]bool{}, map[string]bool{}, map[string]bool{}
	var noCapital []string
	regions := map[Region]int{}
	for _, c := range All() {
		if !regexp.MustCompile(`^[A-Z]{2}$`).MatchString(c.Code) || codes[c.Code] {
			t.Errorf("code %q is invalid or used twice", c.Code)
		}
		if c.Name == "" || c.Name != strings.TrimSpace(c.Name) || names[c.Name] {
			t.Errorf("%s: name %q is invalid or used twice", c.Code, c.Name)
		}
		if c.Capital == "" {
			noCapital = append(noCapital, c.Name)
		} else if c.Capital != strings.TrimSpace(c.Capital) || capitals[c.Capital] {
			t.Errorf("%s: capital %q is invalid or used twice", c.Code, c.Capital)
		}
		if !slices.Contains([]Region{Africa, Americas, Asia, Europe, Oceania}, c.Region) {
			t.Errorf("%s: region %q", c.Code, c.Region)
		}
		if c.Tier < WidelyKnown || c.Tier > LittleKnown {
			t.Errorf("%s: tier %d", c.Code, c.Tier)
		}
		codes[c.Code], names[c.Name], capitals[c.Capital] = true, true, true
		regions[c.Region]++
	}
	if len(codes) != 195 || len(names) != 195 || len(regions) != 5 {
		t.Errorf("%d codes, %d names, regions %v", len(codes), len(names), regions)
	}
	if want := []string{"Israel", "Nauru", "Palestine"}; !slices.Equal(noCapital, want) {
		t.Errorf("without a capital: %v, want %v", noCapital, want)
	}
	// The other seats of government would be right answers for many people,
	// so they must not be offered as wrong ones.
	for _, seat := range []string{
		"La Paz", "Cape Town", "Bloemfontein", "Colombo", "The Hague", "Lobamba", "Putrajaya", "Cotonou", "Abidjan",
		"Dar es Salaam", "Bujumbura", "Malabo", "Nusantara", "Cetinje", "Valparaíso", "Jerusalem", "Tel Aviv", "Ramallah", "Yaren",
	} {
		if capitals[seat] {
			t.Errorf("%s is listed as a capital", seat)
		}
	}
}

func TestAllReturnsACopy(t *testing.T) {
	All()[0].Name = "changed"
	if All()[0].Name == "changed" {
		t.Fatal("a caller can change the data")
	}
}

func TestEveryCountryHasAFlagAndEveryFlagACountry(t *testing.T) {
	entries, err := flagFiles.ReadDir("flags")
	if err != nil {
		t.Fatal(err)
	}
	var files, want []string
	for _, e := range entries {
		if e.Name() != "LICENSE" {
			files = append(files, e.Name())
		}
	}
	for _, c := range All() {
		want = append(want, strings.ToLower(c.Code)+".svg")
	}
	slices.Sort(want)
	if !slices.Equal(files, want) {
		t.Fatalf("flag files %v\nwant %v", files, want)
	}
	if _, err := Flag("XX"); err == nil {
		t.Fatal("a flag for an unknown country")
	}
}

// drawing are the elements a flag may use: shapes, never scripts, links,
// embedded images, styles or text.
var drawing = []string{
	"svg", "g", "defs", "use", "path", "rect", "circle", "ellipse", "clipPath", "marker", "linearGradient", "radialGradient", "stop",
}

var urlRef = regexp.MustCompile(`url\(([^)]*)\)`)

// checkSVG returns what is wrong with an SVG that is shown to people.
func checkSVG(svg []byte) (problems []string) {
	ids := map[string]bool{}
	var refs []string
	dec := xml.NewDecoder(bytes.NewReader(svg))
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return append(problems, err.Error())
		}
		switch tok := tok.(type) {
		case xml.StartElement:
			if !slices.Contains(drawing, tok.Name.Local) {
				problems = append(problems, "element "+tok.Name.Local)
			}
			for _, a := range tok.Attr {
				name := strings.ToLower(a.Name.Local)
				switch {
				case strings.HasPrefix(name, "on"):
					problems = append(problems, "event handler "+name)
				case name == "href":
					refs = append(refs, a.Value)
				case name == "id":
					if ids[a.Value] {
						problems = append(problems, "id used twice: "+a.Value)
					}
					ids[a.Value] = true
				default:
					for _, m := range urlRef.FindAllStringSubmatch(a.Value, -1) {
						refs = append(refs, m[1])
					}
				}
			}
		case xml.CharData:
			if len(bytes.TrimSpace(tok)) > 0 {
				problems = append(problems, "text "+string(tok))
			}
		case xml.Comment, xml.Directive, xml.ProcInst:
			problems = append(problems, "comment, directive or processing instruction")
		}
	}
	for _, r := range refs {
		if id, local := strings.CutPrefix(r, "#"); !local || !ids[id] {
			problems = append(problems, "reference "+r)
		}
	}
	return problems
}

func TestFlagsAreSafeAndDoNotNameTheCountry(t *testing.T) {
	for _, c := range All() {
		svg, err := Flag(c.Code)
		if err != nil {
			t.Fatal(err)
		}
		if p := checkSVG(svg); len(p) > 0 {
			t.Errorf("%s: %v", c.Name, p)
		}
		text, lower := strings.ToLower(string(svg)), strings.ToLower(c.Code)
		for _, hint := range []string{"flag-icons", `"` + lower + `-`, `#` + lower + `-`, strings.ToLower(c.Name)} {
			if strings.Contains(text, hint) {
				t.Errorf("%s: the image contains %q", c.Name, hint)
			}
		}
	}
}

func TestCheckSVGFindsUnsafeContent(t *testing.T) {
	for name, body := range map[string]string{
		"script":        `<script>alert(1)</script>`,
		"handler":       `<path onclick="x()"/>`,
		"external link": `<use href="https://example.com/a.svg#b"/>`,
		"data link":     `<use xmlns:xlink="http://www.w3.org/1999/xlink" xlink:href="data:image/png;base64,"/>`,
		"external fill": `<path fill="url(https://example.com/a)"/>`,
		"image":         `<image/>`,
		"foreign":       `<foreignObject/>`,
		"style":         `<style/>`,
		"dangling":      `<use href="#missing"/>`,
	} {
		if len(checkSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg">`+body+`</svg>`))) == 0 {
			t.Errorf("%s was not found", name)
		}
	}
}

// Three wrong options are needed after leaving out flags that look the same.
func TestEveryFlagHasEnoughSimilarOnes(t *testing.T) {
	known := map[string]bool{}
	for _, c := range All() {
		known[c.Code] = true
	}
	for _, c := range All() {
		seen := map[string]bool{c.Code: true}
		usable := 0
		for _, s := range SimilarFlags(c.Code) {
			if !known[s] || seen[s] {
				t.Errorf("%s: similar flag %q is unknown, itself or listed twice", c.Name, s)
			}
			seen[s] = true
			if !FlagsLookAlike(c.Code, s) {
				usable++
			}
		}
		if usable < 5 {
			t.Errorf("%s: only %d similar flags", c.Name, usable)
		}
	}
	if len(similarFlags) != len(known) {
		t.Errorf("%d lists for %d countries", len(similarFlags), len(known))
	}
	if ie := SimilarFlags("IE"); ie[0] != "CI" {
		t.Errorf("most similar to Ireland: %v", ie)
	}
}

func TestFlagsLookAlike(t *testing.T) {
	if !FlagsLookAlike("TD", "RO") || !FlagsLookAlike("RO", "TD") || !FlagsLookAlike("MC", "ID") || FlagsLookAlike("FR", "IT") {
		t.Fatal("look-alike flags")
	}
	codes := map[string]bool{}
	for _, c := range All() {
		codes[c.Code] = true
	}
	for _, p := range lookAlikes {
		if !codes[p[0]] || !codes[p[1]] {
			t.Errorf("unknown country in %v", p)
		}
	}
}
