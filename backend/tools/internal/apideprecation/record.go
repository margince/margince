// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package apideprecation

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/getkin/kin-openapi/openapi3"
	"golang.org/x/mod/semver"
	"gopkg.in/yaml.v3"

	policy "github.com/margince/margince/backend/internal/platform/apideprecation"
)

// Release is what GitHub's release endpoint says about a release.
type Release struct {
	Tag         string `json:"tag_name"`
	Draft       bool   `json:"draft"`
	Prerelease  bool   `json:"prerelease"`
	PublishedAt string `json:"published_at"`
	Notes       string `json:"body"`
}

// ReadRelease refuses a release that cannot start a notice window.
func ReadRelease(r io.Reader, tag string) (Release, error) {
	var release Release
	if err := json.NewDecoder(r).Decode(&release); err != nil {
		return Release{}, fmt.Errorf("read the GitHub release: %w", err)
	}
	switch {
	case release.Tag != tag:
		return Release{}, fmt.Errorf("GitHub answered with release %q, not %q; pass the tag of the release", release.Tag, tag)
	case release.Draft || release.PublishedAt == "":
		return Release{}, fmt.Errorf("%s is a draft; publish it first, because the notice window starts at publication", tag)
	case release.Prerelease || !semver.IsValid(tag) || semver.Prerelease(tag) != "":
		return Release{}, fmt.Errorf("%s is not a stable release such as v1.1.0; announce the operations in the next stable release and record that one", tag)
	}
	return release, nil
}

var markdownHeading = regexp.MustCompile(`^ {0,3}(#{1,6})[ \t]+(.*?)[ \t#]*$`)

// announcement is what the notes hold under AnnouncementHeading. A line elsewhere,
// such as a bug fix, can name the same route and operationId and announces nothing.
func (r Release) announcement() (lines []string, found bool) {
	level := 0
	for line := range strings.Lines(r.Notes) {
		line = strings.TrimRight(line, "\r\n")
		if heading := markdownHeading.FindStringSubmatch(line); heading != nil {
			depth := len(heading[1])
			if depth <= level {
				level = 0
			}
			if level == 0 && heading[2] == AnnouncementHeading {
				level, found = depth, true
				continue
			}
		}
		if level > 0 {
			lines = append(lines, line)
		}
	}
	return lines, found
}

// announces needs the route and the operationId on one line: a note such as
// "`GET /v1/digest` answers 501" names a route and announces no deprecation.
func announces(lines []string, op Operation) bool {
	route := regexp.MustCompile(regexp.QuoteMeta(op.String()) + `(?:[^\w/{}-]|$)`)
	id := regexp.MustCompile(`\b` + regexp.QuoteMeta(op.ID) + `\b`)
	return slices.ContainsFunc(lines, func(line string) bool {
		return route.MatchString(line) && id.MatchString(line)
	})
}

// Recording is a contract with a release's notices, and what became of each pending operation.
type Recording struct {
	Contract []byte
	Dated    []Operation
	// MarkedLater were not deprecated in the contract at the release's tag.
	MarkedLater []Operation
	// Unannounced were deprecated at the tag, and the release notes do not announce them.
	Unannounced []Operation
}

// Record dates each pending operation that release announced, and changes no other byte of the contract.
func Record(contract, atTag []byte, release Release, now time.Time) (Recording, error) {
	before, err := openapi3.NewLoader().LoadFromData(contract)
	if err != nil {
		return Recording{}, fmt.Errorf("read the contract: %w", err)
	}
	tagged, err := openapi3.NewLoader().LoadFromData(atTag)
	if err != nil {
		return Recording{}, fmt.Errorf("read the contract at %s: %w", release.Tag, err)
	}
	pending, err := Pending(before)
	if err != nil {
		return Recording{}, err
	}
	announced, _ := release.announcement()
	result := Recording{Contract: contract}
	for _, op := range pending {
		item := tagged.Paths.Value(op.Path)
		switch {
		case item == nil || item.GetOperation(op.Method) == nil || !item.GetOperation(op.Method).Deprecated:
			result.MarkedLater = append(result.MarkedLater, op)
		case !announces(announced, op):
			result.Unannounced = append(result.Unannounced, op)
		default:
			result.Dated = append(result.Dated, op)
		}
	}
	if len(result.Dated) == 0 {
		return result, refuseSilentRelease(before, result, release)
	}
	if result.Contract, err = insertNotices(contract, result.Dated, release); err != nil {
		return Recording{}, err
	}
	return result, checkRecording(before, result, release, now)
}

func refuseSilentRelease(contract *openapi3.T, result Recording, release Release) error {
	notices, err := Notices(contract)
	if err != nil || len(result.Unannounced) == 0 {
		return err
	}
	for _, notice := range notices {
		if notice.Release == release.Tag {
			return nil
		}
	}
	var names []string
	for _, op := range result.Unannounced {
		names = append(names, fmt.Sprintf("  %s (%s)", op, op.ID))
	}
	missing := fmt.Sprintf("have no heading %q", AnnouncementHeading)
	if _, found := release.announcement(); found {
		missing = fmt.Sprintf("list no deprecated operation with its route and operationId under %q", AnnouncementHeading)
	}
	return fmt.Errorf("the notes of %s %s, so it started no notice window; announce these in the next release:\n%s",
		release.Tag, missing, strings.Join(names, "\n"))
}

func checkRecording(before *openapi3.T, result Recording, release Release, now time.Time) error {
	after, err := openapi3.NewLoader().LoadFromData(result.Contract)
	if err != nil {
		return fmt.Errorf("the contract does not parse with the notices added: %w", err)
	}
	notices, err := Notices(after)
	if err != nil {
		return err
	}
	want := policy.Notice{Release: release.Tag, AnnouncedAt: release.PublishedAt}
	for _, op := range result.Dated {
		if notices[op.String()] != want {
			return fmt.Errorf("%s: the notice did not land on the operation; write its %s by hand", op, policy.NoticeExtension)
		}
	}
	return CheckChanges(before, after, "", now)
}

func insertNotices(contract []byte, ops []Operation, release Release) ([]byte, error) {
	var root yaml.Node
	if err := yaml.Unmarshal(contract, &root); err != nil {
		return nil, err
	}
	if len(root.Content) == 0 {
		return nil, errors.New("the contract is empty")
	}
	_, paths := member(root.Content[0], "paths")
	indentAfter := map[int]string{}
	for _, op := range ops {
		_, item := member(paths, op.Path)
		_, body := member(item, strings.ToLower(op.Method))
		key, value := member(body, "deprecated")
		if key == nil || body.Style&yaml.FlowStyle != 0 {
			return nil, fmt.Errorf("%s: write the operation as an indented block with its own `deprecated: true` line, then run this again", op)
		}
		indentAfter[value.Line] = strings.Repeat(" ", key.Column-1)
	}

	var out bytes.Buffer
	number := 0
	for line := range bytes.Lines(contract) {
		number++
		out.Write(line)
		indent, marked := indentAfter[number]
		if !marked {
			continue
		}
		newline := "\n"
		if bytes.HasSuffix(line, []byte("\r\n")) {
			newline = "\r\n"
		}
		block := indent + policy.NoticeExtension + ":" + newline +
			indent + "  release: " + release.Tag + newline +
			indent + "  announced_at: '" + release.PublishedAt + "'"
		if bytes.HasSuffix(line, []byte("\n")) {
			block += newline
		} else {
			block = newline + block
		}
		out.WriteString(block)
	}
	return out.Bytes(), nil
}

func member(mapping *yaml.Node, name string) (key, value *yaml.Node) {
	if mapping == nil || mapping.Kind != yaml.MappingNode {
		return nil, nil
	}
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if mapping.Content[i].Value == name {
			return mapping.Content[i], mapping.Content[i+1]
		}
	}
	return nil, nil
}
