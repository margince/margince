// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

// Which of an offer's header fields a null can empty.

import (
	offersapi "github.com/margince/margince/backend/internal/contracts/offers"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
)

// validUntilColumn is named because the clear map, the header patch and the
// expiry read all spell it.
const validUntilColumn = "valid_until"

// The offer header columns the insert, the header patch and the clear map all
// spell.
const (
	buyerCompanyColumn = "buyer_company_id"
	introTextColumn    = "intro_text"
	termsTextColumn    = "terms_text"
	templateIDColumn   = "template_id"
	offerNumberColumn  = "offer_number"
)

// clearableOfferColumns are the offer header's nullable columns, by request
// field.
//
// `currency` is absent because it is NOT NULL. An offer is priced in some
// currency or it is not an offer, and a repricing goes through the currency
// change that states its consequence.
//
// Clearing the buyer does not retire the rendering the way a buyer CHANGE
// does. A rendering names the buyer it was made for, and there is no new buyer
// for it to disagree with.
func clearableOfferColumns(current offersapi.Offer) map[string]storekit.Clearable {
	return map[string]storekit.Clearable{
		buyerCompanyColumn: {Column: buyerCompanyColumn, Current: current.BuyerCompanyId},
		introTextColumn:    {Column: introTextColumn, Current: current.IntroText},
		termsTextColumn:    {Column: termsTextColumn, Current: current.TermsText},
		templateIDColumn:   {Column: templateIDColumn, Current: current.TemplateId},
		validUntilColumn:   {Column: validUntilColumn, Current: current.ValidUntil},
	}
}
