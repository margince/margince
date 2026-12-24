// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

import (
	"strings"
	"testing"
)

// nameCase is one header and the reading it must produce. The cases are the real
// headers a Gmail import produced, so the two tables below double as the record
// of what was actually wrong: every `want` is a row that shipped broken before
// the parser existed.
type nameCase struct {
	name        string
	display     string
	email       string
	wantFull    string
	wantFirst   string
	wantLast    string
	wantConfide bool
}

func runNameCases(t *testing.T, cases []nameCase) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := ParseContactName(tc.display, tc.email)
			if got.Full != tc.wantFull {
				t.Errorf("Full = %q, want %q", got.Full, tc.wantFull)
			}
			if got.First != tc.wantFirst {
				t.Errorf("First = %q, want %q", got.First, tc.wantFirst)
			}
			if got.Last != tc.wantLast {
				t.Errorf("Last = %q, want %q", got.Last, tc.wantLast)
			}
			if got.Confident != tc.wantConfide {
				t.Errorf("Confident = %v, want %v", got.Confident, tc.wantConfide)
			}
		})
	}
}

// The address is the only evidence: no display name, or one the parser refused.
func TestParseContactNameReadsTheAddressWhenTheHeaderNamesNobody(t *testing.T) {
	t.Parallel()
	runNameCases(t, []nameCase{
		{
			name:  "dotted local part splits into a first and last name",
			email: "lars.ferner@louis.de", wantFull: "Lars Ferner",
			wantFirst: "Lars", wantLast: "Ferner", wantConfide: true,
		},
		{
			name:  "trailing digits are a handle's tail, not part of the surname",
			email: "charlotte.nguyen2016@gmail.com", wantFull: "Charlotte Nguyen",
			wantFirst: "Charlotte", wantLast: "Nguyen", wantConfide: true,
		},
		{
			name:  "a lone surname names the contact but is not split",
			email: "schluepmann@k5-gmbh.com", wantFull: "Schluepmann",
		},
		{
			name:  "a role mailbox names nobody",
			email: "mail@petereich.com", wantFull: "mail",
		},
		{
			// The live import's defect: title-casing this local part invented a
			// contact called "Contact". A role address keeps its local part
			// lowercase, which is what says it names nobody.
			name:  "the english twin of kontakt names nobody either",
			email: "contact@bajricsanel.example", wantFull: "contact",
		},
		{name: "a header name DV keeps the display-name path", display: "DV", email: "dv@example.com", wantFull: "Dv"},
		{name: "initials are shown as the local part", email: "dv@example.com", wantFull: "dv"},
		{name: "another initials pair", email: "lr@example.com", wantFull: "lr"},
		{name: "dotted initials are not split", email: "d.v@example.com", wantFull: "d.v"},
		{name: "a plus tag does not turn initials into a name", email: "dv+crm@example.com", wantFull: "dv"},
		{name: "a short real first name still reads", email: "kai@example.com", wantFull: "Kai"},
		{name: "three letters stay a name", email: "dvo@example.com", wantFull: "Dvo"},
		{
			name:  "plus-addressing is a routing tag, not a name",
			email: "anna.weber+crm@example.com", wantFull: "Anna Weber",
			wantFirst: "Anna", wantLast: "Weber", wantConfide: true,
		},
		{
			name:  "hyphenated and apostrophed names capitalize every part",
			email: "anne-marie.o'brien@example.com", wantFull: "Anne-Marie O'Brien",
			wantFirst: "Anne-Marie", wantLast: "O'Brien", wantConfide: true,
		},
		{
			name:  "a digits-only local part is not a name",
			email: "2016@example.com", wantFull: "2016",
		},
		{
			name:  "an address with no local part falls back to the raw string",
			email: "nobody", wantFull: "nobody",
		},
		{
			name:  "a departmental mailbox is a role address, not two contacts",
			email: "support.eu@example.com", wantFull: "support.eu",
		},
		{
			name:  "a handle with digits in the middle is not split",
			email: "user2name@example.com", wantFull: "user2name",
		},
	})
}

// What the sender calls themselves, when the header carries it. These rows are
// the display-name path: affiliations, honorifics, surname-first spellings, and
// the client conventions contactnameshouting.go reads.
func TestParseContactNameReadsTheNameAHeaderCarries(t *testing.T) {
	t.Parallel()
	runNameCases(t, []nameCase{
		{
			name:    "a surname-first display name is reversed and its header quotes dropped",
			display: `"Lienesch, André"`, email: "andre.lienesch@louis.de",
			wantFull: "André Lienesch", wantFirst: "André", wantLast: "Lienesch", wantConfide: true,
		},
		{
			name:    "an employer suffixed onto the display name is not a surname",
			display: "Sven Rittau | K5", email: "sven@k5.de",
			wantFull: "Sven Rittau", wantFirst: "Sven", wantLast: "Rittau", wantConfide: true,
		},
		{
			name:    "a parenthesised affiliation is dropped the same way",
			display: "Andreas Stegmann (NFQ)", email: "andreas@nfq.com",
			wantFull: "Andreas Stegmann", wantFirst: "Andreas", wantLast: "Stegmann", wantConfide: true,
		},
		{
			name:    "an honorific is lifted off and never becomes part of the name",
			display: "Dr. Anna Weber", email: "anna.weber@example.com",
			wantFull: "Anna Weber", wantFirst: "Anna", wantLast: "Weber", wantConfide: true,
		},
		{
			name:    "a particle binds to the surname it belongs to",
			display: "Ludwig van Beethoven", email: "lvb@example.com",
			wantFull: "Ludwig van Beethoven", wantFirst: "Ludwig", wantLast: "van Beethoven",
			wantConfide: true,
		},
		{
			name:    "a surname that is only a particle phrase has no first name to report",
			display: "van Dijk", email: "vandijk@example.com", wantFull: "van Dijk",
		},
		{
			name:    "a chosen inner-capital spelling is preserved",
			display: "Ronan McDonald", email: "r@example.com",
			wantFull: "Ronan McDonald", wantFirst: "Ronan", wantLast: "McDonald", wantConfide: true,
		},
		{
			name:    "a department prefix makes the string too long to read as a name",
			display: "MKT-Quynh.Vo Ngoc Nhu Thi Anh", email: "mkt@example.com",
			wantFull: "MKT-Quynh.Vo Ngoc Nhu Thi Anh",
		},
		{
			name:    "a bare honorific names nobody",
			display: "Dr.", email: "d@example.com", wantFull: "Dr.",
		},
		{
			name:    "three plain tokens are ambiguous and are not split",
			display: "Anna Maria Weber", email: "amw@example.com",
			wantFull: "Anna Maria Weber",
		},
		{
			name:    "a second comma means the tail is a credential, not a given name",
			display: "Weber, Anna, PhD", email: "aw@example.com",
			wantFull: "Weber, Anna, PhD",
		},
		{
			name:    "a post-nominal after one comma is dropped, not read as a given name",
			display: "Anna Weber, PhD", email: "aw2@example.com",
			wantFull: "Anna Weber", wantFirst: "Anna", wantLast: "Weber", wantConfide: true,
		},
		{
			name:    "punctuation is not a surname",
			display: "Alice -", email: "a@example.com", wantFull: "Alice -",
		},
		{
			name:    "a name mixing Latin with a look-alike script is never claimed as known",
			display: "Аlice Smith", email: "as@example.com", wantFull: "Аlice Smith",
		},
		{
			name:    "bidi overrides are stripped so the stored name cannot render as another",
			display: "Alice \u202ehtimS\u202c", email: "bidi@example.com",
			wantFull: "Alice htimS", wantFirst: "Alice", wantLast: "htimS", wantConfide: true,
		},
		{
			name:    "a display name typed entirely in capitals is folded to a written name",
			display: "QUANG NGUYEN", email: "quang@example.com",
			wantFull: "Quang Nguyen", wantFirst: "Quang", wantLast: "Nguyen", wantConfide: true,
		},
		{
			name:    "an all-caps particle surname keeps the particle lowercase",
			display: "LUDWIG VAN BEETHOVEN", email: "lvb2@example.com",
			wantFull: "Ludwig van Beethoven", wantFirst: "Ludwig", wantLast: "van Beethoven",
			wantConfide: true,
		},
		{
			name:    "a shouted honorific is still lifted off the name",
			display: "DR. ANNA WEBER", email: "aw3@example.com",
			wantFull: "Anna Weber", wantFirst: "Anna", wantLast: "Weber", wantConfide: true,
		},
		{
			name:    "one acronym inside a mixed-case name is not a shout",
			display: "Ronan MCDONALD Smith", email: "rms@example.com",
			wantFull: "Ronan MCDONALD Smith",
		},
		{
			name:    "a caseless script has nothing to fold",
			display: "寺田文哉", email: "terada@example.com",
			wantFull: "寺田文哉",
		},
		{
			name:    "a display name that is an address names nobody",
			display: "office@tinohaller.com", email: "office@tinohaller.com",
			wantFull: "office",
		},
		{
			name:    "an office code written straight onto the name is not a surname",
			display: "Hang Tran/VNM", email: "hang@example.com",
			wantFull: "Hang Tran", wantFirst: "Hang", wantLast: "Tran", wantConfide: true,
		},
		{
			name:    "a longer mixed-case tail after a slash stays part of the name",
			display: "Anna/Maria Weber", email: "amw2@example.com",
			wantFull: "Anna/Maria Weber",
		},
		{
			name:    "a short tail after a slash is a surname unless it is written as a code",
			display: "Jane Smith/Lee", email: "jsl@example.com",
			wantFull: "Jane Smith/Lee",
		},
		{
			name:    "a bilingual spelling after a slash is not a unit code",
			display: "Ichiro Hasegawa/長谷川一郎", email: "ih@example.com",
			wantFull: "Ichiro Hasegawa/長谷川一郎",
		},
		{
			name:    "a unit code is cut from the end, past a slash the name itself carries",
			display: "Anna/Maria Weber/DE", email: "amw3@example.com",
			wantFull: "Anna/Maria Weber",
		},
		{
			// The name is not SPLIT: isWordLike refuses a token carrying a period,
			// so initials abstain exactly as they do when already mixed-case. What
			// this row pins is the fold — "J.r. Smith" would be a corruption.
			name:    "shouted initials keep both capitals",
			display: "J.R. SMITH", email: "jrs@example.com",
			wantFull: "J.R. Smith",
		},
	})
}

// readName is one display name or address and the name it must be read as.
type readName struct{ in, full, first, last string }

func (want readName) check(t *testing.T, got ParsedName) {
	t.Helper()
	if got.Full != want.full || got.First != want.first || got.Last != want.last {
		t.Errorf("%q read as full %q, first %q, last %q; want %q, %q, %q",
			want.in, got.Full, got.First, got.Last, want.full, want.first, want.last)
	}
}

func TestADisplayNameIsReadWithoutItsTitles(t *testing.T) {
	t.Parallel()
	for _, want := range []readName{
		{"Prof Dr Weiss", "Weiss", "", ""},
		{"Prof. Dr. Weiss", "Weiss", "", ""},
		{"Prof Dr Anne Weiss", "Anne Weiss", "Anne", "Weiss"},
		{"Prof. Dr. Anne Weiss", "Anne Weiss", "Anne", "Weiss"},
		{"Herr Dr Weiss", "Weiss", "", ""},
		{"Herr Dr. Weiss", "Weiss", "", ""},
		{"Dr. Frau Anne Weiss", "Anne Weiss", "Anne", "Weiss"},
		{"Mx. Anne Weiss", "Anne Weiss", "Anne", "Weiss"},
		{"Frau Prof. Dr. Anne Weiss", "Anne Weiss", "Anne", "Weiss"},
		{"Dr. med. Anne Weiss", "Anne Weiss", "Anne", "Weiss"},
		{"Dr med Anne Weiss", "Anne Weiss", "Anne", "Weiss"},
		{"Dr med Weiss", "Weiss", "", ""},
		{"Mag. Anne Weiss", "Anne Weiss", "Anne", "Weiss"},
		{"Dipl.-Ing. Anne Weiss", "Anne Weiss", "Anne", "Weiss"},
		{"Mag Olsen", "Mag Olsen", "Mag", "Olsen"},
		{"Dipl Weber", "Weber", "", ""},
		{"Ths Nguyen", "Nguyen", "", ""},
		{"Dipl Ing Weber", "Weber", "", ""},
		{"Dipl Ing Anna Weber", "Anna Weber", "Anna", "Weber"},
		{"Dr. Phil Weiss", "Phil Weiss", "Phil", "Weiss"},
		{"Dr. Nat Weiss", "Nat Weiss", "Nat", "Weiss"},
		{"Dr. Pol Weiss", "Pol Weiss", "Pol", "Weiss"},
		{"Dr Med Weiss", "Weiss", "", ""},
		{"DR MED Weiss", "Weiss", "", ""},
		{"Dr Med Anne Weiss", "Anne Weiss", "Anne", "Weiss"},
		{"Dr. H.C. Weber", "H.C. Weber", "", ""},
		{"DR PHIL WEISS", "Phil Weiss", "Phil", "Weiss"},
		{"DR. PHIL WEISS", "Phil Weiss", "Phil", "Weiss"},
		{"DR. NAT JOSÉ", "Nat José", "Nat", "José"},
		{"DR. PHIL. WEISS", "Weiss", "", ""},
		{"DR RER NAT WEISS", "Weiss", "", ""},
		{"PROF. DR. H.C. EVA LANG", "Eva Lang", "Eva", "Lang"},
		{"Prof Dr PD Weiss", "Weiss", "", ""},
		{"Dr. Dent", "Dent", "", ""},
		{"DR. DENT", "Dent", "", ""},
		{"Dr Med Dent", "Dent", "", ""},
		{"DR. MED.", "DR. MED.", "", ""},
		{"Dipl Kfm Weber", "Weber", "", ""},
		{"Prof Dr Ir Jansen", "Jansen", "", ""},
		{"Dr med univ Huber", "Huber", "", ""},
		{"Prof Dr theol Weiss", "Weiss", "", ""},
		{"Dr. Sc. Weber", "Weber", "", ""},
		{"MR. PHIL COLLINS", "Phil Collins", "Phil", "Collins"},
		{"MS NAT WEBER", "Nat Weber", "Nat", "Weber"},
		{"Mr Vet Smith", "Vet Smith", "Vet", "Smith"},
		{"Mr. Med Jones", "Med Jones", "Med", "Jones"},
		{"Dr. Herr", "Herr", "", ""},
		{"Frau Herr", "Herr", "", ""},
		{"Hr Weiss", "Weiss", "", ""},
		{"Hr. Anna Weiss", "Anna Weiss", "Anna", "Weiss"},
		{"HR Business Partner", "HR Business Partner", "", ""},
		{"HR Acme", "HR Acme", "HR", "Acme"},
		{"HR Solutions GmbH", "HR Solutions GmbH", "", ""},
		{"HR SOLUTIONS GMBH", "Hr Solutions Gmbh", "", ""},
		{"Univ. Wien", "Univ. Wien", "", ""},
		{"Univ. Bibliothek Wien", "Univ. Bibliothek Wien", "", ""},
		{"Univ.-Prof. Dr. Anna Weiss", "Anna Weiss", "Anna", "Weiss"},
		{"Dr. Wirt", "Wirt", "", ""},
		{"Dipl.-Wirt.-Ing. Anna Weber", "Anna Weber", "Anna", "Weber"},
		{"Dr. med. Phil Weiss", "Phil Weiss", "Phil", "Weiss"},
		{"Fr. Anne Weiss", "Anne Weiss", "Anne", "Weiss"},
		{"Miss Anne Weiss", "Anne Weiss", "Anne", "Weiss"},
		{"Herr Ing Weber", "Weber", "", ""},
		{"FRAU MAG HUBER", "Huber", "", ""},
		{"Mx Mag Olsen", "Mag Olsen", "Mag", "Olsen"},
		{"Miss Mag Olsen", "Mag Olsen", "Mag", "Olsen"},
		{"Dr Rer Nat Weber", "Weber", "", ""},
		{"Dr. Phil Nat Weber", "Phil Nat Weber", "", ""},
		{"Dr oek Weber", "oek Weber", "", ""},
		{"Dr. von Weber", "von Weber", "", ""},
		{"anna Weber", "anna Weber", "anna", "Weber"},
		{"Mr. anna Weber", "anna Weber", "anna", "Weber"},
		{"Herr anna Weber", "anna Weber", "anna", "Weber"},
		{"Dr. van Dijk", "van Dijk", "", ""},
		{"Prof. Dr. Anne von der Au", "Anne von der Au", "", ""},
		{"PROF DR WEISS", "Weiss", "", ""},
		{"PROF DR MED WEISS", "Weiss", "", ""},
		{"DR. MED. ANNA SCHMIDT", "Anna Schmidt", "Anna", "Schmidt"},
		{"DR. C. WEBER", "C. Weber", "", ""},
		{"Dr.", "Dr.", "", ""},
		{"Prof. Dr.", "Prof. Dr.", "", ""},
		{"Frau", "Frau", "", ""},
	} {
		want.check(t, ParseContactName(want.in, "office@example.com"))
	}
}

func TestASurnameFirstDisplayNameIsReadWithoutItsTitles(t *testing.T) {
	t.Parallel()
	for _, want := range []readName{
		{"Weiss, Prof Dr", "Weiss", "", ""},
		{"WEISS, PROF DR MED", "Weiss", "", ""},
		{"Weiss, Prof. Dr. Anne", "Anne Weiss", "Anne", "Weiss"},
		{"Weiss, Prof. Dr. Anna Maria", "Anna Maria Weiss", "", ""},
		{"Dr. Weiss, Anne", "Anne Weiss", "Anne", "Weiss"},
		{"Herr, Michael", "Michael Herr", "Michael", "Herr"},
		{"Dr, Weiss", "Weiss", "", ""},
		{"Prof. Dr., Anne Weiss", "Anne Weiss", "Anne", "Weiss"},
		{"Dr. Dent, Anne", "Anne Dent", "Anne", "Dent"},
		{"Weiss, Dr Med Dent", "Weiss", "", ""},
		{"COLLINS, MR PHIL", "Phil Collins", "Phil", "Collins"},
		{"Dr. Herr, Michael", "Michael Herr", "Michael", "Herr"},
		{"Weiss, Herr", "Weiss", "", ""},
		{"Dr. Wirt, Anna", "Anna Wirt", "Anna", "Wirt"},
		{"anna Weber, Dr.", "anna Weber", "anna", "Weber"},
		{"Weiss, Dr oek", "Weiss, Dr oek", "", ""},
		{"Anna Weber, PhD", "Anna Weber", "Anna", "Weber"},
		{"Anna Weber, Dr.", "Anna Weber", "Anna", "Weber"},
	} {
		want.check(t, ParseContactName(want.in, "office@example.com"))
	}
}

func TestAMailboxNameIsReadWithoutItsTitles(t *testing.T) {
	t.Parallel()
	for _, want := range []readName{
		{"dr.weiss@example.com", "Weiss", "", ""},
		{"prof.dr.weiss@example.com", "Weiss", "", ""},
		{"dr.anne.weiss@example.com", "Anne Weiss", "Anne", "Weiss"},
		{"dr.van.dijk@example.com", "van Dijk", "", ""},
		{"van.dijk@example.com", "van Dijk", "", ""},
		{"herr.weiss@example.com", "Weiss", "", ""},
		{"dr.med.weiss@example.com", "Weiss", "", ""},
		{"Dr.Med.Weiss@example.com", "Weiss", "", ""},
		{"dr.dent@example.com", "Dent", "", ""},
		{"dr.med@example.com", "dr.med", "", ""},
		{"dr.phil.weiss@example.com", "Weiss", "", ""},
		{"hr.acme@example.com", "hr.acme", "", ""},
		{"mx.desk@example.com", "Mx Desk", "Mx", "Desk"},
		{"fr.acme@example.com", "Fr Acme", "Fr", "Acme"},
		{"dr.herr@example.com", "Herr", "", ""},
		{"mr.phil.collins@example.com", "Phil Collins", "Phil", "Collins"},
		{"frau.mag.huber@example.com", "Huber", "", ""},
		{"dipl.weber@example.com", "Weber", "", ""},
		{"ths.nguyen@example.com", "Nguyen", "", ""},
		{"dipl.ing.weber@example.com", "Weber", "", ""},
		{"mag.olsen@example.com", "Mag Olsen", "Mag", "Olsen"},
		{"prof.dr@example.com", "prof.dr", "", ""},
		{"frau@example.com", "frau", "", ""},
		{"dr.aw@example.com", "dr.aw", "", ""},
	} {
		want.check(t, ParseContactName("", want.in))
	}
}

// full_name is NOT NULL, so no input may parse to an empty display string.
func TestParseContactNameAlwaysProducesADisplayableName(t *testing.T) {
	t.Parallel()
	for _, in := range []struct{ display, email string }{
		{display: "", email: "a@b.com"},
		{display: "", email: ""},
		{display: "   ", email: "  "},
		{display: `""`, email: "x@y.com"},
		{display: "|", email: "z@z.com"},
		{display: "...", email: "...@example.com"},
		{display: "", email: "@example.com"},
	} {
		if got := ParseContactName(in.display, in.email); got.Full == "" {
			t.Errorf("ParseContactName(%q, %q) produced an empty Full", in.display, in.email)
		}
	}
}

// A display name is untrusted header text of the sender's choosing. The parser
// must bound it before splitting, or a multi-megabyte value would be tokenized,
// rejoined and handed on to dedupe and the database.
func TestParseContactNameRefusesAnOversizedHeader(t *testing.T) {
	t.Parallel()
	huge := strings.Repeat("A ", 200_000)
	got := ParseContactName(huge, "real.contact@example.com")
	if len([]rune(got.Full)) > maxNameInputRunes {
		t.Errorf("Full is %d runes, want at most %d", len([]rune(got.Full)), maxNameInputRunes)
	}
	// The oversized header is discarded, so the address still names the contact.
	if got.First != "Real" || got.Last != "Contact" {
		t.Errorf("got %q %q, want the address read instead of the huge header", got.First, got.Last)
	}
	if long := ParseContactName("", strings.Repeat("a", 5_000)+"@example.com"); len([]rune(long.Full)) > maxNameInputRunes {
		t.Errorf("oversized address produced %d runes, want at most %d", len([]rune(long.Full)), maxNameInputRunes)
	}
}

// A name is reported only as a PAIR: half a reading is not a name, and the
// split columns must never carry one without the other.
func TestParseContactNameNeverReportsHalfAName(t *testing.T) {
	t.Parallel()
	for _, in := range []struct{ display, email string }{
		{display: "", email: "schluepmann@k5-gmbh.com"},
		{display: "", email: "info@acme.com"},
		{display: "van Dijk", email: "v@d.com"},
		{display: "", email: "lars.ferner@louis.de"},
		{display: "Dr. Anna Weber", email: "a@w.com"},
		{display: "", email: "2016@example.com"},
	} {
		got := ParseContactName(in.display, in.email)
		if (got.First == "") != (got.Last == "") {
			t.Errorf("ParseContactName(%q, %q) = first %q last %q: one set without the other",
				in.display, in.email, got.First, got.Last)
		}
		if got.Confident != (got.First != "" && got.Last != "") {
			t.Errorf("ParseContactName(%q, %q): Confident=%v disagrees with first %q last %q",
				in.display, in.email, got.Confident, got.First, got.Last)
		}
	}
}

func TestInitialsDisplayReplacementReplacesOnlyTheAddressGuess(t *testing.T) {
	t.Parallel()
	unnamed := []string{""}
	cases := []struct {
		name, fullName string
		headers        []string
		email, want    string
		ok             bool
	}{
		{"the guess is replaced", "Dv", unnamed, "dv@example.com", "dv", true},
		{"dotted initials", "D V", unnamed, "d.v@example.com", "d.v", true},
		{"every header naming nobody leaves the address to decide", "Dv", []string{"", "billing"}, "dv@example.com", "dv", true},
		{"no header read proves nothing", "Dv", nil, "dv@example.com", "", false},
		{"a header that spelled the same name stays", "Dv", []string{"", "DV"}, "dv@example.com", "", false},
		{"a typed name stays", "Daniel Vogt", unnamed, "dv@example.com", "", false},
		{"an address that is a name stays", "Dv", unnamed, "anna@example.com", "", false},
		{"a name that is not the guess stays", "DV", unnamed, "dv@example.com", "", false},
		{"an already repaired name is not offered again", "dv", unnamed, "dv@example.com", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, ok := initialsDisplayReplacement(tc.fullName, tc.headers, tc.email)
			if got != tc.want || ok != tc.ok {
				t.Errorf("initialsDisplayReplacement(%q, %q, %q) = %q, %v; want %q, %v",
					tc.fullName, tc.headers, tc.email, got, ok, tc.want, tc.ok)
			}
		})
	}
}
