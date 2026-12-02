// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind parity H3

package gates

// A wait the contract promises in prose is a header a generated client can
// read. Two places promise it. A response whose description names
// `Retry-After` declares the header, typed by the RetryAfterSeconds schema. A parameter whose description
// says a status comes "with `Retry-After`" binds every operation that takes it:
// the operation declares that status, and its response declares the header.

import (
	"regexp"
	"sort"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/margince/margince/backend/internal/shared/gatekit"
)

const (
	retryAfterSchemaRef  = "#/components/schemas/RetryAfterSeconds"
	idempotencyKeyRef    = "#/components/parameters/IdempotencyKey"
	sharedResponsePrefix = "#/components/responses/"
	sharedParamPrefix    = "#/components/parameters/"
)

// namedStatus matches a status as the contract writes one: "`503 code: ...`", "`409`" or "`503 idempotency_unavailable`".
var namedStatus = regexp.MustCompile("`([1-5][0-9][0-9])[`\\s]")

type retryAfterResponse struct {
	Ref         string `yaml:"$ref"`
	Description string `yaml:"description"`
	Headers     map[string]struct {
		Required bool `yaml:"required"`
		Schema   struct {
			Ref string `yaml:"$ref"`
		} `yaml:"schema"`
	} `yaml:"headers"`
}

// declaresRetryAfter holds the header inline and optional: openapi-typescript makes
// a header $ref required, and most answers of a shared 409 carry no wait.
func (r retryAfterResponse) declaresRetryAfter() bool {
	header, ok := r.Headers["Retry-After"]
	return ok && !header.Required && header.Schema.Ref == retryAfterSchemaRef
}

type retryAfterOperation struct {
	Parameters []struct {
		Ref string `yaml:"$ref"`
	} `yaml:"parameters"`
	Responses map[string]retryAfterResponse `yaml:"responses"`
}

type retryAfterContract struct {
	Paths      map[string]map[string]yaml.Node `yaml:"paths"`
	Components struct {
		Parameters map[string]struct {
			Description string `yaml:"description"`
		} `yaml:"parameters"`
		Responses map[string]retryAfterResponse `yaml:"responses"`
	} `yaml:"components"`
}

// waitStatuses returns the statuses a description names in a sentence that
// also names `Retry-After`.
func waitStatuses(description string) []string {
	seen := map[string]bool{}
	for _, sentence := range sentenceEnd.Split(strings.Join(strings.Fields(description), " "), -1) {
		if !strings.Contains(sentence, "`Retry-After`") {
			continue
		}
		for _, match := range namedStatus.FindAllStringSubmatch(sentence, -1) {
			seen[match[1]] = true
		}
	}
	statuses := make([]string, 0, len(seen))
	for status := range seen {
		statuses = append(statuses, status)
	}
	sort.Strings(statuses)
	return statuses
}

func TestEveryPromisedWaitIsADeclaredRetryAfterHeader(t *testing.T) {
	t.Parallel()
	raw, err := gatekit.ReadFile("api/crm.yaml")
	if err != nil {
		t.Fatalf("reading the contract: %v", err)
	}
	var doc retryAfterContract
	if err := unmarshalYAML(raw, &doc); err != nil {
		t.Fatalf("parsing the contract: %v", err)
	}
	waits := map[string][]string{}
	for name, param := range doc.Components.Parameters {
		if !strings.Contains(param.Description, "`Retry-After`") {
			continue
		}
		if waits[sharedParamPrefix+name] = waitStatuses(param.Description); len(waits[sharedParamPrefix+name]) == 0 {
			t.Errorf("parameter %s names `Retry-After` but no status in the same sentence, so the gate cannot tell which answer carries it", name)
		}
	}
	if len(waits[idempotencyKeyRef]) == 0 {
		t.Fatal("IdempotencyKey promises no status with `Retry-After`: the census read nothing, or the parameter was renamed")
	}

	var findings []string
	promised := 0
	for name, response := range doc.Components.Responses {
		if strings.Contains(response.Description, "`Retry-After`") {
			promised++
			if !response.declaresRetryAfter() {
				findings = append(findings, "components/responses/"+name+" names `Retry-After` but does not declare the header")
			}
		}
	}
	// The middleware claims a key only on these operations, so only they answer
	// the in-progress 409 the IdempotencyKey parameter describes.
	claimed := mappedIdempotentOperations(t)
	bound := 0
	for path, item := range doc.Paths {
		var shared retryAfterOperation
		if node, ok := item["parameters"]; ok {
			if err := node.Decode(&shared.Parameters); err != nil {
				t.Fatalf("%s parameters: %v", path, err)
			}
		}
		for method, node := range item {
			if !httpMethods[method] {
				continue
			}
			var op retryAfterOperation
			if err := node.Decode(&op); err != nil {
				t.Fatalf("%s %s: %v", method, path, err)
			}
			where := method + " " + path
			for status, response := range op.Responses {
				if response.Ref == "" && strings.Contains(response.Description, "`Retry-After`") {
					promised++
					if !response.declaresRetryAfter() {
						findings = append(findings, where+" answers "+status+" naming `Retry-After` but does not declare the header")
					}
				}
			}
			for _, param := range append(shared.Parameters, op.Parameters...) {
				if param.Ref == idempotencyKeyRef && !claimed[strings.ToUpper(method)+" /v1"+path] {
					continue
				}
				for _, status := range waits[param.Ref] {
					bound++
					response, ok := op.Responses[status]
					if name, isShared := strings.CutPrefix(response.Ref, sharedResponsePrefix); isShared {
						response = doc.Components.Responses[name]
					}
					if !ok || !response.declaresRetryAfter() {
						findings = append(findings, where+" takes "+strings.TrimPrefix(param.Ref, sharedParamPrefix)+", which promises "+
							status+" with `Retry-After`, but its "+status+" is missing or does not declare the header")
					}
				}
			}
		}
	}
	if promised < 3 || bound < 100 {
		t.Fatalf("read %d responses naming `Retry-After` and %d operation statuses bound by a parameter: the census stopped reading the contract", promised, bound)
	}
	sort.Strings(findings)
	for _, finding := range findings {
		t.Errorf("%s. Add `Retry-After: { schema: { $ref: '%s' } }` under the response's headers, or reference a shared response that has it.", finding, retryAfterSchemaRef)
	}
}

func TestWaitStatusesReadsOnlyTheSentencesThatNameTheHeader(t *testing.T) {
	t.Parallel()
	for description, want := range map[string]string{
		"A reused key returns `409 code: conflict` (do not retry). A stop answers `503 code: request_timed_out` with\n`Retry-After`. Then resend.": "503",
		"Two more `409` codes: `in_progress` carries `Retry-After`; resend. A timeout is `503` with `Retry-After`.":                                "409 503",
		"The same key answers `409 conflict`. Nothing here waits.":                                                                                 "",
		"The key is held for 24h and `Retry-After` says 100 seconds.":                                                                              "",
	} {
		if got := strings.Join(waitStatuses(description), " "); got != want {
			t.Errorf("waitStatuses(%q) = %q, want %q", description, got, want)
		}
	}
}
