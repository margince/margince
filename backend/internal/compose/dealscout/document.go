// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealscout

// Which sent documents Deal Scout reads as a proposal or a contract. The
// decision is the file's type and the WORDS of its name, never a substring: a
// "Newsletter_Angebote.pdf" carries the word newsletter, and "Vertragsnummer"
// inside a longer word is not a contract.
//
// The matcher is SQL, so the scout can tell which companies qualify before it
// caps how many it reads. The vocabularies stay here, in one place, and reach
// the statement as bound arrays.

import (
	"fmt"
	"slices"
	"strings"

	"github.com/margince/margince/backend/internal/platform/doctext"
	"github.com/margince/margince/backend/internal/shared/kernel/offerwords"
)

// A file that names a bill or a piece of marketing is not a proposal.
// These words outrank the offer and contract words.
var (
	billingWords   = []string{"invoice", "rechnung", "receipt", "quittung", "gutschrift", "hoa don", "hoadon", "bien lai"}
	marketingWords = []string{"newsletter", "brochure", "broschure", "flyer", "catalog", "katalog"}
)

// filenameWordsSQL folds a file name's stem to lower-case ASCII words framed by
// spaces: accents are dropped after NFD decomposition (the Vietnamese đ is a
// letter of its own and is mapped by hand), and every separator and every
// change between letters and digits splits a word, so "Angebot2026_v2.pdf"
// reads " angebot 2026 v 2 ".
func filenameWordsSQL(filename string) string {
	stem := `regexp_replace(` + filename + `, '\.[^./]*$', '')`
	folded := `lower(translate(regexp_replace(normalize(` + stem + `, NFD), '[̀-ͯ]', '', 'g'), 'đĐ', 'dd'))`
	split := `regexp_replace(regexp_replace(` + folded + `, '([[:alpha:]])([[:digit:]])', '\1 \2', 'g'), '([[:digit:]])([[:alpha:]])', '\1 \2', 'g')`
	return `(' ' || btrim(regexp_replace(` + split + `, '[^[:alnum:]]+', ' ', 'g')) || ' ')`
}

// ProposalDocumentSQL is the condition that an attachment is a document whose
// name says it is a proposal or a contract. arg binds the vocabularies.
func ProposalDocumentSQL(filename, contentType string, arg func(any) int) string {
	return namedDocumentSQL(filename, contentType, arg, slices.Concat(offerwords.Offer, offerwords.Contract))
}

// OfferDocumentSQL is ProposalDocumentSQL for a name that says proposal, offer
// or quote. A name that says only contract does not match.
func OfferDocumentSQL(filename, contentType string, arg func(any) int) string {
	return namedDocumentSQL(filename, contentType, arg, offerwords.Offer)
}

func namedDocumentSQL(filename, contentType string, arg func(any) int, named []string) string {
	words := filenameWordsSQL(filename)
	bareType := `lower(btrim(split_part(coalesce(` + contentType + `, ''), ';', 1)))`
	ext := `lower(coalesce(substring(` + filename + ` from '\.[^./]*$'), ''))`
	outranking := slices.Concat(billingWords, marketingWords)
	return fmt.Sprintf(`((%[1]s = ANY($%[3]d) OR (%[1]s = ANY($%[8]d) AND %[2]s = ANY($%[4]d)))
	   AND %[5]s LIKE ANY($%[6]d) AND NOT %[5]s LIKE ANY($%[7]d))`,
		bareType, ext, arg(doctext.OfficeTypes), arg(doctext.OfficeExtensions),
		words, arg(likeWords(named)), arg(likeWords(outranking)), arg(doctext.SniffedOfficeTypes))
}

// likeWords frames each vocabulary entry as a whole-word LIKE pattern.
func likeWords(words []string) []string {
	out := make([]string, 0, len(words))
	for _, word := range words {
		out = append(out, "% "+strings.TrimSpace(word)+" %")
	}
	return out
}
