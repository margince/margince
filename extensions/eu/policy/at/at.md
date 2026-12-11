---
jurisdiction: at
version: 1
created: 2026-11-19
source-checked: 2026-12-10
instruments:
  - name: "Telekommunikationsgesetz 2021 (TKG 2021)"
    provision: "§ 174"
    source-url: https://www.ris.bka.gv.at/eli/bgbl/i/2021/190/P174/NOR40238632
    text-url: https://ogd.ris.bka.gv.at/Dokumente/Bundesnormen/NOR40238632/NOR40238632.html
    versions-url: "https://data.bka.gv.at/ris/api/v2.6/Bundesrecht?Applikation=BrKons&Gesetzesnummer=20011678&Abschnitt.Von=174&Abschnitt.Bis=174&Abschnitt.Typ=Paragraph"
    text-digest: 19775970f88ca39960418366ec329f3fec7f0099168b96d721182e5c79ba7dd9
    text-fetched: 2026-12-10
    versions-digest: c475c5fd6a344683f3e18818808c44aa549a31da0378b3290a6efbec8a78613c
  - name: "E-Commerce-Gesetz (ECG)"
    provision: "§ 7"
    source-url: https://www.ris.bka.gv.at/eli/bgbl/i/2001/152/P7/NOR40025803
    text-url: https://ogd.ris.bka.gv.at/Dokumente/Bundesnormen/NOR40025803/NOR40025803.html
    versions-url: "https://data.bka.gv.at/ris/api/v2.6/Bundesrecht?Applikation=BrKons&Gesetzesnummer=20001703&Abschnitt.Von=7&Abschnitt.Bis=7&Abschnitt.Typ=Paragraph"
    text-digest: 41683d6bc28f260aa89a3934b020c2d47f2fbebcdcad9e9eb83241cd2a0187ef
    text-fetched: 2026-12-10
    versions-digest: c734f1a1d8f1b84451ecdb642805a80d376364d5af461d7a597ebaaef7e50051
marketing-exceptions: []
fixtures:
  - finding: objection_route
    triggers: at/fixtures/advertising-without-objection-route.md
    clears: at/fixtures/advertising-with-objection-route.md
citations:
  - code: no_marketing_consent
    territorial-test: any_sender
    instrument: "Telekommunikationsgesetz 2021 (TKG 2021)"
    provision: "§ 174 Abs. 3"
  - code: marketing_permission_required
    territorial-test: any_sender
    instrument: "Telekommunikationsgesetz 2021 (TKG 2021)"
    provision: "§ 174 Abs. 3"
  - code: marketing_consent_required
    territorial-test: any_sender
    instrument: "Telekommunikationsgesetz 2021 (TKG 2021)"
    provision: "§ 174 Abs. 3"
  - code: unconfirmed_double_opt_in
    territorial-test: any_sender
    instrument: "Telekommunikationsgesetz 2021 (TKG 2021)"
    provision: "§ 174 Abs. 3"
  - code: public_opt_out_link
    territorial-test: any_sender
    instrument: "Directive 2002/58/EC"
    provision: "Art. 13(4)"
---

# What Austrian law requires of an outbound message

This layer sits on `regional/eu.md` and may only tighten it. It rests on § 174 of the
Telekommunikationsgesetz 2021 (TKG 2021). The E-Commerce-Gesetz (ECG) § 7 adds the list of addresses
whose holders refuse advertising, kept by the regulator RTR.

## Advertising to a company

§ 174(3) TKG 2021 asks for prior consent from every recipient, consumer or company. That is what the
EU layer already applies.

## The existing-customer exception

This layer states no exception. § 174(4) TKG 2021 adds a fifth condition to the four of the EU
layer: the recipient is not on the ECG list of § 7(2) ECG. The engine does not read that list, so it
cannot check the condition. An exception without it would send where Austrian law refuses.

## Disclosures

The EU layer's disclosures apply. § 174(4) also asks that every message offers a free and easy
refusal, which the objection route carries.

## Where this layer takes the stricter reading

- The existing-customer exception is left out, because the ECG list condition cannot be checked.

## Review

This layer is a draft. It states no `reviewed` or `reviewer`, so no citation is shown to a rep until
a legal review stamps it.
