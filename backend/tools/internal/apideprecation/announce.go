// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package apideprecation

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/getkin/kin-openapi/openapi3"

	policy "github.com/margince/margince/backend/internal/platform/apideprecation"
	"github.com/margince/margince/backend/internal/platform/httpserver"
)

// AnnouncementHeading titles the part of the release notes that announces deprecated operations.
const AnnouncementHeading = "Deprecated API operations"

const (
	retiredResponse = "#/components/responses/Retired"
	policyPage      = "https://github.com/margince/margince/blob/main/docs/reference/api-compatibility.md"
	reasonExtension = "x-deprecated-reason"
)

var (
	useSentence = regexp.MustCompile("(?:^| )(Use [^.]*`[^`]*/[^`]+`[^.]*[.])")
	quotedRoute = regexp.MustCompile("`(?:([A-Z]+) )?(/[^`]+)`")
	answers501  = regexp.MustCompile(`(?i)\banswers 501\b`)
)

// Operation is a deprecated operation of the contract.
type Operation struct {
	Method, Path, ID string
	// Behaviour completes "this operation ...".
	Behaviour string
	// Replacement is the contract's own sentence, empty when it names none.
	Replacement string
	// DeadReplacements are the routes Replacement names that no supported operation answers.
	DeadReplacements []string
}

func (o Operation) String() string { return o.Method + " " + httpserver.BaseURL + o.Path }

// Pending lists the deprecated operations no release has announced, by path and method.
func Pending(doc *openapi3.T) ([]Operation, error) {
	notices, err := Notices(doc)
	if err != nil {
		return nil, err
	}
	var pending []Operation
	for path, item := range doc.Paths.Map() {
		for method, op := range item.Operations() {
			notice, deprecated := notices[method+" "+httpserver.BaseURL+path]
			if !deprecated || notice.AnnouncedAt != "" {
				continue
			}
			operation := Operation{Method: method, Path: path, ID: op.OperationID, Behaviour: behaviour(op)}
			operation.Replacement, operation.DeadReplacements = replacement(doc, op)
			pending = append(pending, operation)
		}
	}
	slices.SortFunc(pending, func(a, b Operation) int {
		return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Method, b.Method))
	})
	return pending, nil
}

func behaviour(op *openapi3.Operation) string {
	if gone := op.Responses.Value("410"); gone != nil && gone.Ref == retiredResponse {
		return "already answers `410`"
	}
	// Many working operations declare a 501 for a missing setting, so the summary must say it too.
	if op.Responses.Value("501") != nil && answers501.MatchString(op.Summary) {
		return "already answers `501`"
	}
	return "still works"
}

func replacement(doc *openapi3.T, op *openapi3.Operation) (sentence string, dead []string) {
	texts := []string{op.Description}
	if reason, ok := op.Extensions[reasonExtension].(string); ok {
		texts = append(texts, reason)
	}
	for _, text := range texts {
		for _, found := range useSentence.FindAllStringSubmatch(strings.Join(strings.Fields(text), " "), -1) {
			known := false
			dead = nil
			sentence = quotedRoute.ReplaceAllStringFunc(found[1], func(quoted string) string {
				route := quotedRoute.FindStringSubmatch(quoted)
				method, path := route[1], route[2]
				item := doc.Paths.Value(path)
				if item == nil {
					return quoted
				}
				known = true
				if !supported(item, method) {
					dead = append(dead, strings.TrimSpace(method+" "+httpserver.BaseURL+path))
				}
				return strings.Replace(quoted, path, httpserver.BaseURL+path, 1)
			})
			if known {
				return sentence, dead
			}
		}
	}
	return "", nil
}

func supported(item *openapi3.PathItem, method string) bool {
	for candidate, op := range item.Operations() {
		if (method == "" || method == candidate) && !op.Deprecated {
			return true
		}
	}
	return false
}

// announcedLine starts the line that announces op, and Record looks for the same text.
func announcedLine(op Operation) string {
	return fmt.Sprintf("- `%s` (`%s`)", op, op.ID)
}

// Announcement is the Markdown that announces the operations in the release notes.
func Announcement(pending []Operation) string {
	if len(pending) == 0 {
		return "No deprecated API operation is waiting for an announcement.\n"
	}
	var out strings.Builder
	fmt.Fprintf(&out, "### %s\n\nEach operation below may be removed at the earliest %d calendar months after this release ([policy](%s)).\n\n",
		AnnouncementHeading, policy.WindowMonths, policyPage)
	for _, op := range pending {
		out.WriteString(announcedLine(op) + " " + op.Behaviour + ".")
		if op.Replacement != "" {
			out.WriteString(" " + op.Replacement)
		}
		out.WriteString("\n")
	}
	return out.String()
}
