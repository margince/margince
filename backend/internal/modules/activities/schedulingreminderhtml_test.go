// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/platform/mailcopy"
)

func TestTheReminderMarkupSurvivesTheOutboundSanitizerUnchanged(t *testing.T) {
	start := time.Date(2026, 3, 2, 10, 0, 0, 0, time.UTC)
	for _, language := range []string{"en", "de", "vi"} {
		words := mailcopy.For(language)
		message := words.MeetingMessage("Demo <call>", "Agenda & notes", "Room 1", "https://app.example.test/#/book/manage-abc", start, start.Add(30*time.Minute))
		markup := message.PlainHTML()
		sanitized, err := SanitizeOutboundHTML(markup)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Join(strings.Fields(sanitized), " ") != strings.Join(strings.Fields(markup), " ") {
			t.Errorf("%s: the sanitizer changed the reminder\nbefore: %s\nafter:  %s", language, markup, sanitized)
		}
		if !strings.Contains(markup, "Demo &lt;call&gt;") || !strings.Contains(markup, "Agenda &amp; notes") {
			t.Errorf("%s: the title and description must be escaped: %s", language, markup)
		}
		_, intro, action := mailcopyWords(words)
		if strings.Count(markup, intro) != 1 || strings.Contains(markup, "Margince") || !strings.HasPrefix(markup, "<p>"+intro+"</p>") {
			t.Errorf("%s: the intro must open the markup once, with no installation name: %s", language, markup)
		}
		if !strings.Contains(markup, ">"+action+"</a></p>") || strings.Contains(markup, "<style") || strings.Contains(markup, "<html") {
			t.Errorf("%s: the action must be a paragraph of its own in plain markup: %s", language, markup)
		}
	}
}

func mailcopyWords(words mailcopy.Copy) (string, string, string) {
	message := words.MeetingMessage("t", "", "", "https://x.example.test/", time.Unix(0, 0), time.Unix(1800, 0))
	return "", message.Preheader, message.Blocks[len(message.Blocks)-1].ActionLabel
}

// The sanitizer every send from a mailbox runs flattens a document built with
// emailview.Render. No code in this package may hand it one.
func TestNoCodeInThisPackageBuildsAFullEmailDocument(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil || len(files) == 0 {
		t.Fatalf("reading the package: %v (%d files)", err, len(files))
	}
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		src, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		file, err := parser.ParseFile(token.NewFileSet(), name, src, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			if sel, ok := n.(*ast.SelectorExpr); ok && sel.Sel.Name == "Render" {
				if pkg, ok := sel.X.(*ast.Ident); ok && pkg.Name == "emailview" {
					t.Errorf("%s calls emailview.Render; mail sent from a mailbox needs Message.PlainHTML", name)
				}
			}
			return true
		})
	}
}
