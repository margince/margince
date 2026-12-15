// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind falsification H2

package gates

// Registration probes compile the real generated constraint through a source overlay.

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// jobKindProbeSource is one extra file for internal/compose that registers a
// single kind through the sanctioned door. A DECLARED args type must compile,
// and the undeclared one beside it must not. The suffix keeps apart the names
// of probes built together. The undeclared type is in every probe, so the
// probes differ only in the type argument.
const jobKindProbeSource = `package compose

import (
	"context"

	"github.com/riverqueue/river"
)

type undeclaredProbeArgs%[3]s struct{}

func (undeclaredProbeArgs%[3]s) Kind() string { return "undeclared_probe%[3]s" }

type jobKindProbeWorker%[3]s struct{}

func (jobKindProbeWorker%[3]s) Work(context.Context, *river.Job[%[2]s]) error { return nil }

func registerJobKindProbe%[3]s(reg *jobRegistry) {
	addDeclaredWorker[%[1]s](reg, jobKindProbeWorker%[3]s{})
}
`

// buildComposeWith compiles internal/compose with probe files, keyed by name,
// laid over it through go build's overlay. The files never land in the tree.
// -e reports every type error, so each probe in one build answers for itself.
// With no probes it builds the package as it stands: the control.
func buildComposeWith(t *testing.T, probes map[string]string) (string, bool) {
	t.Helper()
	args := []string{"build", "./internal/compose"}
	if len(probes) > 0 {
		dir := t.TempDir()
		replace := map[string]string{}
		for name, body := range probes {
			probe := filepath.Join(dir, name)
			if err := os.WriteFile(probe, []byte(body), 0o600); err != nil {
				t.Fatalf("writing the probe source: %v", err)
			}
			target, err := filepath.Abs(filepath.Join("internal", "compose", name))
			if err != nil {
				t.Fatalf("resolving the overlay target: %v", err)
			}
			replace[target] = probe
		}
		overlay := filepath.Join(dir, "overlay.json")
		spec, err := json.Marshal(map[string]map[string]string{"Replace": replace})
		if err != nil {
			t.Fatalf("encoding the overlay: %v", err)
		}
		if err := os.WriteFile(overlay, spec, 0o600); err != nil {
			t.Fatalf("writing the overlay: %v", err)
		}
		args = []string{"build", "-gcflags=-e", "-overlay=" + overlay, "./internal/compose"}
	}
	cmd := exec.Command("go", args...)
	// The environment is inherited, unlike the scratch module above: this build
	// is of the real package in the real module, and the workspace the lane
	// runs under is the one it must resolve through.
	out, err := cmd.CombinedOutput()
	return string(out), err == nil
}

// The probes share one build: each sits in its own file, and the compiler's
// errors name the file they are in.
func TestGeneratedRegistrationChecksTheArgsAndWorkerTypes(t *testing.T) {
	t.Parallel()
	if out, ok := buildComposeWith(t, nil); !ok {
		t.Fatalf("compose control does not build:\n%s", out)
	}
	probes := []struct {
		args, worker string
		accepted     bool
	}{
		{"VoiceBuildArgs", "VoiceBuildArgs", true},
		{"undeclaredProbeArgs", "undeclaredProbeArgs", false},
		{"VoiceBuildArgs", "SendEmailArgs", false},
	}
	sources := map[string]string{}
	for i, probe := range probes {
		suffix := strconv.Itoa(i)
		sources[jobKindProbeFile(i)] = fmt.Sprintf(jobKindProbeSource,
			strings.Replace(probe.args, "undeclaredProbeArgs", "undeclaredProbeArgs"+suffix, 1),
			strings.Replace(probe.worker, "undeclaredProbeArgs", "undeclaredProbeArgs"+suffix, 1), suffix)
	}
	out, built := buildComposeWith(t, sources)
	if built {
		t.Fatalf("compose built with every probe, so no probe was refused:\n%s", out)
	}
	for i, probe := range probes {
		var refusals []string
		for line := range strings.Lines(out) {
			if strings.Contains(line, jobKindProbeFile(i)+":") {
				refusals = append(refusals, line)
			}
		}
		said := strings.Join(refusals, "")
		if accepted := len(refusals) == 0; accepted != probe.accepted {
			t.Errorf("args=%s worker=%s: accepted=%v:\n%s", probe.args, probe.worker, accepted, out)
			continue
		}
		expected := "jobKindProbeWorker"
		if probe.args == "undeclaredProbeArgs" {
			expected = "does not satisfy declaredJobArgs[undeclaredProbeArgs" + strconv.Itoa(i) + "]"
		}
		if !probe.accepted && !strings.Contains(said, expected) {
			t.Errorf("refused outside registration (%s): %s", expected, said)
		}
	}
}

func jobKindProbeFile(i int) string { return fmt.Sprintf("zz_jobkindprobe%d.go", i) }
