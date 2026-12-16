---
jurisdiction: dk
version: 1
created: 2026-11-19
source-checked: 2026-12-16
instruments:
  - name: "Markedsføringsloven"
    provision: "§ 10"
    source-url: https://www.retsinformation.dk/eli/lta/2024/1420
    text-url: https://www.retsinformation.dk/eli/lta/2024/1420/xml
    versions-url: "https://www.retsinformation.dk/eli/lta/2024/1420.rdfa"
    text-digest: 963c381871e8c4060dd9a17317ed237e803c7dae906fe630cc9580d3767d90ad
    text-fetched: 2026-12-16
    versions-digest: af1871700f33adb9bcdc4348f69c3de2cabe9d933287afe2978088d9ca6ca3ef
fixtures:
  - finding: objection_route
    triggers: dk/fixtures/advertising-without-objection-route.md
    clears: dk/fixtures/advertising-with-objection-route.md
citations:
  - code: no_marketing_consent
    territorial-test: any_sender
    instrument: "Markedsføringsloven"
    provision: "§ 10, stk. 1"
  - code: marketing_permission_required
    territorial-test: any_sender
    instrument: "Markedsføringsloven"
    provision: "§ 10, stk. 1"
  - code: marketing_consent_required
    territorial-test: any_sender
    instrument: "Markedsføringsloven"
    provision: "§ 10, stk. 1"
  - code: unconfirmed_double_opt_in
    territorial-test: any_sender
    instrument: "Markedsføringsloven"
    provision: "§ 10, stk. 1"
  - code: public_opt_out_link
    territorial-test: any_sender
    instrument: "Markedsføringsloven"
    provision: "§ 10, stk. 3"
---

# What Danish law requires of an outbound message

This layer sits on `regional/eu.md` and may only tighten it. It rests on § 10 of the Danish
Marketing Practices Act (markedsføringsloven).

## Advertising to a company

§ 10 covers every recipient, a consumer or a company, so advertising to a company address needs
consent too. That is what the EU layer already applies.

## The existing-customer exception

§ 10(2) keeps the four conditions of the EU layer. This layer inherits the exception and adds no key
for it.

## Disclosures

The EU layer's disclosures apply.

## Review

This layer is a draft. It states no `reviewed` or `reviewer`, so no citation is shown to a rep until
a legal review stamps it.
