// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package gates

import (
	"errors"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/gatekit"
)

// gatesPart is the GATES_PART this run was given. make runs the package twice,
// heavy then rest. In one run the heavy gates and the rest held a live heap near
// 4 GB, and apart each part fits under a 3 GiB limit.
var gatesPart string

// memoryHeavyGates peaked above 0.9 GB each when run alone, and none reaches
// typedModule. Weight is measured, not derived, so a wrong entry costs speed:
// the rest part runs every gate this list leaves out.
var memoryHeavyGates = []string{
	"TestEveryLanguageKeyedCopyTableIsHeldToTheStylePages",
	"TestTheMCPParityCatalogIsPublished",
	"TestEveryBenchTaggedTestReachesTheDatabase",
	"TestTheFrontendLaneRunsOnAChangeToEveryPathItReads",
	"TestEveryPhraseTableIsReadByTheCensus",
	"TestEveryProblemMockAnswersACodeTheServerSends",
	"TestNoParallelTestAssignsAPackageLevelVariable",
	"TestNoCallGrowsTheSliceItSpreads",
	"TestEveryWaiversDeclarationIsSweptForStalenessExactlyOnce",
	"TestNoPhraseTableOwnerWalksItsOwnTable",
	"TestEachFactHasOneWriter",
	"TestOneCensusReadsEveryPhraseTable",
	"TestEveryProblemMockFieldCodeIsSentByTheServer",
	"TestEveryProblemMockUsesAStatusItsCodeIsSentWith",
	"TestEveryDealSeatCurrencyTestUsesTheOneDefinition",
	"TestEveryStopMutationOrdersWithProviderHandoff",
	"TestGeneratedConfigurationFilesAreCurrent",
	"TestEveryLinesDealMoneyWriterUsesItsGuard",
	"TestReleasedDataTaskIDsStayInTheWorkerCatalog",
	"TestTheContractCopyWalkReportsWhatItIsGiven",
	"TestEverySurfaceTheSwitchCoversReadsIt",
	"TestMessageFaultFollowsInheritedAndConditionalUnwrap",
	"TestEveryPackageLevelReasonMapIsAWaiverOrADeclaredFixture",
	"TestAMessageFaultCanChooseItsStatusThroughIs",
	"TestEveryMeetingOwnershipReaderAsksTheAttendanceRule",
	"TestNoTestPackageRegistersOneMessagingCodeTwice",
}

// selectGatesPart narrows the run to one part by setting -test.run or
// -test.skip to the heavy gates. An empty part runs them all.
func selectGatesPart(part string) error {
	if part == "" {
		return nil
	}
	if part != "heavy" && part != "rest" {
		return fmt.Errorf("GATES_PART=%q names no part; use heavy or rest, or leave it unset to run every gate", part)
	}
	if flag.Lookup("test.run").Value.String() != "" || flag.Lookup("test.skip").Value.String() != "" {
		return errors.New("GATES_PART picks the gates itself, so drop -run and -skip or unset GATES_PART")
	}
	names, err := heavyPartGates("gates")
	if err != nil {
		return err
	}
	quoted := make([]string, len(names))
	for i, name := range names {
		quoted[i] = regexp.QuoteMeta(name)
	}
	pattern := "^(" + strings.Join(quoted, "|") + ")$"
	which := map[string]string{"heavy": "test.run", "rest": "test.skip"}[part]
	if err := flag.Set(which, pattern); err != nil {
		return fmt.Errorf("setting -%s for GATES_PART=%s: %w", which, part, err)
	}
	gatesPart = part
	return nil
}

// heavyPartGates names memoryHeavyGates and the tests in dir that reach
// typedModule through any chain of package-level names. It follows every
// identifier, not only calls, so a sync.Once value that holds the call counts.
func heavyPartGates(dir string) ([]string, error) {
	entries, err := gatekit.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("listing the gates to split them: %w", err)
	}
	refs := map[string][]string{}
	fset := token.NewFileSet()
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), "_test.go") {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		src, readErr := gatekit.ReadFile(path)
		if readErr != nil {
			return nil, readErr
		}
		file, parseErr := parser.ParseFile(fset, path, src, parser.SkipObjectResolution)
		if parseErr != nil {
			return nil, parseErr
		}
		for name, used := range declarationRefs(file) {
			refs[name] = append(refs[name], used...)
		}
	}
	reach := map[string]bool{"typedModule": true}
	for grew := true; grew; {
		grew = false
		for name, used := range refs {
			if !reach[name] && slices.ContainsFunc(used, func(u string) bool { return reach[u] }) {
				reach[name], grew = true, true
			}
		}
	}
	var tests []string
	for name := range reach {
		if strings.HasPrefix(name, "Test") && name != "TestMain" {
			tests = append(tests, name)
		}
	}
	if len(tests) == 0 {
		return nil, fmt.Errorf("found no test in %s that reaches typedModule, so the rest part would load it", dir)
	}
	for _, name := range memoryHeavyGates {
		if _, declared := refs[name]; !declared {
			return nil, fmt.Errorf("memoryHeavyGates names %s, which %s does not declare; remove or rename the entry", name, dir)
		}
		tests = append(tests, name)
	}
	slices.Sort(tests)
	return slices.Compact(tests), nil
}

// declarationRefs maps each top-level name in file to the identifiers its
// declaration uses. A method is keyed by its bare name, as a call site spells it.
func declarationRefs(file *ast.File) map[string][]string {
	refs := map[string][]string{}
	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			refs[d.Name.Name] = append(refs[d.Name.Name], namesUsedIn(d.Body)...)
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				value, ok := spec.(*ast.ValueSpec)
				if !ok {
					continue
				}
				for _, name := range value.Names {
					refs[name.Name] = append(refs[name.Name], namesUsedIn(value)...)
				}
			}
		}
	}
	return refs
}

func namesUsedIn(node ast.Node) []string {
	if node == nil {
		return nil
	}
	var names []string
	ast.Inspect(node, func(n ast.Node) bool {
		if ident, ok := n.(*ast.Ident); ok {
			names = append(names, ident.Name)
		}
		return true
	})
	return names
}

// refuseTypedModuleInRest fails a gate that loads the checked module in the
// rest part. heavyPartGates missed its path, and the two parts would overlap.
func refuseTypedModuleInRest(t testing.TB) {
	t.Helper()
	if gatesPart == "rest" {
		t.Fatalf("%s loads the typed module in the GATES_PART=rest run; heavyPartGates in gatespart_test.go must find its path", t.Name())
	}
}
