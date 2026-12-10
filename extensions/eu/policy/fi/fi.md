---
jurisdiction: fi
version: 1
created: 2026-11-19
source-checked: 2026-12-10
instruments:
  - name: "Laki sähköisen viestinnän palveluista (917/2014)"
    provision: "200–202 §"
    source-url: https://www.finlex.fi/fi/lainsaadanto/2014/917
    text-url: "https://opendata.finlex.fi/finlex/avoindata/v1/akn/fi/act/statute-consolidated/2014/917/fin@20250126"
    versions-url: "https://opendata.finlex.fi/finlex/avoindata/v1/akn/fi/act/statute-consolidated/2014/917"
    text-digest: 90478fd1457a0d3a6bdb4bf05fc3205fda9cd9764ae9668ba9ec9218cdf359d1
    text-fetched: 2026-12-10
    versions-digest: 7445a56f2f3df75b7dcc8dd12cf2fae716a5f75ec9abae78fcc3cb8a211d3e3c
fixtures:
  - finding: objection_route
    triggers: fi/fixtures/advertising-without-objection-route.md
    clears: fi/fixtures/advertising-with-objection-route.md
citations:
  - code: no_marketing_consent
    territorial-test: any_sender
    instrument: "Laki sähköisen viestinnän palveluista (917/2014)"
    provision: "200 § 1 mom."
  - code: marketing_permission_required
    territorial-test: any_sender
    instrument: "Laki sähköisen viestinnän palveluista (917/2014)"
    provision: "200 § 1 mom."
  - code: marketing_consent_required
    territorial-test: any_sender
    instrument: "Laki sähköisen viestinnän palveluista (917/2014)"
    provision: "200 § 1 mom."
  - code: unconfirmed_double_opt_in
    territorial-test: any_sender
    instrument: "Laki sähköisen viestinnän palveluista (917/2014)"
    provision: "200 § 1 mom."
  - code: public_opt_out_link
    territorial-test: any_sender
    instrument: "Directive 2002/58/EC"
    provision: "Art. 13(4)"
---

# What Finnish law requires of an outbound message

This layer sits on `regional/eu.md` and may only tighten it. It rests on sections 200 to 202 of the
Act on Electronic Communications Services (laki sähköisen viestinnän palveluista, 917/2014).

## Advertising to a company

Section 201 lets a sender advertise to a legal person unless it has refused. The engine cannot tell
a company's general address from an individual's own address, so this pack asks for consent for every
address. That is stricter than the law, and the core already applies it.

## The existing-customer exception

Section 200(2) keeps the four conditions of the EU layer. This layer inherits the exception and adds
no key for it.

## Disclosures

The EU layer's disclosures apply. Section 202 also asks that the message shows it is advertising and
who sends it.

## Where this layer takes the stricter reading

- Advertising to a legal person still needs consent here.

## Review

This layer is a draft. It states no `reviewed` or `reviewer`, so no citation is shown to a rep until
a legal review stamps it.
