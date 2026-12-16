// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package offerwords holds the words a name uses for an offer or a contract. A
// pipeline stage, a file name and Deal Scout all read these lists, so a word
// added here is recognised by each of them.
package offerwords

// Offer are the words that name a proposal or a quote in German, English and
// Vietnamese. They are written without accents, because readers compare names
// after folding accents away. A two-word entry matches two neighbouring words.
var Offer = []string{
	"angebot", "kostenvoranschlag", "proposal", "quote", "quotation", "offer",
	"bao gia", "baogia", "de xuat",
}

// Contract are the words that name a contract. A contract is not an offer, so
// a reader of offers leaves them out.
var Contract = []string{
	"vertrag", "rahmenvertrag", "vertragsentwurf", "contract", "agreement", "sow", "msa",
	"statement of work", "hop dong", "hopdong",
}
