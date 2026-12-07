// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package gates

// phraseArmSource is the package the arm plant holds: every shape of phrase table the arm reads.
const phraseArmSource = `package copy
import (
	"fmt"
	lc "github.com/margince/margince/backend/internal/shared/kernel/langcopy"
	"github.com/margince/margince/backend/internal/contracts"
)
type labels struct{ Saved lc.Phrase }
type shelf map[string]labels
type reason struct {
	code  string
	kind  contracts.Kind
	said  lc.Phrase
}
type shelfCopy struct{}
type voiced struct{}
type ta struct{}
type tb struct{}
type pair struct{ A, B lc.Phrase }
type wrap struct {
	Code string
	Said lc.Phrase
}
const savedKey = "saved"
const savedEn = "Saved"
var optioned = map[string]lc.Phrase{"o": {En: "Optioned"}}
var keyed = map[string]lc.Phrase{"k": {En: "Keyed"}}
var indexKey = map[string]lc.Phrase{"x": {En: "Index key"}}
var halves = pair{A: lc.Phrase{En: "A"}, B: lc.Phrase{En: "B"}}
var wholes = pair{A: lc.Phrase{En: "A"}, B: lc.Phrase{En: "B"}}
var fromConst = map[string]lc.Phrase{"c": {En: savedEn}}
var orphan = map[string]lc.Phrase{"o": {En: "Orphan"}}
var Outside = map[string]lc.Phrase{"o": {En: "Outside"}}
var Unrun = map[string]lc.Phrase{"u": {En: "Unrun"}}
const savedVi = "Đã lưu"
var constArgs = labels{Saved: makePhrase(savedEn, savedVi)}
func makePhrase(english, vietnamese string) lc.Phrase { return lc.Phrase{En: english, Vi: vietnamese} }
var partly = map[string]lc.Phrase{"saved": {En: "Saved"}, "gone": {En: "Gone"}}
var covered = map[string]lc.Phrase{"a": {En: "A"}, "b": {En: "B"}}
var unchecked = map[string]lc.Phrase{"u": {En: "Unchecked"}}
var checked = map[string]lc.Phrase{"c": {En: "Checked"}}
type tc struct{}
type td struct{}
func (tc) said() lc.Phrase { return lc.Phrase{En: "Tc"} }
func (td) said() lc.Phrase { return lc.Phrase{En: "Td"} }
func newTD() td { return td{} }
type tg struct{}
func (tg) said[T any]() lc.Phrase { return lc.Phrase{En: "Tg"} }
type box[T any] struct{}
func (box[T]) said() lc.Phrase { return lc.Phrase{En: "Box"} }
func newBox[T any]() box[T] { return box[T]{} }
type duo[K, V any] struct{}
func (duo[K, V]) said() lc.Phrase { return lc.Phrase{En: "Duo"} }
func newDuo[K, V any]() duo[K, V] { return duo[K, V]{} }
func tableOf[T any]() lc.Phrase { return lc.Phrase{En: "Table of"} }
var ranged = map[string]lc.Phrase{"r": {En: "Ranged"}}
var splitBoth = map[string]lc.Phrase{"s": {En: "Split"}}
var shadowed = map[string]lc.Phrase{"a": {En: "Shadowed"}}
var grown = map[string]lc.Phrase{"saved": {En: "Saved"}}
func init() { grown["gone"] = lc.Phrase{En: "Gone"} }
var Wide = map[string]lc.Phrase{"a": {En: "A"}, "b": {En: "B"}}
var Narrow = map[string]lc.Phrase{"a": {En: "Narrow"}}
var Carried = map[string]lc.Phrase{"c": {En: "Carried"}}
var valid = map[string]lc.Phrase{"v": {En: "Valid"}}
var untranslated = map[string]lc.Phrase{"u": {En: "Untranslated"}}
var shadowArg = map[string]lc.Phrase{"s": {En: "Shadow"}}
var litArg = map[string]lc.Phrase{"l": {En: "Literal"}}
var realArg = map[string]lc.Phrase{"r": {En: "Real"}}
var inWords = map[string]lc.Phrase{"i": {En: "Inside"}}
var OutWords = map[string]lc.Phrase{"o": {En: "Outside words"}}
var bothValid = map[string]lc.Phrase{"b": {En: "Both"}}
var others = []map[string]lc.Phrase{{"o": {En: "Other"}}}
var paired = map[string]lc.Phrase{"p": {En: "Paired"}}
var spare = map[string]lc.Phrase{"s": {En: "Spare"}}
var funcLit = lc.Phrase{En: func() string { return "Saved" }()}
var emptied = labels{Saved: lc.Phrase{}}
func (voiced) words() lc.Phrase { return lc.Phrase{En: "Voiced"} }
func (ta) said() lc.Phrase { return lc.Phrase{En: "Ta"} }
func (tb) said() lc.Phrase { return lc.Phrase{En: "Tb"} }
func localWord() lc.Phrase { s := "Saved"; return lc.Phrase{En: s} }
func wrapped() wrap { return wrap{Code: "c"} }
var read = map[string]lc.Phrase{"saved": {En: "Saved"}}
var unread = map[string]lc.Phrase{"low": {En: "Modelled range, low"}}
var named = labels{Saved: lc.Phrase{En: "Saved"}}
var Shelved = shelf{"a": {Saved: lc.Phrase{En: "Saved"}}}
var listed = []lc.Phrase{{En: "Saved"}}
var mentioned = map[string]lc.Phrase{"m": {En: "Mentioned"}}
var helped = map[string]lc.Phrase{"h": {En: "Helped"}}
var assigned = map[string]lc.Phrase{"a": {En: "Assigned"}}
var indexed = map[string]lc.Phrase{"i": {En: "Indexed"}}
var sprinted = labels{Saved: lc.Phrase{En: fmt.Sprint("Saved")}}
var constructed = labels{Saved: en("Saved", "Đã lưu")}
var empty = map[string]lc.Phrase{"e": {}}
var late map[string]lc.Phrase
func init() { late = map[string]lc.Phrase{"l": {En: "Late"}} }
func (shelfCopy) words() lc.Phrase { return lc.Phrase{En: "Saved"} }
func en(english, vietnamese string) lc.Phrase { return lc.Phrase{En: english, Vi: vietnamese} }
func label() lc.Phrase { return lc.Phrase{En: "Saved"} }
func relayed(code string) lc.Phrase { return lc.Phrase{En: copyOf(code), Vi: copyOf(code)} }
func relay(code string) []reason { return []reason{{code, contracts.KindA, named.Saved}, {"b", contracts.KindB, read["saved"]}} }
func relayUnread() labels { return labels{Saved: unread["low"]} }
func zero() (labels, error) { return labels{}, nil }
var built = labels{Saved: lc.Phrase{En: copyOf(keyFor(1))}}
func viaBuilt() labels { return labels{Saved: built.Saved} }
var count = map[string]int{"a": 1}
`

// phraseArmPlant is phraseArmSource with the tests that census its tables.
func phraseArmPlant() map[string]string {
	return map[string]string{
		"copy.go": phraseArmSource,
		"copy_test.go": `package copy
import "github.com/margince/margince/backend/internal/shared/kernel/langcopy/langcopytest"
func TestCopy(t *testing.T) { langcopytest.Census(t, read); check(t) }
func check(t *testing.T) { langcopytest.Census(t, named) }
func TestOther(t *testing.T) { langcopytest.EnglishText(t, "x", listed[0].En) }
func TestMention(t *testing.T) { langcopytest.Census(t, read); _ = len(mentioned) }
func censusOf(t *testing.T, words map[string]lc.Phrase) { langcopytest.Census(t, words) }
func TestHelped(t *testing.T) { censusOf(t, helped) }
func TestAssigned(t *testing.T) { words := assigned; langcopytest.Census(t, words) }
func TestIndexed(t *testing.T) { words := map[string]lc.Phrase{}; words["i"] = indexed["i"]; langcopytest.Census(t, words) }
func TestLate(t *testing.T) { langcopytest.Census(t, late) }
func TestMethod(t *testing.T) { langcopytest.Census(t, map[string]lc.Phrase{"w": shelfCopy{}.words()}) }
func TestOptions(t *testing.T) {
	langcopytest.Census(t, read, langcopytest.Limit(len(optioned)), langcopytest.OwnVoice(voiced{}.words().En))
}
func TestKeys(t *testing.T) {
	for k := range keyed {
		langcopytest.Census(t, map[string]lc.Phrase{k: read[k]})
		langcopytest.Census(t, entryOf(k))
	}
	langcopytest.Census(t, map[string]lc.Phrase{"x": read[keyOf(indexKey)]})
}
func TestMembers(t *testing.T) {
	langcopytest.Census(t, map[string]lc.Phrase{"a": halves.A})
	langcopytest.Census(t, map[string]lc.Phrase{"a": wholes.A, "b": wholes.B})
}
func unused(t *testing.T) { langcopytest.Census(t, orphan) }
func TestPair(t *testing.T) {
	words, _ := splitOf(paired)
	langcopytest.Census(t, words)
	kept, also := splitOf(splitBoth)
	langcopytest.Census(t, kept)
	langcopytest.Census(t, also)
	left, right := read, spare, read
	langcopytest.Census(t, left)
	_ = right
}
func TestReceiver(t *testing.T) { langcopytest.Census(t, map[string]lc.Phrase{"a": ta{}.said()}) }
func TestResultReceiver(t *testing.T) {
	langcopytest.Census(t, map[string]lc.Phrase{"d": newTD().said(), "c": unknownReceiver().said()})
}
func TestIndexCover(t *testing.T) {
	langcopytest.Census(t, map[string]lc.Phrase{"saved": partly["saved"]})
	langcopytest.Census(t, map[string]lc.Phrase{"a": covered["a"], "b": covered["b"]})
}
func TestReassigned(t *testing.T) {
	words := unchecked
	words = checked
	langcopytest.Census(t, words)
}
func TestGeneric(t *testing.T) {
	langcopytest.Census(t, map[string]lc.Phrase{"g": tg{}.said[int](), "b": newBox[int]().said()})
	langcopytest.Census(t, map[string]lc.Phrase{"d": newDuo[int, int]().said(), "t": tableOf[int]()})
}
func split(a, _ map[string]lc.Phrase) (map[string]lc.Phrase, map[string]lc.Phrase) { return a, a }
func pass(a map[string]lc.Phrase) map[string]lc.Phrase { { a := other; _ = a }; return other }
func passLit(a map[string]lc.Phrase) map[string]lc.Phrase { f := func(a T) T { return a }; return f(other) }
func passOn(a map[string]lc.Phrase) map[string]lc.Phrase { return a }
func TestPassed(t *testing.T) {
	langcopytest.Census(t, pass(shadowArg))
	langcopytest.Census(t, passLit(litArg))
	langcopytest.Census(t, passOn(realArg))
}
func TestWords(t *testing.T) { langcopytest.Census(t, inWords) }
func splitPair(a, b map[string]lc.Phrase) (map[string]lc.Phrase, map[string]lc.Phrase) { return a, b }
func censusBoth(t *testing.T, a, b map[string]lc.Phrase) { langcopytest.Census(t, a); langcopytest.Census(t, b) }
func TestSplitToHelper(t *testing.T) { first, second := splitPair(bothValid, bothValid); censusBoth(t, first, second) }
func TestSplitIgnored(t *testing.T) {
	first, second := split(valid, untranslated)
	langcopytest.Census(t, first)
	langcopytest.Census(t, second)
}
func TestShadow(t *testing.T) {
	shadowed := map[string]lc.Phrase{"a": {En: "Local"}}
	langcopytest.Census(t, map[string]lc.Phrase{"a": shadowed["a"]})
}
func TestGrown(t *testing.T) { langcopytest.Census(t, map[string]lc.Phrase{"saved": grown["saved"]}) }
func TestRangeReassigned(t *testing.T) {
	words := ranged
	for _, words = range others {
	}
	langcopytest.Census(t, words)
}
`,
		"external_test.go": `package copy_test
import (
	"github.com/margince/margince/backend/internal/shared/kernel/langcopy/langcopytest"
	copy "github.com/margince/margince/backend/copy"
)
func TestShelf(t *testing.T) { langcopytest.Census(t, copy.Shelved) }
func TestAssignedOutside(t *testing.T) { words := copy.Outside; langcopytest.Census(t, words) }
func unrunOutside(t *testing.T) { langcopytest.Census(t, copy.Unrun) }
func checkOutside(t *testing.T, words map[string]lc.Phrase) { langcopytest.Census(t, words) }
func TestCarriedOutside(t *testing.T) { checkOutside(t, copy.Carried) }
func TestWords(t *testing.T) { langcopytest.Census(t, copy.OutWords) }
func TestOutsideIndex(t *testing.T) {
	langcopytest.Census(t, map[string]lc.Phrase{"a": copy.Wide["a"], "n": copy.Narrow["a"]})
}
`,
	}
}
