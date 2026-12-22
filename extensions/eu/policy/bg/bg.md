---
jurisdiction: bg
version: 1
created: 2026-11-19
instruments:
  - name: "Закон за електронната търговия (Electronic Commerce Act)"
    provision: "чл. 6"
  - name: "Закон за електронните съобщения (Electronic Communications Act)"
    source-url: "https://crc.bg/files/Pravna/%D0%9C%D0%B0%D1%80%D0%B8%D1%8F%20%D0%A1%D1%82%D0%B5%D1%84%D0%B0%D0%BD%D0%BE%D0%B2%D0%B0/%D0%97%D0%95%D0%A1-13.02%20%281%29.pdf"
    text-version: as-published
    text-digest: b8e786da0f53e32db129a34767657f5a5c32cb5e85e773074643daa855b32497
    text-fetched: 2026-12-16
marketing-exceptions: []
fixtures:
  - finding: objection_route
    triggers: bg/fixtures/advertising-without-objection-route.md
    clears: bg/fixtures/advertising-with-objection-route.md
citations:
  - code: no_marketing_consent
    territorial-test: any_sender
    instrument: "Directive 2002/58/EC"
    provision: "Art. 13(1)"
  - code: marketing_permission_required
    territorial-test: any_sender
    instrument: "Directive 2002/58/EC"
    provision: "Art. 13(1)"
  - code: marketing_consent_required
    territorial-test: any_sender
    instrument: "Directive 2002/58/EC"
    provision: "Art. 13(1)"
  - code: unconfirmed_double_opt_in
    territorial-test: any_sender
    instrument: "Directive 2002/58/EC"
    provision: "Art. 13(1)"
  - code: public_opt_out_link
    territorial-test: any_sender
    instrument: "Directive 2002/58/EC"
    provision: "Art. 13(4)"
---

# What Bulgarian law requires of an outbound message

This layer sits on `regional/eu.md` and may only tighten it. It rests on art. 6 of the Electronic
Commerce Act (Закон за електронната търговия) and on the Electronic Communications Act (Закон за
електронните съобщения), which carry Art. 13 into Bulgarian law.

## Advertising to a company

This layer asks for consent for every recipient, consumer or company. That is what the EU layer
already applies.

## The existing-customer exception

This layer states no exception. The text this layer was written against does not show that Bulgarian
law carries the existing-customer exception with all four conditions. Until a review confirms it,
the stricter reading holds and consent is the only route.

## Disclosures

The EU layer's disclosures apply. Art. 6 also asks that an unsolicited commercial message is marked
as such; the engine has no marking to check for Bulgaria.

## Where this layer takes the stricter reading

- The existing-customer exception is left out until a review confirms the Bulgarian text.
- The article that sets the marking of a commercial message must be checked by the review.

## Review

This layer is a draft. It states no `reviewed` or `reviewer`, so no citation is shown to a rep until
a legal review stamps it.
