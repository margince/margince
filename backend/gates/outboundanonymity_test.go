// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind census H2

package gates

// Every outbound HTTP request either says who is calling, or is registered as
// anonymous by design with the reason.
//
// The sibling gate next door (TestNoOutboundIdentityIsWrittenAtItsCallSite)
// holds the calls that DECLARE something to one spelling. It has nothing to say
// about a call that declares nothing, and it cannot: a gate over the source can
// see a wrong header and not an absent one — unless it goes looking, which is
// what this does.
//
// A request with no User-Agent is not anonymous. Go supplies
// `Go-http-client/1.1`, which names the language runtime and nothing about who
// is calling or why, and it is what 23 live paths in this tree were sending. A
// remote operator diagnosing that traffic can block a language or nothing.
//
// NOT every call needs a name, and the register is where that is said rather
// than assumed. A token-authenticated provider API already knows exactly who is
// calling — the credential says so — and a request to this product's own origin
// is talking to itself. What the register is for is the DIFFERENCE between a
// call somebody decided needs no identity and one nobody thought about, which
// is invisible in the code either way.

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/gatekit"
)

// anonymousOutbound registers the request builders that carry no identity, and
// why each is right to. Every entry is one FUNCTION, keyed `path:func name`,
// because a file's waived builder must not vouch for an anonymous sibling
// written beside it later.
var anonymousOutbound = gatekit.Waive(map[string]string{
	// Past this module. Neither can import internal/platform/outbound — they
	// are separate Go modules — and neither needs to.
	"../extensions/openchannel/client.go:func post": "posts a document signed with a secret the RECEIVER issued, over a nonce and a timestamp they check; the signature names the sender to them more exactly than an agent could, and to anyone else the request is unverifiable whatever it claims",

	// This product's own origin, and the harnesses that drive it.
	"internal/modules/agents/apps/fetch.go:func Fetch":                    "fetches this product's own origin, so the server on the other end is this same process and a name would be it introducing itself to itself",
	"internal/compose/integration/apptest/appenv.go:func CallVerbatim":    "drives a server the test itself started, in the same process tree, for the length of one test",
	"internal/compose/integration/apptest/mcp.go:func rpc":                "drives a server the test itself started, in the same process tree, for the length of one test",
	"internal/compose/integration/apptest/upload.go:func PostUpload":      "drives a server the test itself started, in the same process tree, for the length of one test",
	"internal/compose/integration/importjobtest/runs.go:func PostCSVFile": "drives a server the test itself started, in the same process tree, for the length of one test",

	// The model providers. Each call carries the customer's own credential — an
	// API key, or a service account's signed assertion — which is the account
	// the provider bills, rate-limits and revokes; an agent beside it names
	// software the provider has no lever over.
	"internal/modules/ai/anthropic.go:func send":                "carries the customer's own provider key, which is the identity that provider bills and throttles",
	"internal/modules/ai/gemini.go:func post":                   "carries the customer's own provider key, which is the identity that provider bills and throttles",
	"internal/modules/ai/ollama.go:func post":                   "reaches a model runner the operator runs themselves, on a host they configured — they already know what is calling it",
	"internal/modules/ai/openai.go:func postRaw":                "carries the customer's own provider key, which is the identity that provider bills and throttles",
	"internal/modules/ai/openaicompat.go:func postFor":          "carries the customer's own provider key, which is the identity that provider bills and throttles",
	"internal/modules/ai/decisionwire.go:func Decide":           "carries the customer's own provider key to a decision endpoint, or reaches a decision runner the operator runs on a host they configured — either way the other end already knows what is calling it",
	"internal/modules/ai/decisionprobe.go:func wireProbe":       "the key test's empty decision request: the same caller as Decide, carrying the customer's own key to the endpoint they bound, or reaching a runner they configured",
	"internal/platform/googlejwt/exchange.go:func Exchange":     "presents an assertion signed by the customer's own service account, which is the identity Google checks",
	"internal/modules/identity/googlegroups.go:func groupsPage": "carries a token minted for the customer's own service account, which names the caller to Google more precisely than an agent could",
	// One builder for all five vendors' model-list endpoint, on the same ground
	// as their completion calls above: the request that asks a vendor what it
	// serves carries the same credential as the request that then calls it.
	"internal/modules/ai/modellist.go:func getListBody": "carries the customer's own provider key, which is the identity that provider bills and throttles — a local runner aside, where the operator already knows what is calling the host they configured",

	// The capture connectors. Every one of these is an OAuth or token session
	// the contact themselves granted, so the provider knows the grant, the app
	// it was granted to, and the account it was granted on.
	"internal/modules/capture/gmail/client.go:func watchOnce":          "runs inside an OAuth grant the contact made to this app, which names the caller to the provider more precisely than an agent could",
	"internal/modules/capture/gmail/responseget.go:func getOnce":       "runs inside an OAuth grant the contact made to this app, which names the caller to the provider more precisely than an agent could",
	"internal/modules/capture/gmail/send.go:func postJSONOnce":         "runs inside an OAuth grant the contact made to this app, which names the caller to the provider more precisely than an agent could",
	"internal/modules/capture/googleconn/googleconn.go:func GetWithin": "runs inside an OAuth grant the contact made to this app, which names the caller to the provider more precisely than an agent could",
	"internal/modules/capture/graph/client.go:func GetMIME":            "runs inside an OAuth grant the contact made to this app, which names the caller to the provider more precisely than an agent could",
	"internal/modules/capture/graph/transport.go:func get":             "runs inside an OAuth grant the contact made to this app, which names the caller to the provider more precisely than an agent could",
	"internal/modules/capture/graph/transport.go:func writeJSON":       "runs inside an OAuth grant the contact made to this app, which names the caller to the provider more precisely than an agent could",
	"internal/modules/capture/graph/sendclient.go:func SendMIME":       "runs inside an OAuth grant the contact made to this app, which names the caller to the provider more precisely than an agent could",
	"internal/modules/capture/graphcal/client.go:func get":             "runs inside an OAuth grant the contact made to this app, which names the caller to the provider more precisely than an agent could",
	"internal/modules/capture/oauthflow/oauthflow.go:func token":       "exchanges a code against a token endpoint using this app's registered client id, which is the identity that endpoint checks",
	"internal/modules/capture/zalo/client.go:func request":             "calls Zalo under the Official Account's own app id and tokens, and that account IS the identity Zalo checks and revokes",
	"internal/modules/capture/whatsapp/graph.go:func do":               "calls the Graph API under the business's own system-user token, and that account IS the identity Meta bills and revokes",
	"internal/platform/safedownload/safedownload.go:func Get":          "fetches a file from a media address the chat provider itself handed over, with the caller's provider headers, so the provider's own account names the caller",
	"internal/modules/capture/telegram/api.go:func request":            "calls a bot API under the bot's own token, and the bot IS the identity there",
	"internal/modules/capture/telegram/sendfiles.go:func SendFiles":    "calls a bot API under the bot's own token, and the bot IS the identity there",
})

func TestEveryOutboundRequestSaysWhoIsCallingOrRegistersWhyNot(t *testing.T) {
	t.Parallel()
	var findings []string
	builders := 0
	eachGoFileUnder(t, outboundSurfaceRoots, func(path string, file *ast.File) {
		if strings.HasSuffix(path, "_test.go") {
			// A test's outbound call goes to a server the test started.
			return
		}
		anonymous := anonymousRequestBuildersIn(file)
		builders += len(requestBuildersIn(file))
		if len(anonymous) == 0 {
			return
		}
		for _, fn := range anonymous {
			// Keyed on the FUNCTION, not the file. A file's waived builder must
			// not vouch for an anonymous sibling written beside it later, which
			// is the same reason the census judges per function in the first
			// place.
			if anonymousOutbound.Waived(t, path+":"+fn) {
				continue
			}
			findings = append(findings, path+": "+fn)
		}
	})
	if builders < outboundBuilderFloor {
		t.Fatalf("the walk found only %d outbound request builder(s), and this census is pinned at "+
			"%d — a walk that stopped reaching them reports a clean tree in the same words as a "+
			"tree with nothing left to fix", builders, outboundBuilderFloor)
	}
	anonymousOutbound.AssertAllMatched(t)
	if len(findings) > 0 {
		sort.Strings(findings)
		t.Errorf("%d function(s) build an outbound request that names nobody:\n\t%s\n\n"+
			"Go then sends `Go-http-client/1.1`, which names the language and not the caller, and "+
			"an operator reading it can act on a language or on nothing. Set the User-Agent from "+
			"an identity in internal/platform/outbound (an extension unit builds its request with "+
			"extension.NewRequest, which does), or register the FUNCTION above — the "+
			"register keys on `path:func name`, so a file-shaped entry matches nothing.",
			len(findings), strings.Join(findings, "\n\t"))
	}
}

// outboundSurfaceRoots are the trees that can make an outbound call: this whole
// module, and the four the sibling identity gate reaches past it for.
//
// Not identical to that gate's set — it names internal, cmd and tools where
// this walks the module root — and a superset of it, which is the safe
// direction for a census whose finding is an absence.
//
// Past this module by design. A request built in an extension or in the CLI
// leaves the same installation and reaches the same operator. A census that
// stopped at the backend's edge would claim "every outbound request" over
// trees it never read.
var outboundSurfaceRoots = []string{
	".", "../extensions", "../fixtures",
}

// outboundBuilderFloor is what the walk found when this census landed.
const outboundBuilderFloor = 30

// anonymousRequestBuildersIn names each function in the file that builds an
// outbound request and never sets a User-Agent on it.
//
// Judged per FUNCTION, because that is the unit a header is set in: a file with
// one named request and one anonymous one is a file with an anonymous request,
// and judging the file whole would let the first vouch for the second.
func anonymousRequestBuildersIn(file *ast.File) []string {
	var out []string
	client, dotImported := gatekit.ImportedAs(file, "net/http")
	if client == "" && !dotImported {
		return nil
	}
	for _, fn := range requestBuildersIn(file) {
		if everyRequestIsNamed(fn, client) {
			continue
		}
		out = append(out, "func "+fn.Name.Name)
	}
	return out
}

// requestBuildersIn names every function in the file that builds an outbound
// http.Request.
func requestBuildersIn(file *ast.File) []*ast.FuncDecl {
	// The file's OWN name for net/http, resolved rather than assumed. Matched
	// as the literal `http`, a file importing it under an alias had every
	// builder in it silently left out of the census — and the floor cannot
	// catch that, because a smaller count still clears it.
	client, dotImported := gatekit.ImportedAs(file, "net/http")
	if client == "" && !dotImported {
		return nil
	}
	var out []*ast.FuncDecl
	for _, decl := range file.Decls {
		fn, isFunc := decl.(*ast.FuncDecl)
		if !isFunc || fn.Body == nil {
			continue
		}
		if buildsARequest(fn.Body, client) {
			out = append(out, fn)
		}
	}
	return out
}

func buildsARequest(body *ast.BlockStmt, client string) bool {
	found := false
	ast.Inspect(body, func(node ast.Node) bool {
		if call, isCall := node.(*ast.CallExpr); isCall && isRequestConstructor(call, client) {
			found = true
		}
		return !found
	})
	return found
}

// everyRequestIsNamed reports whether EVERY request this function sends carries
// the caller's name.
//
// Every one, not any one. A function that builds two requests and names one
// sends the other with Go's default agent, and a census satisfied by the first
// reports a clean tree over the second — which is the same silent absence in a
// smaller place.
//
// A convenience call can never be named: `http.Get` builds and sends inside the
// call, so there is no request to write a header on. One in a function is
// therefore final, whatever else that function names.
func everyRequestIsNamed(fn *ast.FuncDecl, client string) bool {
	if callsAConvenienceForm(fn.Body, client) {
		return false
	}
	built := requestsBuiltIn(fn.Body, client)
	for _, bindings := range built {
		// One NAME, two requests — a shadow in a nested block, a reassignment
		// across branches. Naming either would mark the name named and leave
		// the other unaccounted for, and this walk cannot tell which write
		// belongs to which binding. Unprovable is reported: a census that
		// cannot say is not a census that says yes.
		if bindings > 1 {
			return false
		}
	}
	if len(built) == 0 {
		// It sends a request this walk cannot attribute to an identifier — an
		// inline `http.DefaultClient.Do(mustRequest(…))`, say. Nothing here can
		// show it named, so it is reported.
		return false
	}
	named := requestsNamedIn(fn.Body, built)
	for request := range built {
		if !named[request] {
			return false
		}
	}
	return true
}

// callsAConvenienceForm reports whether the function sends through one of the
// build-and-send helpers, which have nowhere to put a name.
func callsAConvenienceForm(body *ast.BlockStmt, client string) bool {
	found := false
	ast.Inspect(body, func(node ast.Node) bool {
		call, isCall := node.(*ast.CallExpr)
		if isCall && isRequestConstructor(call, client) && !buildsAnOwnedRequest(call, client) {
			found = true
		}
		return !found
	})
	return found
}

// requestsNamedIn names the built requests this function writes a User-Agent
// onto.
//
// Three things have to line up, and each was a way to read a clean tree over an
// anonymous call.
//
// The WRITE, not the words: reading any call that mentions "User-Agent" made
// `log.Printf("User-Agent missing")` enough — a census passing because the code
// complains about the very thing it is doing.
//
// A HEADER, not any receiver: a `Set` on a map keyed "User-Agent" writes no
// header at all.
//
// And a request this function BUILT. Naming the caller on something else it
// holds — a response, a request passed in — leaves the one it sends carrying
// Go's default.
func requestsNamedIn(body *ast.BlockStmt, built map[string]int) map[string]bool {
	named := map[string]bool{}
	ast.Inspect(body, func(node ast.Node) bool {
		call, isCall := node.(*ast.CallExpr)
		if !isCall || len(call.Args) < 2 {
			return true
		}
		method, isMethod := call.Fun.(*ast.SelectorExpr)
		if !isMethod || (method.Sel.Name != "Set" && method.Sel.Name != "Add") {
			return true
		}
		header, onHeader := method.X.(*ast.SelectorExpr)
		if !onHeader || header.Sel.Name != "Header" {
			return true
		}
		owner, isIdent := header.X.(*ast.Ident)
		if !isIdent || built[owner.Name] == 0 {
			return true
		}
		name, isLit := call.Args[0].(*ast.BasicLit)
		if isLit && name.Kind == token.STRING && strings.EqualFold(gatekit.TextOf(name), "User-Agent") {
			named[owner.Name] = true
		}
		return true
	})
	return named
}

// requestsBuiltIn counts, per identifier, how many requests this function binds
// to it — the requests whose headers are its own.
//
// A COUNT rather than a flag, because one name can hold two requests and only
// one of them need be named for a set keyed by name to look complete.
func requestsBuiltIn(body *ast.BlockStmt, client string) map[string]int {
	built := map[string]int{}
	ast.Inspect(body, func(node ast.Node) bool {
		switch typed := node.(type) {
		case *ast.AssignStmt:
			bindRequest(built, typed.Lhs, typed.Rhs, client)
		case *ast.ValueSpec:
			// `var req, err = http.NewRequest(…)`. Read as an assignment only,
			// a function declaring its request this way looked as though it had
			// built one and never named it — a false finding, which costs a
			// census its reader as surely as a missed one.
			names := make([]ast.Expr, 0, len(typed.Names))
			for _, name := range typed.Names {
				names = append(names, name)
			}
			bindRequest(built, names, typed.Values, client)
		}
		return true
	})
	return built
}

// bindRequest records the identifier a request constructor's result lands in.
func bindRequest(built map[string]int, lhs, rhs []ast.Expr, client string) {
	if len(rhs) != 1 || len(lhs) == 0 {
		return
	}
	call, isCall := rhs[0].(*ast.CallExpr)
	// Only a NewRequest* result. The convenience forms answer a RESPONSE and
	// send the request inside the call, so binding what they return would let
	// `resp.Header.Set("User-Agent", …)` — a write to a copy of what came back
	// — count as naming a request that has already gone anonymously. They stay
	// in the detection above, where being anonymous by construction is the
	// whole point.
	if !isCall || !buildsAnOwnedRequest(call, client) {
		return
	}
	if name, isIdent := lhs[0].(*ast.Ident); isIdent {
		built[name.Name]++
	}
}

// isRequestConstructor matches the ways net/http starts an outbound request,
// under whatever name the file imports it by.
func isRequestConstructor(call *ast.CallExpr, client string) bool {
	switch fn := call.Fun.(type) {
	case *ast.SelectorExpr:
		if pkg, isIdent := fn.X.(*ast.Ident); isIdent && pkg.Name == client {
			return startsARequest(fn.Sel.Name)
		}
		// `http.DefaultClient.Get(…)` — the shared client, which is still one
		// of these calls and still has nowhere to put a name.
		return isDefaultClient(fn.X, client) && startsARequest(fn.Sel.Name)
	case *ast.Ident:
		// A dot import spells it unqualified.
		return client == "" && startsARequest(fn.Name)
	}
	return false
}

// isDefaultClient matches net/http's package-level client, by name.
//
// A convenience method on a *http.Client VARIABLE is not matched, and cannot be
// without type information a syntactic census does not have — `c.Get(url)` is
// indistinguishable here from any other Get. The shared client is the one
// spelling that is decidable, and it is also the one somebody reaches for when
// they are not building a request at all.
func isDefaultClient(expr ast.Expr, client string) bool {
	selector, isSelector := expr.(*ast.SelectorExpr)
	if !isSelector || selector.Sel.Name != "DefaultClient" {
		return false
	}
	pkg, isIdent := selector.X.(*ast.Ident)
	return isIdent && pkg.Name == client
}

// buildsAnOwnedRequest matches only the constructors that hand BACK a request —
// the ones whose headers the caller still owns.
func buildsAnOwnedRequest(call *ast.CallExpr, client string) bool {
	switch fn := call.Fun.(type) {
	case *ast.SelectorExpr:
		pkg, isIdent := fn.X.(*ast.Ident)
		return isIdent && pkg.Name == client && strings.HasPrefix(fn.Sel.Name, "NewRequest")
	case *ast.Ident:
		return client == "" && strings.HasPrefix(fn.Name, "NewRequest")
	}
	return false
}

// startsARequest names the net/http functions that put a request on the wire.
//
// The CONVENIENCE forms are here beside NewRequest, and they are the sharper
// half: http.Get and its siblings build and send in one call, so there is no
// request to set a header on and the call is anonymous by construction. A
// census that only knew NewRequest would report a clean tree over one, and its
// floor could not catch that — a smaller count still clears it.
func startsARequest(name string) bool {
	switch {
	case strings.HasPrefix(name, "NewRequest"):
		return true
	case name == "Get", name == "Post", name == "PostForm", name == "Head":
		return true
	}
	return false
}

// The detector, from the other end. A census over an ABSENCE is the easiest
// kind to have stop working: it reports a clean tree by finding nothing, which
// is also what it does when it has stopped looking.
func TestTheAnonymityCensusSeesEachShapeARequestIsBuiltIn(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		source string
		want   int
	}{
		{
			name: "a request built and sent with no agent",
			source: "package p\nimport \"net/http\"\nfunc call() {\n" +
				"\treq, _ := http.NewRequest(\"GET\", \"https://x.test\", nil)\n\t_ = req\n}\n",
			want: 1,
		},
		{
			name: "the context form is the same request",
			source: "package p\nimport (\n\t\"context\"\n\t\"net/http\"\n)\nfunc call(ctx context.Context) {\n" +
				"\treq, _ := http.NewRequestWithContext(ctx, \"GET\", \"https://x.test\", nil)\n\t_ = req\n}\n",
			want: 1,
		},
		{
			name: "a request that names the caller",
			source: "package p\nimport \"net/http\"\nfunc call() {\n" +
				"\treq, _ := http.NewRequest(\"GET\", \"https://x.test\", nil)\n" +
				"\treq.Header.Set(\"User-Agent\", \"margince-x/1.0\")\n}\n",
			want: 0,
		},
		{
			// The header's canonical spelling is not the only one Go accepts,
			// and a census that insisted on it would report a named request.
			name: "the header is matched however it is cased",
			source: "package p\nimport \"net/http\"\nfunc call() {\n" +
				"\treq, _ := http.NewRequest(\"GET\", \"https://x.test\", nil)\n" +
				"\treq.Header.Set(\"user-agent\", \"margince-x/1.0\")\n}\n",
			want: 0,
		},
		{
			// The WORDS are not the write. A builder that complains about
			// anonymity would otherwise mark itself identified, and the census
			// would report a clean tree over the very call it exists to find.
			name: "naming the header without setting it is not naming the caller",
			source: "package p\nimport (\n\t\"log\"\n\t\"net/http\"\n)\nfunc call() {\n" +
				"\treq, _ := http.NewRequest(\"GET\", \"https://x.test\", nil)\n" +
				"\tlog.Printf(\"User-Agent missing on %v\", req)\n}\n",
			want: 1,
		},
		{
			// A map keyed "User-Agent" writes no header at all.
			name: "a header set on something that is not a request header",
			source: "package p\nimport \"net/http\"\nfunc call(m map[string]string) {\n" +
				"\treq, _ := http.NewRequest(\"GET\", \"https://x.test\", nil)\n" +
				"\t_ = req\n\tm[\"User-Agent\"] = \"x\"\n}\n",
			want: 1,
		},
		{
			name: "an aliased net/http builds the same request",
			source: "package p\nimport nethttp \"net/http\"\nfunc call() {\n" +
				"\treq, _ := nethttp.NewRequest(\"GET\", \"https://x.test\", nil)\n\t_ = req\n}\n",
			want: 1,
		},
		{
			// THIS request's header, not any header the function holds. A
			// builder that names the caller on something else it is composing
			// still sends the request it built with Go's default agent.
			name: "the agent set on a different header is not this request's",
			source: "package p\nimport \"net/http\"\nfunc call(out *http.Request) {\n" +
				"\treq, _ := http.NewRequest(\"GET\", \"https://x.test\", nil)\n" +
				"\tout.Header.Set(\"User-Agent\", \"margince-x/1.0\")\n\t_ = req\n}\n",
			want: 1,
		},
		{
			// Built and sent in one call, so there is no request to name the
			// caller on: anonymous by construction, and the census has to say
			// so rather than not see it.
			name: "a convenience call is a request with nowhere to put a name",
			source: "package p\nimport \"net/http\"\nfunc call() {\n" +
				"\tresp, _ := http.Get(\"https://x.test\")\n\t_ = resp\n}\n",
			want: 1,
		},
		{
			name: "a request declared with var is still this function's",
			source: "package p\nimport \"net/http\"\nfunc call() {\n" +
				"\tvar req, _ = http.NewRequest(\"GET\", \"https://x.test\", nil)\n" +
				"\treq.Header.Set(\"User-Agent\", \"margince-x/1.0\")\n}\n",
			want: 0,
		},
		{
			name: "the shared client's convenience call is one of these too",
			source: "package p\nimport \"net/http\"\nfunc call() {\n" +
				"\tresp, _ := http.DefaultClient.Get(\"https://x.test\")\n\t_ = resp\n}\n",
			want: 1,
		},
		{
			// The response is not the request. A convenience call has already
			// gone by the time it answers, so writing the agent onto what came
			// back names nothing.
			name: "naming the caller on a convenience call's response is not naming it",
			source: "package p\nimport \"net/http\"\nfunc call() {\n" +
				"\tresp, _ := http.Get(\"https://x.test\")\n" +
				"\tresp.Header.Set(\"User-Agent\", \"margince-x/1.0\")\n}\n",
			want: 1,
		},
		{
			// EVERY request, not any one. The second goes out with Go's
			// default while the first carries a name.
			name: "one named request does not cover a second in the same function",
			source: "package p\nimport \"net/http\"\nfunc call() {\n" +
				"\treq, _ := http.NewRequest(\"GET\", \"https://x.test\", nil)\n" +
				"\treq.Header.Set(\"User-Agent\", \"margince-x/1.0\")\n" +
				"\treq2, _ := http.NewRequest(\"GET\", \"https://y.test\", nil)\n\t_ = req2\n}\n",
			want: 1,
		},
		{
			// A convenience call can never be named, so one in a function is
			// final whatever else that function names.
			name: "a named request does not cover a convenience call beside it",
			source: "package p\nimport \"net/http\"\nfunc call() {\n" +
				"\treq, _ := http.NewRequest(\"GET\", \"https://x.test\", nil)\n" +
				"\treq.Header.Set(\"User-Agent\", \"margince-x/1.0\")\n" +
				"\tresp, _ := http.Get(\"https://y.test\")\n\t_ = resp\n}\n",
			want: 1,
		},
		{
			// One NAME, two requests. Naming either would mark the name named
			// and leave the other unaccounted for.
			name: "a name bound to two requests cannot be shown named",
			source: "package p\nimport \"net/http\"\nfunc call(second bool) {\n" +
				"\treq, _ := http.NewRequest(\"GET\", \"https://x.test\", nil)\n" +
				"\treq.Header.Set(\"User-Agent\", \"margince-x/1.0\")\n" +
				"\tif second {\n\t\treq, _ = http.NewRequest(\"GET\", \"https://y.test\", nil)\n\t}\n\t_ = req\n}\n",
			want: 1,
		},
		{
			name:   "a function that builds no request",
			source: "package p\nfunc call() string { return \"https://x.test\" }\n",
			want:   0,
		},
		{
			// Per FUNCTION: a file's named request must not vouch for its
			// anonymous one.
			name: "a named request does not cover an anonymous sibling",
			source: "package p\nimport \"net/http\"\nfunc named() {\n" +
				"\treq, _ := http.NewRequest(\"GET\", \"https://x.test\", nil)\n" +
				"\treq.Header.Set(\"User-Agent\", \"margince-x/1.0\")\n}\n" +
				"func bare() {\n\treq, _ := http.NewRequest(\"GET\", \"https://y.test\", nil)\n\t_ = req\n}\n",
			want: 1,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			parsed, err := parser.ParseFile(gatekit.SourceFileSet(), "probe.go", tc.source, 0)
			if err != nil {
				t.Fatalf("parsing the probe: %v", err)
			}
			if got := anonymousRequestBuildersIn(parsed); len(got) != tc.want {
				t.Errorf("the detector found %d anonymous builder(s), want %d: %v", len(got), tc.want, got)
			}
		})
	}
}

// A unit cannot import the core's identities, so it builds its request with
// extension.NewRequest, which names the installation. Such a unit needs no
// register entry; one building a bare net/http request still does.
func TestAUnitBuildingThroughThePublishedConstructorNeedsNoRegisterEntry(t *testing.T) {
	t.Parallel()
	for src, anonymous := range map[string]bool{
		`package u
import ("context"; "net/http"; "github.com/margince/margince/backend/pkg/extension")
func call(ctx context.Context) (*http.Response, error) {
	req, err := extension.NewRequest(ctx, http.MethodGet, "https://provider.example.test", nil)
	if err != nil { return nil, err }
	return extension.OutboundClient().Do(req)
}`: false,
		`package u
import ("context"; "net/http"; "github.com/margince/margince/backend/pkg/extension")
func call(ctx context.Context) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://provider.example.test", nil)
	if err != nil { return nil, err }
	return extension.OutboundClient().Do(req)
}`: true,
	} {
		file, err := parser.ParseFile(token.NewFileSet(), "unit.go", src, 0)
		if err != nil {
			t.Fatal(err)
		}
		if got := len(anonymousRequestBuildersIn(file)) > 0; got != anonymous {
			t.Errorf("reported anonymous = %v, want %v for:\n%s", got, anonymous, src)
		}
	}
}

// unitRoots hold the extension units: those in the tier and the fixtures CI
// stages into it.
var unitRoots = []string{"../extensions", "../fixtures/extensions"}

// TestNoUnitWritesItsOwnUserAgent holds a unit to the name extension.NewRequest
// gives its request. A unit cannot import the core's declared identities, so a
// User-Agent it writes, literal or computed, is one no operator was told about.
func TestNoUnitWritesItsOwnUserAgent(t *testing.T) {
	t.Parallel()
	byDir := map[string][]*ast.File{}
	paths := map[*ast.File]string{}
	eachGoFileUnder(t, unitRoots, func(path string, file *ast.File) {
		if strings.HasSuffix(path, "_test.go") {
			return
		}
		byDir[filepath.Dir(path)] = append(byDir[filepath.Dir(path)], file)
		paths[file] = path
	})
	if len(paths) == 0 {
		t.Fatalf("no unit source under %v, so this census reads nothing", unitRoots)
	}
	var findings []string
	for _, files := range byDir {
		consts := stringConstants(files)
		for _, file := range files {
			if writes := len(userAgentWrites(file, consts)); writes > 0 {
				findings = append(findings, fmt.Sprintf("%s: %d User-Agent write(s)", paths[file], writes))
			}
		}
	}
	sort.Strings(findings)
	if len(findings) > 0 {
		t.Errorf("an extension unit writes its own User-Agent:\n\t%s\n\nBuild the request with "+
			"extension.NewRequest, which sets the identity the core declares for units.",
			strings.Join(findings, "\n\t"))
	}
}

func TestTheUnitUserAgentCensusSeesEveryWayAHeaderIsWritten(t *testing.T) {
	t.Parallel()
	for name, body := range map[string]string{
		"a computed Set":     `req.Header.Set("User-Agent", agent)`,
		"an Add":             `req.Header.Add("user-agent", "relay/1.0")`,
		"a named header":     `req.Header.Set(uaHeader, agent)`,
		"an index write":     `req.Header["User-Agent"] = []string{agent}`,
		"a whole header map": `req.Header = http.Header{"User-Agent": {agent}}`,
	} {
		src := `package u
import "net/http"
const uaHeader = "User-Agent"
func call(req *http.Request, agent string) { ` + body + ` }`
		file, err := parser.ParseFile(token.NewFileSet(), "unit.go", src, 0)
		if err != nil {
			t.Fatal(err)
		}
		if len(userAgentWrites(file, stringConstants([]*ast.File{file}))) != 1 {
			t.Errorf("%s: the census did not see the write in %s", name, body)
		}
	}
}
