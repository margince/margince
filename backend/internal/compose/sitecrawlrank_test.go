// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"testing/synctest"

	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
	"github.com/margince/margince/backend/internal/platform/webread"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

func TestClassifyKindSeparatesLegalIdentityFromLegalProductsAndPolicies(t *testing.T) {
	for _, rawURL := range []string{
		"https://example.com/imprint",
		"https://example.com/de/publisher",
		"https://example.com/de/legal",
		"https://example.com/c/legal",
		"https://example.com/legal/miro-imprint",
	} {
		if got := classifyKind(rawURL); got != companiesapi.SiteReadPageKindImpressum {
			t.Errorf("classifyKind(%q) = %q, want impressum", rawURL, got)
		}
	}
	for _, rawURL := range []string{
		"https://example.com/teams/legal",
		"https://example.com/legal/privacy-at-example",
		"https://example.com/legal/terms-of-service",
	} {
		if got := classifyKind(rawURL); got == companiesapi.SiteReadPageKindImpressum {
			t.Errorf("classifyKind(%q) = impressum; a product or policy page must not consume legal-identity budget", rawURL)
		}
	}
}

func TestClassifyKindDoesNotPromoteGuidesBecauseTheirSlugsMentionTeamsOrProducts(t *testing.T) {
	for _, rawURL := range []string{
		"https://example.com/guides/how-teams-use-comments",
		"https://example.com/help/guides/building-a-product-requirement-document",
		"https://example.com/product/ai/use-cases/chat-about-anything",
	} {
		got := classifyKind(rawURL)
		if strings.Contains(rawURL, "/product/") {
			if got != companiesapi.SiteReadPageKindProducts {
				t.Errorf("classifyKind(%q) = %q, want products from the leading path family", rawURL, got)
			}
			continue
		}
		if got != companiesapi.SiteReadPageKindOther {
			t.Errorf("classifyKind(%q) = %q, want other", rawURL, got)
		}
	}
}

// Every URL here is a real path from the demo corpus, and every one of them
// classified `other` before the Vietnamese and Korean words were added — so the
// reader never looked for staff on any of them. vinatechgroup.vn is the case
// that shows what it cost: it names its chairman on /gioi-thieu, the only page
// that DID classify was the English /en/about-us, and that page names nobody,
// so the company read as publishing no staff at all.
func TestClassifyKindReadsVietnameseAndKoreanPageNames(t *testing.T) {
	for rawURL, want := range map[string]companiesapi.SiteReadPageKind{
		"https://vinatechgroup.vn/gioi-thieu":                    companiesapi.SiteReadPageKindAbout,
		"https://thinksmart.com.vn/gioi-thieu":                   companiesapi.SiteReadPageKindAbout,
		"https://tinthanhphat.vn/gioi-thieu/gioi-thieu-cong-ty/": companiesapi.SiteReadPageKindAbout,
		// The one qualifier a real about page carries is the site's OWN name,
		// matched against the host rather than guessed at as grammar.
		"https://tth-automation.com/gioi-thieu-ve-tth-automation.html": companiesapi.SiteReadPageKindAbout,
		"https://hanmyviet.vn/gioi-thieu-han-my-viet.html":             companiesapi.SiteReadPageKindAbout,
		"https://tth-automation.com/lien-he.html":                      companiesapi.SiteReadPageKindContact,
		"https://itgtechnology.vn/lien-he/":                            companiesapi.SiteReadPageKindContact,
		"https://aubot.vn/vi/lien-he/":                                 companiesapi.SiteReadPageKindContact,
		// Korean sites percent-encode Hangul in links; url.Parse decodes it
		// into Path, so both spellings have to land in the same place.
		"https://example.co.kr/회사소개":                                 companiesapi.SiteReadPageKindAbout,
		"https://example.co.kr/%ED%9A%8C%EC%82%AC%EC%86%8C%EA%B0%9C": companiesapi.SiteReadPageKindAbout,
		"https://example.co.kr/임직원":                                  companiesapi.SiteReadPageKindTeam,
		"https://example.co.kr/연락처":                                  companiesapi.SiteReadPageKindContact,
	} {
		if got := classifyKind(rawURL); got != want {
			t.Errorf("classifyKind(%q) = %q, want %q", rawURL, got, want)
		}
	}
}

// The widened vocabulary must not start naming ordinary pages, and every URL
// here is one the FIRST version of it got wrong — matched as a substring
// anywhere in the leading segment rather than as a prefix of it.
//
// They are in the first path segment on purpose: classifyKind only ever looks
// at that one, so a case built from a two-segment path passes without
// exercising the match at all. That was the bug in this test before it was the
// bug in the code.
//
// A false `about` costs more than a missed one: the profile lane spends a
// limited page budget on what classifyKind names, so a wrong classification
// starves the commercial evidence rather than merely failing to help.
func TestClassifyKindStillRefusesOrdinaryPagesInEveryLanguage(t *testing.T) {
	for _, rawURL := range []string{
		// "introducing our new PRODUCT", not an about page.
		"https://example.vn/gioi-thieu-san-pham-moi",
		// A press release. `introduce` is an English verb before it is a page.
		"https://example.com/acme-introduces-widget",
		// Staff BENEFITS, not a staff directory.
		"https://example.co.kr/임직원복지",
		// A new-year greeting, not the chairman's introduction.
		"https://example.co.kr/신년인사말",
		// A product name that happens to contain "lienhe".
		"https://example.com/alienhero",
		// Ordinary section words, deliberately never in the lists.
		"https://example.com/company",
		"https://example.com/info",
		"https://example.co.kr/news",
	} {
		if got := classifyKind(rawURL); got != companiesapi.SiteReadPageKindOther {
			t.Errorf("classifyKind(%q) = %q, want other", rawURL, got)
		}
	}
}

func TestProfileEvidenceReadyRequiresCommercialPages(t *testing.T) {
	pages := make([]crawlPage, profileTriggerNonLegalPages+12)
	for i := range pages {
		pages[i].Kind = companiesapi.SiteReadPageKindImpressum
	}
	if profileEvidenceReady(pages) {
		t.Fatal("legal pages alone must not fire the one-shot profile lane")
	}
	for i := range profileTriggerNonLegalPages {
		pages[i].Kind = companiesapi.SiteReadPageKindAbout
	}
	if !profileEvidenceReady(pages) {
		t.Fatal("the commercial evidence threshold must fire the profile lane")
	}
}

func TestUntakenCandidatesIncludesLinksDiscoveredByAStoppingCommit(t *testing.T) {
	queue := []crawlCandidate{{url: seedURL + "/selected"}, {url: seedURL + "/discovered-at-cap"}}
	got := untakenCandidates(queue, []bool{true})
	if len(got) != 1 || got[0].url != seedURL+"/discovered-at-cap" {
		t.Fatalf("new queue entries without a taken slot are untaken, got %+v", got)
	}
}

func TestAnIndustryPageNamedPublisherIsNotAnImprint(t *testing.T) {
	// "publisher" names an imprint at the top of a site and an ordinary
	// industry everywhere else. arvato.com publishes /industries/publisher
	// in four languages; reading those as legal pages counted six of its 38
	// pages as legal, which starves the commercial evidence the profile is
	// built from and votes in the census that withholds the legal fields.
	legal := []string{
		"https://example.test/publisher",
		"https://example.test/de/publisher",
		"https://example.test/impressum",
	}
	for _, rawURL := range legal {
		if !legalIdentityPath(rawURL) {
			t.Errorf("%s should be read as the site's imprint", rawURL)
		}
	}

	notLegal := []string{
		"https://example.test/industries/publisher",
		"https://example.test/de/branchen/publisher",
		"https://example.test/nl/branches/publisher",
		"https://example.test/pt/setores/publisher",
		"https://example.test/solutions/publisher",
	}
	for _, rawURL := range notLegal {
		if legalIdentityPath(rawURL) {
			t.Errorf("%s is an industry page, not the site's imprint", rawURL)
		}
	}
}

// TestLegalIdentityPathKnowsOtherLanguagesNotMarketingPages widens the legal
// classifier to the mandatory legal-notice page as other countries name it,
// and pins the line it must not cross.
//
// The demo dataset had 60 companies where no page was classified as a legal
// notice, and not one of them yielded a registered address. Most publish
// only /contact and /about — those stay OUT, because an address taken off a
// marketing page is the guess the legal gate exists to refuse.
func TestLegalIdentityPathKnowsOtherLanguagesNotMarketingPages(t *testing.T) {
	for _, url := range []string{
		"https://example.com/mentions-legales",
		"https://example.com/aviso-legal",
		"https://example.com/note-legali",
		"https://example.com/legal-notice",
		"https://example.com/fr/mentions-legales",
	} {
		if !legalIdentityPath(url) {
			t.Errorf("%s is a mandatory legal notice and was not treated as one", url)
		}
	}
	for _, url := range []string{
		"https://example.com/contact",
		"https://example.com/contact-us",
		"https://example.com/about",
		"https://example.com/about-us",
		"https://example.com/company",
		"https://example.com/privacy-policy",
		"https://example.com/terms",
	} {
		if legalIdentityPath(url) {
			t.Errorf("%s is not a legal notice, and treating it as one lets an address come off a marketing page", url)
		}
	}
}

func TestSitemapNudgeReordersOnlyURLsThePathCannotPlace(t *testing.T) {
	opaque, team := seedURL+"/10428", seedURL+"/team"
	if candidatePriority(crawlCandidate{url: opaque, sitemapNudge: 5}) <= candidatePriority(crawlCandidate{url: opaque}) ||
		candidatePriority(crawlCandidate{url: team, sitemapNudge: -5}) != candidatePriority(crawlCandidate{url: team}) {
		t.Error("a nudge must reorder opaque URLs and leave path-classified ones alone")
	}
}

// Each pair is read first-before-second: the path rank decides, a recognized
// page leads within its rank, and the nudge orders opaque URLs of one rank.
func TestSitemapNudgeNeverCrossesAPathRank(t *testing.T) {
	ordered := []struct {
		name          string
		first, second string
		firstNudge    int
		secondNudge   int
	}{
		{"a deep services page leads a nudged opaque one", "/services/a/b/c/d", "/10428", 0, 5},
		{"a floored products page leads a floored opaque one", "/products/a/b/c/d/e/f", "/p/catalog/1", 0, 7},
		{"a shallower opaque page leads a deeper one whatever the nudges", "/10428", "/p/1", -7, 7},
		{"a three-segment opaque page rises with its nudge", "/p/catalog/1", "/p/catalog/2", 5, 0},
		{"a three-segment opaque page falls with its nudge", "/p/catalog/2", "/p/catalog/3", 0, -5},
		{"a two-segment opaque page rises with its nudge", "/p/2", "/p/1", 3, 0},
		{"the lowest nudge still leads boilerplate", "/p/catalog/3", "/blog/post", -99, 0},
	}
	for _, tc := range ordered {
		first := candidatePriority(crawlCandidate{url: seedURL + tc.first, sitemapNudge: tc.firstNudge})
		second := candidatePriority(crawlCandidate{url: seedURL + tc.second, sitemapNudge: tc.secondNudge})
		if first <= second {
			t.Errorf("%s: %s ranks %d, %s ranks %d", tc.name, tc.first, first, tc.second, second)
		}
	}
}

func TestCrawlSpendsItsLastPageOnTheSitemapsPrioritizedURL(t *testing.T) {
	listed, prioritized := seedURL+"/p/1", seedURL+"/p/2"
	site := &fakeSite{pages: seedOnly(), sitemapEntries: []webread.SitemapEntry{{Loc: listed, Priority: 0.5}, {Loc: prioritized, Priority: 1}}}
	site.pages[listed] = fakeSitePage{text: readable("Listed first")}
	site.pages[prioritized] = fakeSitePage{text: readable("Prioritized")}
	crawler := testSiteCrawler(site)
	crawler.maxPages = 2
	crawl, err := crawler.Crawl(context.Background(), seedURL)
	if err != nil || len(crawl.Pages) != 2 || crawl.Pages[1].URL != prioritized {
		t.Fatalf("pages = %v, err = %v, want the seed then %s", crawl.Pages, err, prioritized)
	}
}

func TestRankedCrawlOnlyPromotesExistingPagesWithinBudget(t *testing.T) {
	site := &fakeSite{pages: seedOnly()}
	for _, path := range []string{"/about/details", "/products/catalog", "/opaque"} {
		link := seedURL + path
		site.sitemap = append(site.sitemap, link)
		site.pages[link] = fakeSitePage{text: readable(path)}
	}
	crawler := testSiteCrawler(site)
	crawler.maxPages = 2
	brain := sitePageFactsCompleterStub{reply: `{"order":[999,3,3,1]}`}
	crawl, err := crawler.CrawlStream(t.Context(), seedURL, brain, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(crawl.Pages) != 2 || crawl.Pages[1].URL != seedURL+"/opaque" || crawl.Stopped == nil || *crawl.Stopped != companiesapi.SiteReadReportStoppedReasonSiteReadReportStoppedReasonPageCap {
		t.Fatalf("got %d pages, last %s, stop %v", len(crawl.Pages), crawl.Pages[len(crawl.Pages)-1].URL, crawl.Stopped)
	}
}

func TestRankingProtectsLegalPagesAndFallsBackToPathOrder(t *testing.T) {
	site := &fakeSite{pages: seedOnly("/nav")}
	for i := range 200 {
		site.sitemap = append(site.sitemap, fmt.Sprintf("%s/item%d", seedURL, i))
	}
	site.sitemap = append(site.sitemap, seedURL+"/company/info/impressum")
	crawler := testSiteCrawler(site)
	crawler.maxPages = 3
	queue := []crawlCandidate{{url: seedURL + "/guess", probe: true}}
	for _, link := range site.sitemap {
		queue = append(queue, crawlCandidate{url: link})
	}
	queue = append(queue, linkCandidates([]string{seedURL + "/nav"})...)
	run := crawlRun{crawler: crawler, seedURL: seedURL, queue: queue}
	ranked := run.initialPriorities(t.Context(), sitePageFactsCompleterStub{reply: `{"order":[2,1]}`})
	wave := selectWave(queue, ranked, make([]bool, len(queue)), 3)
	if len(wave) != 3 || !wave[0].probe || wave[1].url != site.sitemap[200] || wave[2].url != seedURL+"/nav" {
		t.Fatalf("ranked wave %v", wave)
	}
	fallback := run.initialPriorities(t.Context(), sitePageFactsCompleterStub{reply: "refused"})
	if !slices.Equal(fallback, run.initialPriorities(t.Context(), nil)) {
		t.Fatal("refusal reordered the queue")
	}
}

// hangingRanker answers only when its caller gives up, and keeps the reason.
type hangingRanker struct{ gaveUp error }

func (h *hangingRanker) Complete(ctx context.Context, _ model.Request) (model.Response, error) {
	<-ctx.Done()
	h.gaveUp = ctx.Err()
	return model.Response{}, h.gaveUp
}

func TestAHangingRankingCallLeavesTimeToCrawl(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		site := &fakeSite{pages: seedOnly()}
		for _, path := range []string{"/about/details", "/products/catalog", "/opaque"} {
			link := seedURL + path
			site.sitemap = append(site.sitemap, link)
			site.pages[link] = fakeSitePage{text: readable(path)}
		}
		crawler := testSiteCrawler(site)
		crawler.maxPages = 2
		ranker := &hangingRanker{}
		crawl, err := crawler.CrawlStream(t.Context(), seedURL, ranker, nil)
		if err != nil {
			t.Fatal(err)
		}
		if len(crawl.Pages) != 2 || crawl.Pages[1].URL != seedURL+"/about/details" {
			t.Fatalf("read %d pages, want the seed and the first page in path order", len(crawl.Pages))
		}
		if !errors.Is(ranker.gaveUp, context.Canceled) {
			t.Errorf("the ranking call ended on %v, want a cancellation, which provider health ignores", ranker.gaveUp)
		}
	})
}
