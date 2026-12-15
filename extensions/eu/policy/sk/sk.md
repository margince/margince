---
jurisdiction: sk
version: 1
created: 2026-11-19
source-checked: 2026-12-10
instruments:
  - name: "Zákon č. 452/2021 Z. z. o elektronických komunikáciách"
    provision: "§ 116"
    source-url: https://www.slov-lex.sk/ezbierky/pravne-predpisy/SK/ZZ/2021/452/
    text-url: https://static.slov-lex.sk/static/SK/ZZ/2021/452/20260818.html
    versions-url: "https://static.slov-lex.sk/static/SK/ZZ/2021/452/"
    text-digest: 93203b9792065ef911eb5847b2eb8d5dd19d6413873a95f55e431a7939cda9ae
    text-fetched: 2026-12-10
    versions-digest: bab68d3d5cfb7acc38cf88085c14049d8b5936fd9000a2656a5734eb757c12c4
fixtures:
  - finding: objection_route
    triggers: sk/fixtures/advertising-without-objection-route.md
    clears: sk/fixtures/advertising-with-objection-route.md
citations:
  - code: no_marketing_consent
    territorial-test: any_sender
    instrument: "Zákon č. 452/2021 Z. z. o elektronických komunikáciách"
    provision: "§ 116 ods. 3"
  - code: marketing_permission_required
    territorial-test: any_sender
    instrument: "Zákon č. 452/2021 Z. z. o elektronických komunikáciách"
    provision: "§ 116 ods. 3"
  - code: marketing_consent_required
    territorial-test: any_sender
    instrument: "Zákon č. 452/2021 Z. z. o elektronických komunikáciách"
    provision: "§ 116 ods. 3"
  - code: unconfirmed_double_opt_in
    territorial-test: any_sender
    instrument: "Zákon č. 452/2021 Z. z. o elektronických komunikáciách"
    provision: "§ 116 ods. 3"
  - code: public_opt_out_link
    territorial-test: any_sender
    instrument: "Zákon č. 452/2021 Z. z. o elektronických komunikáciách"
    provision: "§ 116 ods. 15"
---

# What Slovak law requires of an outbound message

This layer sits on `regional/eu.md` and may only tighten it. It rests on § 116 of Act No. 452/2021
Coll. on electronic communications (zákon č. 452/2021 Z. z.).

## Advertising to a company

The national rule covers legal persons as well as natural persons, so advertising to a company
address needs consent too. That is what the EU layer already applies.

## The existing-customer exception

The national act keeps the four conditions of the EU layer, so this layer inherits the exception and
adds no key for it.

## Disclosures

The EU layer's disclosures apply.

## Where this layer takes the stricter reading

- The paragraph of § 116 that holds the exception was not checked; the review must add it.

## Review

This layer is a draft. It states no `reviewed` or `reviewer`, so no citation is shown to a rep until
a legal review stamps it.
