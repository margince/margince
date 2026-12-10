---
jurisdiction: au
version: 1
created: 2026-11-19
source-checked: 2026-12-09
instruments:
  - name: Spam Act 2003 (Cth)
    effective: 2004-04-10
    provision: "ss. 16-18"
    source-url: https://www.legislation.gov.au/C2004A01214/latest/text
    text-url: https://www.legislation.gov.au/C2004A01214/2016-03-10/2016-03-10/text/original/epub/OEBPS/document_1/document_1.html
    versions-url: "https://api.prod.legislation.gov.au/v1/Versions?%24filter=titleId%20eq%20%27C2004A01214%27&%24select=registerId,start&%24orderby=start"
    text-digest: 013e7d926da51b0284bd80138e13247344f07c7a32057b79b39acdd3b1bf019b
    text-fetched: 2026-12-10
    versions-digest: 0a86539fb05477d6cc13d141bd8da32af7c7c984984d746c2f1845422d08c586
  - name: Spam Regulations 2021 (Cth)
    source-url: https://www.legislation.gov.au/F2021L00285/latest/text
    text-version: current
    text-digest: 33b490707eb088f69aec316e35f68ac188d33c466f7696ab4b265b384386a638
    text-fetched: 2026-12-09
  - name: "Privacy Act 1988 (Cth), Schedule 1"
    effective: 2014-03-12
    provision: "APP 7"
    source-url: https://www.legislation.gov.au/C2004A03712/latest/text
    text-version: current
    text-digest: 3b9202fd4b89b5c5d2f1918496d25a7ac67435af7c8f78b91061c69f0fd514ba
    text-fetched: 2026-12-09
reply-window: 8760h
deal-follow-up-window: 4368h
marketing-exceptions:
  - kind: existing_customer
    requires-sale-evidence: true
    requires-collection-time-opt-out: true
    requires-similarity: true
    requires-no-objection: true
disclosures:
  - kind: objection_route
    marketing-only: true
  - kind: advertiser_contact
    marketing-only: true
fixtures:
  - finding: objection_route
    triggers: au/fixtures/advertising-without-objection-route.md
    clears: au/fixtures/advertising-complete.md
  - finding: advertiser_contact
    triggers: au/fixtures/advertising-without-advertiser-contact.md
    clears: au/fixtures/advertising-complete.md
citations:
  - code: no_marketing_consent
    territorial-test: any_sender
    instrument: "Spam Act 2003 (Cth)"
    provision: "s. 16(1) and (2)"
  - code: marketing_permission_required
    territorial-test: any_sender
    instrument: "Spam Act 2003 (Cth)"
    provision: "s. 16(1) and (2)"
  - code: marketing_consent_required
    territorial-test: any_sender
    instrument: "Spam Act 2003 (Cth)"
    provision: "s. 16(1) and (2)"
  - code: unconfirmed_double_opt_in
    territorial-test: any_sender
    instrument: "Spam Act 2003 (Cth)"
    provision: "s. 16(1) and (2)"
  - code: advertiser_contact
    territorial-test: any_sender
    instrument: "Spam Act 2003 (Cth)"
    provision: "s. 17(1)"
  - code: objection_route
    territorial-test: any_sender
    instrument: "Spam Act 2003 (Cth)"
    provision: "s. 18(1)"
  - code: public_opt_out_link
    territorial-test: any_sender
    instrument: "Spam Act 2003 (Cth)"
    provision: "s. 18(1)"
  - code: marketing_objection
    territorial-test: any_sender
    instrument: "Spam Act 2003 (Cth)"
    provision: "Schedule 2, cl. 6"
  - code: opted_out_after_request
    territorial-test: any_sender
    instrument: "Spam Act 2003 (Cth)"
    provision: "Schedule 2, cl. 6"
  - code: consent_withdrawn
    territorial-test: any_sender
    instrument: "Spam Act 2003 (Cth)"
    provision: "Schedule 2, cl. 6"
---

# What Australian law requires of an outbound message

This layer rests on the Spam Act 2003, ss. 16 to 18, and the Spam Regulations 2021. Australian
Privacy Principle 7 in the Privacy Act 1988 adds the rules on direct marketing.

## Advertising needs consent (s. 16)

A commercial electronic message with an Australian link needs the recipient's consent. The core
refuses advertising without a recorded consent, so this layer adds no key for it.

## Inferred consent (Schedule 2, cl. 2)

The Act also accepts consent that can be reasonably inferred from conduct and from a business
relationship. The engine models this route as the existing-customer exception, and asks for each of its
conditions:

- a recorded sale to this contact;
- a notice offering a free objection when the address was collected;
- advertising for goods similar to what was bought;
- no standing objection.

The Act names neither similarity nor the notice at collection. The layer asks for both, so it
opens fewer sends than inferred consent does.

## Disclosures

- s. 17: a commercial message names the business that authorised it and says how to reach it
  (`advertiser_contact`).
- s. 18: a commercial message carries a working unsubscribe facility (`objection_route`).
- APP 7.3: direct marketing gives a simple way to opt out.

The Act does not ask for a subject label or limit how often one may send.

## What the engine cannot hold

- s. 18 asks that an unsubscribe request is honoured within five working days. The core stops
  advertising when the request is recorded, which meets it.
- The deemed consent for a conspicuously published address (Schedule 2, cl. 4) depends on the
  message's relevance to the recipient's role. The engine cannot check that, so this layer offers no
  route for it.

## Where this layer takes the stricter reading

- Inferred consent carries all four conditions of the existing-customer exception.
- The Spam Regulations 2021 state no effective date here, because the commencement date was not
  confirmed.

## Review

This layer is a draft. It states no `reviewed` or `reviewer`, so no citation is shown to a rep until
a legal review stamps it.
