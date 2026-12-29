// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package htmltext

import (
	"bytes"
	"errors"
	"io"
	"slices"
	"strings"

	"golang.org/x/net/html"
)

// The HTML5 parser copies every formatting element still open, attributes
// included, into each new block that follows. A tree can be far larger than its
// markup, so it is measured first.

// TreeBudget bounds the tree of one document.
type TreeBudget struct {
	// Tokens is the most tags, texts and comments, the end included.
	Tokens int
	// Copies is the most units of formatting the parser may copy. A unit is
	// one attribute, about 48 bytes, and an element is elementUnits more.
	Copies int
}

const elementUnits = 4

// formattingTags are the elements the parser opens again after a block closed them.
var formattingTags = tagSet("a b big code em font i nobr s small strike strong tt u")

// inlineTags are empty and start no block.
var inlineTags = tagSet("br img wbr")

// phraseTags close no block. They are tracked with the formatting tags, because
// closing one also closes what is open in it.
var phraseTags = tagSet("abbr cite del ins label o:p span sub sup")

// rawTextTags hold text the tokenizer does not split, outside foreign content.
var rawTextTags = tagSet("iframe noembed noframes noscript plaintext script style textarea title xmp")

// breakoutTags end foreign content when they start.
var breakoutTags = tagSet("b big blockquote body br center code dd div dl dt em embed h1 h2 h3 h4 h5 h6 head hr i img li listing menu meta nobr ol p pre ruby s small span strong strike sub sup table tt u ul var")

// integrationTags hold ordinary HTML again inside foreign content.
var integrationTags = tagSet("annotation-xml desc foreignobject mi mn mo ms mtext title")

func tagSet(names string) map[string]bool {
	set := map[string]bool{}
	for name := range strings.FieldsSeq(names) {
		set[name] = true
	}
	return set
}

// Admits reports whether the parser stays within the budget on markup.
// scripting is the option the caller parses with.
func (b TreeBudget) Admits(markup string, scripting bool) bool {
	walk := treeWalk{tokens: html.NewTokenizer(strings.NewReader(markup)), scripting: scripting}
	for range b.Tokens {
		if walk.copied > b.Copies {
			return false
		}
		if walk.next() {
			continue
		}
		if walk.ended {
			return errors.Is(walk.tokens.Err(), io.EOF) && walk.copied <= b.Copies
		}
		return walk.copied+walk.mostCopied(len(markup)) <= b.Copies
	}
	return false
}

type heldTag struct {
	name  string
	units int
}

// treeWalk adds up the most the parser could copy.
type treeWalk struct {
	tokens    *html.Tokenizer
	scripting bool
	// line holds the tags opened since the last block tag. Each is closed by
	// its own end tag before a block can make the parser copy it.
	line []heldTag
	// open is the units of every formatting element that a block tag met open.
	// It never falls, because the parser may ignore the later end tag.
	open, copied int
	// keptLink is set once a block tag met an open a or nobr.
	keptLink bool
	// foreign is the stack of open svg or math elements.
	foreign []string
	// unsure is set once the walk cannot tell foreign content from HTML.
	unsure bool
	// ended is set at the end of the markup. A walk that stops before it met
	// text that the parser splits in one context and not in the other.
	ended bool
}

// mostCopied is the most any markup of size bytes could make the parser copy.
// It stands in for what the walk could not follow. A formatting tag gives about
// one unit a byte, a block tag takes three, and an even split copies the most.
func (w *treeWalk) mostCopied(size int) int { return (w.open + size/4) * size / 3 }

// next reads one token and reports whether the walk goes on.
func (w *treeWalk) next() bool {
	switch kind := w.tokens.Next(); kind {
	case html.ErrorToken:
		w.ended = true
		return false
	case html.CommentToken:
		// The parser reads a CDATA section as text in foreign content only.
		return !w.unsure && len(w.foreign) == 0 || !bytes.HasPrefix(w.tokens.Raw(), []byte("<![CDATA["))
	case html.StartTagToken, html.SelfClosingTagToken:
		name, more := w.tokens.TagName()
		tag := heldTag{name: string(name), units: elementUnits}
		for more {
			_, _, more = w.tokens.TagAttr()
			tag.units++
		}
		return w.start(tag, kind == html.SelfClosingTagToken)
	case html.EndTagToken:
		name, _ := w.tokens.TagName()
		w.end(string(name))
	}
	return true
}

func (w *treeWalk) start(tag heldTag, selfClosing bool) bool {
	if len(w.foreign) > 0 {
		w.startForeign(tag.name, selfClosing)
	}
	switch {
	case w.unsure:
		return w.startUnsure(tag)
	case len(w.foreign) > 0:
		// Foreign content has no raw text elements.
		w.tokens.NextIsNotRawText()
		return true
	}
	w.startHTML(tag, selfClosing)
	return true
}

// startUnsure charges a start tag as whatever costs the most.
func (w *treeWalk) startUnsure(tag heldTag) bool {
	w.block()
	if formattingTags[tag.name] {
		w.open += tag.units
		w.keptLink = w.keptLink || endsItsLike(tag.name)
	}
	return !rawTextTags[tag.name]
}

func (w *treeWalk) startHTML(tag heldTag, selfClosing bool) {
	switch {
	case tag.name == "svg" || tag.name == "math":
		w.block()
		if !selfClosing {
			w.foreign = append(w.foreign, tag.name)
		}
	case formattingTags[tag.name]:
		if endsItsLike(tag.name) && w.holdsLink() {
			// The parser ends an open one before it starts the next.
			w.block()
		}
		w.line = append(w.line, tag)
	case phraseTags[tag.name]:
		w.line = append(w.line, heldTag{name: tag.name})
	case !inlineTags[tag.name]:
		w.block()
		// A frameset takes no body, and a select may not take an svg.
		w.unsure = tag.name == "frameset" || tag.name == "select"
		if tag.name == "noscript" && !w.scripting {
			w.tokens.NextIsNotRawText()
		}
	}
}

// holdsLink reports whether an a or nobr may still be open.
func (w *treeWalk) holdsLink() bool {
	return w.keptLink || slices.ContainsFunc(w.line, func(held heldTag) bool { return endsItsLike(held.name) })
}

// endsItsLike reports a tag whose start ends an open one of the same name.
func endsItsLike(name string) bool { return name == "a" || name == "nobr" }

// startForeign follows a start tag inside svg or math.
func (w *treeWalk) startForeign(name string, selfClosing bool) {
	switch {
	case integrationTags[w.foreign[len(w.foreign)-1]] || name == "font":
		w.unsure = true
	case breakoutTags[name]:
		w.foreign = nil
	case !selfClosing:
		w.foreign = append(w.foreign, name)
	}
}

func (w *treeWalk) end(name string) {
	if len(w.foreign) > 0 && !w.unsure {
		for i, open := range slices.Backward(w.foreign) {
			if open == name {
				w.foreign = w.foreign[:i]
				return
			}
		}
		w.unsure = true
	}
	if last := len(w.line) - 1; last >= 0 && w.line[last].name == name {
		w.line = w.line[:last]
		return
	}
	w.block()
}

// block counts a tag that may close elements: whatever is open is copied into
// the content that follows.
func (w *treeWalk) block() {
	for _, tag := range w.line {
		w.open += tag.units
		w.keptLink = w.keptLink || endsItsLike(tag.name)
	}
	w.copied += w.open * (len(w.line) + 1)
	w.line = w.line[:0]
}
