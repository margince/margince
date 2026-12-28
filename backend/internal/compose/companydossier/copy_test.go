// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package companydossier

// Every language the product ships labels every dossier field it can state.
//
// A label missing in one language is not a wrong sentence, it is an absent one:
// fieldSentence SKIPS a field it has no label for, so the dossier would quietly
// carry fewer statements in that language than in English.

import (
	"testing"

	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
	"github.com/margince/margince/backend/internal/shared/kernel/langcopy/langcopytest"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

func TestEveryShippedLanguageLabelsTheDossier(t *testing.T) {
	t.Parallel()
	langcopytest.Census(t, dossierLabels)
	langcopytest.GermanStyle(t, dossierLabels)
	langcopytest.Census(t, standingLabels)
	langcopytest.GermanStyle(t, standingLabels)
	langcopytest.Census(t, lifecycleWords)
	langcopytest.GermanStyle(t, lifecycleWords)
	langcopytest.Census(t, map[string]phrase{"unconfirmedOfferingCap": unconfirmedOfferingCap})
	langcopytest.GermanStyle(t, map[string]phrase{"unconfirmedOfferingCap": unconfirmedOfferingCap})
}

func TestAnUnshippedLanguageFallsBackToTheEnglishDossierLabels(t *testing.T) {
	field := companiesapi.CompanyProfileFieldFieldIcp
	got, ok := labelFor(field, "kl")
	if !ok {
		t.Fatalf("%s is not labelled at all", field)
	}
	if want := dossierLabels[field].In(textlang.English); got != want {
		t.Fatalf("an unshipped language answered %q, want the English %q", got, want)
	}
}
