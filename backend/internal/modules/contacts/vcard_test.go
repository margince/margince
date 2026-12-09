// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

// The cards real exporters actually emit, not the ones the RFC draws.
//
// Every case here is a shape taken from a working address book — Apple's group
// prefixes, Outlook's quoted-printable, a 2.1-era bare type parameter, the
// query junk a browser leaves on a URL. A parser tested only against the
// specification's examples passes and then meets a file from a laptop.

import (
	"reflect"
	"strings"
	"testing"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
)

type vcardCase struct {
	name string
	card string
	want VCardEntry
}

func TestParseVCardsReadsTheCardsExportersWrite(t *testing.T) {
	cases := []vcardCase{
		{
			name: "a plain 3.0 card",
			card: "BEGIN:VCARD\nVERSION:3.0\nFN:Dana Buyer\nORG:Acme GmbH\nTITLE:VP Finance\n" +
				"EMAIL;TYPE=WORK:dana@acme.example\nTEL;TYPE=CELL:+49 30 111\nEND:VCARD\n",
			want: VCardEntry{
				FullName: "Dana Buyer", Company: "Acme GmbH", Title: "VP Finance",
				Emails: []VCardChannel{{Value: "dana@acme.example", Kind: "work"}},
				Phones: []VCardChannel{{Value: "+49 30 111", Kind: "mobile"}},
			},
		},
		{
			name: "an ORG with departments keeps only the company",
			// The components after the first are departments, and a department
			// is not an employer.
			card: "BEGIN:VCARD\nFN:Sam Rep\nORG:Globex;Sales;EMEA\nEND:VCARD\n",
			want: VCardEntry{FullName: "Sam Rep", Company: "Globex"},
		},
		{
			name: "a card with no FN falls back to the structured name",
			card: "BEGIN:VCARD\nN:Fischer;Lena;;Dr.;\nEND:VCARD\n",
			// Given then family, in reading order; the prefix is dropped
			// because "Dr." is not part of a name this product matches on.
			want: VCardEntry{FullName: "Lena Fischer"},
		},
		{
			name: "Apple's group prefix names the same property",
			card: "BEGIN:VCARD\nFN:Ada Lovelace\nitem1.TEL;type=pref:+44 20 7946\n" +
				"item1.X-ABLabel:main\nEND:VCARD\n",
			want: VCardEntry{
				FullName: "Ada Lovelace",
				// `pref` says which is primary, not what kind it is, so the
				// reader looks past it and lands on the work default.
				Phones: []VCardChannel{{Value: "+44 20 7946", Kind: "work"}},
			},
		},
		{
			name: "a 2.1 bare type parameter",
			card: "BEGIN:VCARD\nVERSION:2.1\nFN:Jean Doe\nTEL;HOME:+33 1 4567\nEND:VCARD\n",
			want: VCardEntry{
				FullName: "Jean Doe",
				Phones:   []VCardChannel{{Value: "+33 1 4567", Kind: "home"}},
			},
		},
		{
			name: "a folded line is one value",
			// A long value is split across lines with a leading space, and a
			// reader taking raw lines stores half an address.
			card: "BEGIN:VCARD\nFN:Wilhelmina Featherstonehaugh-\n Marchbanks\nEND:VCARD\n",
			want: VCardEntry{FullName: "Wilhelmina Featherstonehaugh-Marchbanks"},
		},
		{
			name: "escaped punctuation arrives as punctuation",
			card: `BEGIN:VCARD` + "\n" + `FN:Acme\, Inc.` + "\n" + `ORG:Acme\; Holdings` + "\n" + `END:VCARD` + "\n",
			want: VCardEntry{FullName: "Acme, Inc.", Company: "Acme; Holdings"},
		},
		{
			name: "quoted-printable is decoded",
			card: "BEGIN:VCARD\nFN;ENCODING=QUOTED-PRINTABLE:J=C3=BCrgen M=C3=BCller\nEND:VCARD\n",
			want: VCardEntry{FullName: "Jürgen Müller"},
		},
		{
			name: "a structured address becomes one line and its parts",
			card: "BEGIN:VCARD\nFN:Postal Contact\nADR;TYPE=WORK:;;Hauptstr. 1;Berlin;;10115;Germany\nEND:VCARD\n",
			want: VCardEntry{
				FullName: "Postal Contact", Address: "Hauptstr. 1, Berlin, 10115, Germany",
				PostalAddress: crmcontracts.Address{Line1: new("Hauptstr. 1"), City: new("Berlin"), PostalCode: new("10115"), Country: new("DE")},
			},
		},
		{
			name: "the post-office box and the extended address stay, in line 2",
			card: "BEGIN:VCARD\nFN:Postal Contact\nADR:PO Box 7;Building C;Hauptstr. 1;Berlin;;10115;Germany\nEND:VCARD\n",
			want: VCardEntry{
				FullName: "Postal Contact", Address: "PO Box 7, Building C, Hauptstr. 1, Berlin, 10115, Germany",
				PostalAddress: crmcontracts.Address{
					Line1: new("Hauptstr. 1"), Line2: new("PO Box 7, Building C"),
					City: new("Berlin"), PostalCode: new("10115"), Country: new("DE"),
				},
			},
		},
		{
			name: "the preferred address wins, then the work address, then the first",
			card: "BEGIN:VCARD\nFN:Many Addresses\nADR;TYPE=HOME:;;Home Road 1;Hometown;;11111;\n" +
				"ADR;TYPE=WORK:;;Work Road 2;Worktown;;22222;\nADR;TYPE=HOME,PREF:;;Pref Road 3;Preftown;;33333;\n" +
				"ADR;TYPE=WORK:;;Late Road 4;Latetown;;44444;\nEND:VCARD\n",
			want: VCardEntry{
				FullName: "Many Addresses", Address: "Pref Road 3, Preftown, 33333",
				PostalAddress: crmcontracts.Address{Line1: new("Pref Road 3"), City: new("Preftown"), PostalCode: new("33333")},
			},
		},
		{
			name: "a work address wins over a first home address",
			card: "BEGIN:VCARD\nFN:Two Addresses\nADR;TYPE=HOME:;;Home Road 1;Hometown;;11111;\n" +
				"ADR;TYPE=WORK:;;Work Road 2;Worktown;;22222;\nADR;TYPE=WORK:;;Late Road 4;Latetown;;44444;\nEND:VCARD\n",
			want: VCardEntry{
				FullName: "Two Addresses", Address: "Work Road 2, Worktown, 22222",
				PostalAddress: crmcontracts.Address{Line1: new("Work Road 2"), City: new("Worktown"), PostalCode: new("22222")},
			},
		},
		{
			name: "of two plain addresses the first stays",
			card: "BEGIN:VCARD\nFN:Plain Addresses\nADR:;;First Road 1;Firsttown;;11111;\nADR:;;Second Road 2;Secondtown;;22222;\nEND:VCARD\n",
			want: VCardEntry{
				FullName: "Plain Addresses", Address: "First Road 1, Firsttown, 11111",
				PostalAddress: crmcontracts.Address{Line1: new("First Road 1"), City: new("Firsttown"), PostalCode: new("11111")},
			},
		},
		{
			name: "a country no column stores stays in line 2",
			card: "BEGIN:VCARD\nFN:Postal Contact\nADR:;;Main St 1;Springfield;;12345;Freedonia\nEND:VCARD\n",
			want: VCardEntry{
				FullName: "Postal Contact", Address: "Main St 1, Springfield, 12345, Freedonia",
				PostalAddress: crmcontracts.Address{Line1: new("Main St 1"), Line2: new("Freedonia"), City: new("Springfield"), PostalCode: new("12345")},
			},
		},
		{
			name: "a home email is personal",
			card: "BEGIN:VCARD\nFN:Home Contact\nEMAIL;TYPE=HOME:me@home.example\nEND:VCARD\n",
			want: VCardEntry{
				FullName: "Home Contact",
				Emails:   []VCardChannel{{Value: "me@home.example", Kind: "personal"}},
			},
		},
		{
			name: "a URL with a colon in a quoted parameter is not split early",
			card: `BEGIN:VCARD` + "\n" + `FN:Linked Contact` + "\n" +
				`URL;TYPE="work:main":https://example.com/team/jdoe` + "\n" + `END:VCARD` + "\n",
			want: VCardEntry{FullName: "Linked Contact", URL: "https://example.com/team/jdoe"},
		},
	}

	runVCardCases(t, cases)
}

// Legacy exporters write Latin-1 or Windows-1252 and wrap quoted-printable.
func TestParseVCardsReadsLegacyCharsetsAndRefusesWhatItCannotRead(t *testing.T) {
	cases := []vcardCase{
		{
			name: "a Latin-1 card is read in its charset",
			card: "BEGIN:VCARD\nVERSION:2.1\nFN;CHARSET=ISO-8859-1;ENCODING=QUOTED-PRINTABLE:J=FCrgen M=FCller\n" +
				"ADR;CHARSET=ISO-8859-1;ENCODING=QUOTED-PRINTABLE:;;Stra=DFe 1;M=FCnchen;;80331;Deutschland\nEND:VCARD\n",
			want: VCardEntry{
				FullName: "Jürgen Müller", Address: "Straße 1, München, 80331, Deutschland",
				PostalAddress: crmcontracts.Address{Line1: new("Straße 1"), City: new("München"), PostalCode: new("80331"), Country: new("DE")},
			},
		},
		{
			name: "a value that is not UTF-8 and names no charset is read as Windows-1252",
			card: "BEGIN:VCARD\nFN:Bj\xf6rn Example\nORG:M\xfcller & S\xf6hne\nTITLE;ENCODING=QUOTED-PRINTABLE:Gesch=E4ftsf=FChrer\nEND:VCARD\n",
			want: VCardEntry{FullName: "Björn Example", Company: "Müller & Söhne", Title: "Geschäftsführer"},
		},
		{
			name: "Latin-1 text with an accent before a space is read as Western text",
			card: "BEGIN:VCARD\nFN:Jos\xe9 da Silva\nEND:VCARD\n",
			want: VCardEntry{FullName: "José da Silva"},
		},
		{
			name: "Shift-JIS with no charset is unreadable rather than mojibake",
			card: "BEGIN:VCARD\nFN:Plain Contact\nORG:\x93\x63\x92\x86\x82\xb1\x82\xf1\nEND:VCARD\n",
			want: VCardEntry{FullName: "Plain Contact", Unreadable: []string{"ORG"}},
		},
		{
			name: "GB2312 with no charset is unreadable rather than mojibake",
			card: "BEGIN:VCARD\nFN:Plain Contact\nTITLE:\xd6\xd0\xb9\xfa\nEND:VCARD\n",
			want: VCardEntry{FullName: "Plain Contact", Unreadable: []string{"TITLE"}},
		},
		{
			name: "a quoted-printable soft line break joins the next line",
			card: "BEGIN:VCARD\r\nFN;CHARSET=ISO-8859-1;ENCODING=QUOTED-PRINTABLE:Jos=E9=\r\n da Silva\r\nEND:VCARD\r\n",
			want: VCardEntry{FullName: "José da Silva"},
		},
		{
			name: "a value in a charset this reader does not know is reported unreadable",
			card: "BEGIN:VCARD\nFN:Plain Contact\nTITLE;CHARSET=SHIFT_JIS:\x83\x65\nEND:VCARD\n",
			want: VCardEntry{FullName: "Plain Contact", Unreadable: []string{"TITLE"}},
		},
	}
	runVCardCases(t, cases)
}

func runVCardCases(t *testing.T, cases []vcardCase) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseVCards(strings.NewReader(tc.card))
			if err != nil {
				t.Fatalf("parsing: %v", err)
			}
			if len(got) != 1 {
				t.Fatalf("cards = %d, want 1", len(got))
			}
			assertVCardEntry(t, got[0], tc.want)
		})
	}
}

func TestParseVCardsKeepsAnEscapedSemicolonInsideAComponent(t *testing.T) {
	// A structured value is split on its UNESCAPED semicolons. Decoding first
	// would turn an escaped one inside a family name into a component
	// boundary, and the contact's own identity — what dedupe matches on —
	// would be assembled wrong.
	card := `BEGIN:VCARD` + "\n" + `N:Smith\;Jones;Alice;;;` + "\n" + `END:VCARD` + "\n"
	got, err := ParseVCards(strings.NewReader(card))
	if err != nil {
		t.Fatalf("parsing: %v", err)
	}
	if got[0].FullName != "Alice Smith;Jones" {
		t.Errorf("full name = %q, want %q", got[0].FullName, "Alice Smith;Jones")
	}
}

func TestParseVCardsRefusesAFileTooLargeRatherThanReadingItsPrefix(t *testing.T) {
	// The bound must REFUSE, not truncate: a prefix that parses is an import
	// of part of an address book, and nobody can tell which part.
	var b strings.Builder
	b.WriteString("BEGIN:VCARD\nFN:Big Card\nNOTE:")
	b.WriteString(strings.Repeat("x", vcardMaxBytes))
	b.WriteString("\nEND:VCARD\n")
	if _, err := ParseVCards(strings.NewReader(b.String())); err == nil {
		t.Fatal("an oversized file parsed, want a refusal")
	}
}

func TestParseVCardsReadsOneUnfoldedLineOverAMebibyte(t *testing.T) {
	photo := strings.Repeat("A", 1100<<10)
	got, err := ParseVCards(strings.NewReader("BEGIN:VCARD\nFN:Photo Card\nPHOTO;ENCODING=b:" + photo + "\nEND:VCARD\n"))
	if err != nil || len(got) != 1 || got[0].FullName != "Photo Card" {
		t.Fatalf("a card with a 1.1 MiB photo line: %v / %v, want it read", got, err)
	}
}

func TestParseVCardsRefusesAnOversizedLineInTheProductsWords(t *testing.T) {
	_, err := ParseVCards(strings.NewReader("BEGIN:VCARD\nFN:Big\nNOTE:" + strings.Repeat("x", vcardMaxBytes) + "\nEND:VCARD\n"))
	if err == nil || strings.Contains(err.Error(), "token too long") || !strings.Contains(err.Error(), "exceeds") {
		t.Fatalf("err = %v, want the file-size refusal and not the scanner's token message", err)
	}
}

func TestParseVCardsRefusesACrlfFileCutAtTheBoundRatherThanReadingItsPrefix(t *testing.T) {
	// The first card is complete inside the prefix and fills it. The scanner
	// drops each carriage return, so its own count stays under the bound. The
	// cards after the cut would be dropped without a word.
	const head, tail = "BEGIN:VCARD\r\nFN:First\r\nNOTE:", "\r\nEND:VCARD\r\n"
	var b strings.Builder
	b.WriteString(head)
	b.WriteString(strings.Repeat("x", vcardMaxBytes+1-len(head)-len(tail)))
	b.WriteString(tail)
	b.WriteString("BEGIN:VCARD\r\nFN:Later\r\nEND:VCARD\r\n")
	got, err := ParseVCards(strings.NewReader(b.String()))
	if err == nil {
		t.Fatalf("a CRLF file past the bound parsed %d cards, want a refusal", len(got))
	}
}

func TestParseVCardsReadsEveryCardInAMultiCardFile(t *testing.T) {
	file := "BEGIN:VCARD\nFN:First Contact\nEND:VCARD\n" +
		"BEGIN:VCARD\nFN:Second Contact\nEND:VCARD\n" +
		"BEGIN:VCARD\nFN:Third Contact\nEND:VCARD\n"
	got, err := ParseVCards(strings.NewReader(file))
	if err != nil {
		t.Fatalf("parsing: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("cards = %d, want 3", len(got))
	}
	for i, want := range []string{"First Contact", "Second Contact", "Third Contact"} {
		if got[i].FullName != want {
			t.Errorf("card %d full name = %q, want %q", i, got[i].FullName, want)
		}
	}
}

func TestParseVCardsRefusesAFileItCannotRead(t *testing.T) {
	cases := []struct {
		name string
		file string
	}{
		// An import that quietly drops a contact is worse than one that
		// refuses: the reader has no way to notice who is missing.
		{"a card that never ends", "BEGIN:VCARD\nFN:Truncated Contact\n"},
		// THE SAME MALFORMATION ONE CARD FROM THE END. The card that never
		// ended is in the MIDDLE, so the next BEGIN arrives before the file
		// does — and starting a card over an open one dropped the open one and
		// everything on it. Three cards in, two rows out, and a 200 saying so.
		{
			"a card that never ends, in the middle of the file",
			"BEGIN:VCARD\nFN:Alpha\nEND:VCARD\n" +
				"BEGIN:VCARD\nFN:Beta\n" +
				"BEGIN:VCARD\nFN:Gamma\nEND:VCARD\n",
		},
		{"an END with nothing open", "END:VCARD\nBEGIN:VCARD\nFN:Late\nEND:VCARD\n"},
		// A DELIMITER NAMING SOMETHING ELSE. Read past, the marker is skipped
		// and the properties under it are not: a calendar's fields land on
		// whichever card is open, or vanish where none is, and the file is
		// reported as imported either way.
		{
			"a card wrapped in something that is not a vCard",
			"BEGIN:VCALENDAR\nBEGIN:VCARD\nFN:Inside A Calendar\nEND:VCARD\nEND:VCALENDAR\n",
		},
		{
			"a stray end marker for something else",
			"BEGIN:VCARD\nFN:Fine\nEND:VCARD\nEND:VCALENDAR\n",
		},
		{"a file with no card at all", "this is not a vCard\n"},
		{"an empty file", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ParseVCards(strings.NewReader(tc.file)); err == nil {
				t.Fatal("parsing succeeded, want a refusal")
			}
		})
	}
}

func TestParseVCardsKeepsEveryChannelACardStates(t *testing.T) {
	card := "BEGIN:VCARD\nFN:Many Channels\n" +
		"EMAIL;TYPE=WORK:work@example.com\nEMAIL;TYPE=HOME:home@example.com\n" +
		"TEL;TYPE=WORK:+1 555 0100\nTEL;TYPE=CELL:+1 555 0111\nEND:VCARD\n"
	got, err := ParseVCards(strings.NewReader(card))
	if err != nil {
		t.Fatalf("parsing: %v", err)
	}
	// Both of each: a card listing two addresses is a contact reachable two
	// ways, and keeping one would drop a fact the contact themselves stated.
	if len(got[0].Emails) != 2 {
		t.Errorf("emails = %v, want both", got[0].Emails)
	}
	if len(got[0].Phones) != 2 {
		t.Errorf("phones = %v, want both", got[0].Phones)
	}
}

func assertVCardEntry(t *testing.T, got, want VCardEntry) {
	t.Helper()
	if got.FullName != want.FullName {
		t.Errorf("full name = %q, want %q", got.FullName, want.FullName)
	}
	if got.Company != want.Company {
		t.Errorf("company = %q, want %q", got.Company, want.Company)
	}
	if got.Title != want.Title {
		t.Errorf("title = %q, want %q", got.Title, want.Title)
	}
	if got.URL != want.URL {
		t.Errorf("url = %q, want %q", got.URL, want.URL)
	}
	if got.Address != want.Address {
		t.Errorf("address = %q, want %q", got.Address, want.Address)
	}
	if !reflect.DeepEqual(got.PostalAddress, want.PostalAddress) {
		t.Errorf("postal address parts = %+v, want %+v", got.PostalAddress, want.PostalAddress)
	}
	if !reflect.DeepEqual(got.Unreadable, want.Unreadable) {
		t.Errorf("unreadable = %v, want %v", got.Unreadable, want.Unreadable)
	}
	assertChannels(t, "emails", got.Emails, want.Emails)
	assertChannels(t, "phones", got.Phones, want.Phones)
}

func assertChannels(t *testing.T, what string, got, want []VCardChannel) {
	t.Helper()
	if len(got) != len(want) {
		t.Errorf("%s = %v, want %v", what, got, want)
		return
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("%s[%d] = %+v, want %+v", what, i, got[i], want[i])
		}
	}
}

// A REV outside the storable range reads as no REV. The card then falls back
// to the import's clock, and no statement time is stored that no zone can render.
func TestParseVCardsDropsARevisionNoZoneCanRender(t *testing.T) {
	got, err := ParseVCards(strings.NewReader("BEGIN:VCARD\nFN:Old Card\nREV:00000101T000000Z\nEND:VCARD\n"))
	if err != nil || len(got) != 1 {
		t.Fatalf("ParseVCards = %+v, %v; want one card", got, err)
	}
	if got[0].Revised != nil {
		t.Errorf("Revised = %v, want none for a REV in the year 0", got[0].Revised)
	}
}

// A property line cannot fan out without bound. The byte cap admits one 4 MiB
// line, so the parameter and component counts keep the parse linear.
func TestParseVCardsRefusesAPropertyWithMoreParametersThanACardCarries(t *testing.T) {
	atCap := "TEL" + strings.Repeat(";TYPE=CELL", vcardMaxParams) + ":+49 30 111"
	if _, err := ParseVCards(strings.NewReader("BEGIN:VCARD\nFN:Ada\n" + atCap + "\nEND:VCARD\n")); err != nil {
		t.Fatalf("a property at the parameter cap was refused: %v", err)
	}
	pastCap := "TEL" + strings.Repeat(";TYPE=CELL", vcardMaxParams+1) + ":+49 30 111"
	_, err := ParseVCards(strings.NewReader("BEGIN:VCARD\nFN:Ada\n" + pastCap + "\nEND:VCARD\n"))
	if err == nil || !strings.Contains(err.Error(), "more than 16 parameters") {
		t.Fatalf("err = %v, want the parameter cap named", err)
	}
	hostile := "N" + strings.Repeat(";", 1<<20) + ":Ada"
	if _, err := ParseVCards(strings.NewReader("BEGIN:VCARD\n" + hostile + "\nEND:VCARD\n")); err == nil {
		t.Fatal("a line of a million parameters was read")
	}
}

// A semicolon inside a quoted parameter value separates nothing, so it is not
// counted against the cap.
func TestParseVCardsCountsOnlyTheParametersOutsideQuotes(t *testing.T) {
	card := "BEGIN:VCARD\nFN;X-NOTE=\"" + strings.Repeat("x;", vcardMaxParams+1) + "x\":Ada\nEND:VCARD\n"
	if entry := parseOneCard(t, card); entry.FullName != "Ada" {
		t.Fatalf("FullName = %q, want a card whose quoted parameter holds many semicolons read", entry.FullName)
	}
}

func TestParseVCardsReadsOnlyTheComponentsAStructuredValueCanHold(t *testing.T) {
	card := "BEGIN:VCARD\nN:Lovelace;Ada" + strings.Repeat(";x", 1<<20) + "\nEND:VCARD\n"
	entry := parseOneCard(t, card)
	if entry.FullName != "Ada Lovelace" {
		t.Fatalf("FullName = %q, want the name components read ahead of the cut", entry.FullName)
	}
	if got := len(splitVCardComponents(nil, strings.Repeat(";", 1<<20))); got != vcardMaxComponents {
		t.Fatalf("components = %d, want %d", got, vcardMaxComponents)
	}
}
