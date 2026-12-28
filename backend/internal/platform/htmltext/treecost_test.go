// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package htmltext

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

var testBudget = TreeBudget{Tokens: 1 << 30, Copies: 4_000_000}

func TestMarkupThatMultipliesInTheTreeIsOverBudget(t *testing.T) {
	var names strings.Builder
	for i := range 50 {
		fmt.Fprintf(&names, " a%d", i)
	}
	attributes := names.String()
	open := strings.Repeat("<b"+attributes+">", 100)
	blocks := strings.Repeat("<p>x", 2000)
	for name, markup := range map[string]string{
		"formatting left open":           open + blocks,
		"closed where it does not count": strings.Repeat("<b"+attributes+"><table><tr><td></b></td></tr></table>", 100) + blocks,
		"ended by a tag it stands in":    "<span>" + open + "</span>" + blocks,
		"inside noscript":                "<noscript>" + open + blocks,
		"after a stylesheet in svg":      "<svg><style>" + open + blocks,
		"where svg and HTML look alike":  "<svg><foreignObject><p><style>" + open + blocks,
		"links that end each other":      open + strings.Repeat("<a>x", 2000),
	} {
		if testBudget.Admits(markup, false) {
			t.Errorf("%s: within budget, want over", name)
		}
	}
}

func TestOrdinaryMarkupIsWithinBudget(t *testing.T) {
	card := `<table><tr><td style="x" class="y"><a href="https://a.example" style="x" target="_blank"><img src="i.png" alt="i"></a>` +
		`<p style="x"><b>Name</b> <span style="x"><i>text</i></span><br><a href="https://b.example" style="x">More</a></p></td></tr></table>`
	for name, markup := range map[string]string{
		"a long newsletter":         strings.Repeat(card, 2000),
		"links around whole blocks": strings.Repeat(`<a href="https://a.example" style="x"><div><p>text</p></div></a>`, 300),
		"a list of bold links":      "<ul>" + strings.Repeat(`<li><strong>text <a href="https://a.example" style="x">x</a></strong></li>`, 5000) + "</ul>",
		"text pasted from Word":     strings.Repeat(`<p class="x"><b><span style="x">T<o:p></o:p></span></b></p>`, 5000),
		"an icon with a title":      `<svg viewBox="0 0 1 1"><title>Phone</title><path d="M0 0"/></svg><style>p{}</style><p>x</p>`,
		"a short odd svg":           `<svg><foreignObject><p><style>p{}</style></p></foreignObject></svg>`,
		"empty":                     "",
	} {
		if !testBudget.Admits(markup, true) {
			t.Errorf("%s: over budget, want within", name)
		}
	}
	three, four := TreeBudget{Tokens: 3, Copies: 1}, TreeBudget{Tokens: 4, Copies: 1}
	if three.Admits("<p>x</p>", true) || !four.Admits("<p>x</p>", true) {
		t.Error("the token limit must count each tag, each text and the end")
	}
}

// Every random document the walk follows to its end must have been charged at
// least what the parser then copied.
func TestTheWalkChargesEveryCopyTheParserMakes(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	names := strings.Fields("a a b b i font nobr span p p div table tr td th caption select svg math style title noscript template object li ul h1 br button foreignObject applet frameset sub ins label o:p cite")
	copies := 0
	for range 20_000 {
		var source strings.Builder
		for range 2 + r.Intn(12) {
			name := names[r.Intn(len(names))]
			switch r.Intn(8) {
			case 0, 1, 2, 3:
				fmt.Fprintf(&source, "<%s q w e r t>", name)
			case 4, 5, 6:
				fmt.Fprintf(&source, "</%s>", name)
			case 7:
				source.WriteString("text<![CDATA[<b>]]>")
			}
		}
		markup := strings.Repeat(source.String(), 1+r.Intn(12))
		body := &html.Node{Type: html.ElementNode, Data: atom.Body.String(), DataAtom: atom.Body}
		nodes, err := html.ParseFragment(strings.NewReader(markup), body)
		walk := treeWalk{tokens: html.NewTokenizer(strings.NewReader(markup)), scripting: true}
		for walk.next() {
		}
		if err != nil || !walk.ended {
			continue
		}
		copied := -strings.Count(markup, "<") * (elementUnits + 5)
		for _, node := range nodes {
			copied += formattingUnits(node)
			for child := range node.Descendants() {
				copied += formattingUnits(child)
			}
		}
		if copied > 0 {
			copies++
		}
		if copied > walk.copied {
			t.Fatalf("the parser copied at least %d units and the walk charged %d for\n%s", copied, walk.copied, markup)
		}
	}
	if copies == 0 {
		t.Error("no document made the parser copy anything, so nothing was proven")
	}
}

func formattingUnits(node *html.Node) int {
	if node.Type != html.ElementNode || node.Namespace != "" || !formattingTags[node.Data] {
		return 0
	}
	return elementUnits + len(node.Attr)
}
