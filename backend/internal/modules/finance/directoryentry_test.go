// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package finance

import "testing"

func TestADirectoryEntryReadsItsDomainFromTheWebsiteThenTheMailAddress(t *testing.T) {
	cases := []struct {
		name     string
		customer SourceCustomer
		want     string
	}{
		{"website wins", SourceCustomer{Website: "https://www.Acme.example/contact", Email: "billing@other.example"}, "acme.example"},
		{"mail when no website", SourceCustomer{Email: "Billing@Acme.example"}, "acme.example"},
		{"mail when the website is no host", SourceCustomer{Website: "n/a", Email: "billing@acme.example"}, "acme.example"},
		{"nothing stated", SourceCustomer{}, ""},
		{"a single label is no domain", SourceCustomer{Website: "intranet"}, ""},
	}
	for _, c := range cases {
		if got := directoryEntryOf(c.customer).Domain; got != c.want {
			t.Errorf("%s: domain = %q, want %q", c.name, got, c.want)
		}
	}
}

// An entry mirrored before sources stated a domain keeps its hash, so the
// first pass after the upgrade restates nothing it already holds.
func TestAnEntryWithNoDomainKeepsTheHashItWasMirroredUnder(t *testing.T) {
	plain := SourceCustomer{ExternalID: "C-1", DisplayName: "Acme"}
	if got, want := directoryEntryOf(plain).SyncHash, hashOf("C-1", "Acme"); got != want {
		t.Errorf("hash = %s, want the pre-domain hash %s", got, want)
	}
	withSite := plain
	withSite.Website = "acme.example"
	if directoryEntryOf(withSite).SyncHash == directoryEntryOf(plain).SyncHash {
		t.Error("a new domain left the hash unchanged, so the pass would not record it")
	}
}
