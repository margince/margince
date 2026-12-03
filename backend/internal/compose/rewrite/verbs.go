// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package rewrite

// Verb is one rewrite a rep asks for with one press.
type Verb string

// The verbs crm.yaml's RewriteRequest names.
const (
	VerbPolish   Verb = "polish"
	VerbShorter  Verb = "shorter"
	VerbWarmer   Verb = "warmer"
	VerbFormal   Verb = "formal"
	VerbDeadline Verb = "deadline"
)

// instructions are what each verb asks of the model. They live here, never in
// the request, so no caller's text reaches the prompt as an instruction.
var instructions = map[Verb]string{
	VerbPolish: "Improve the wording and flow. Keep the meaning, the facts and the length.",
	VerbShorter: "Use fewer words: join sentences and cut filler, repetition and courtesy padding. " +
		"The greeting line, the request, every name, number, date and open question stay.",
	VerbWarmer: "Make it warmer and friendlier, without getting familiar or gushing. Change the wording of curt sentences. " +
		`You may turn a bare name line such as "Anna," into a greeting such as "Hi Anna,"; ` +
		"add one short friendly opening line; turn a blunt request into a softer question that asks for the same thing; " +
		`and add one short warm closing line such as "Looking forward to hearing from you". ` +
		`The opening and the closing line hold no number, date, day, name or promise. An opt-out or a deadline word such as "unsubscribe" or "immediately" stays as direct as written. ` +
		`Every fact, number, date, count and name stays exactly: "eleven days" never becomes "a few weeks".`,
	VerbFormal: "Make it more formal: in every sentence, statements as much as requests, no contractions, slang or chatty phrases, and complete, courteous sentences. Add no sentence of your own, not even a courtesy line. " +
		`You may change the greeting word ("Hi Anna," becomes "Dear Anna,") and soften a blunt request into a polite one. ` +
		`Every fact, number, date, count and name stays exactly: "eleven days" never becomes "a few weeks".`,
	VerbDeadline: "Add one sentence that asks for an answer by a named date, with that one date and no other fact or promise. " +
		`If the words already ask for the answer by a date that has not passed, or by a day or within a time named in words such as "by Friday" or "within eleven days", keep them as written and add no sentence. ` +
		"Otherwise name a working day a few days after today, written the way the text writes dates.",
}

// Envelope says which words are rewritten. It is the one thing the two
// callers of this path differ in.
type Envelope string

// The envelopes crm.yaml's RewriteRequest names.
const (
	EnvelopeEmail Envelope = "email"
	EnvelopeNote  Envelope = "note"
)

// envelopeRules tells the model what the words are and what their form keeps.
var envelopeRules = map[Envelope]string{
	EnvelopeEmail: `The words are the body of an email the salesperson is about to send. There is no subject to rewrite: return an empty subject.
Keep the greeting line as its own line, then a blank line. Write plain text, with a blank line between paragraphs. Write no sign-off and no signature: sending adds the sender's own.`,
	EnvelopeNote: `The words are a task or note the salesperson typed into a CRM, so a colleague reads it clearly at a glance.
Add no greeting, no sign-off and no comment on the text. The subject is one short line, and an empty subject stays empty. The body is markdown: keep its lists, emphasis and links as markdown.`,
}

// warmerEmailRule is what Warmer's mail may add around the body. The name and
// the signature still come from the signature added on send.
const warmerEmailRule = `For this ask the greeting line may become a greeting word and the name ("Anna," becomes "Hi Anna,"), and the body may end with one short warm closing line. Still write no name after it and no signature.`

// envelopeRule is the envelope's rule, with what the verb may add to it.
func envelopeRule(e Envelope, v Verb) string {
	rule := envelopeRules[e]
	if e == EnvelopeEmail && v == VerbWarmer {
		rule += "\n" + warmerEmailRule
	}
	return rule
}

// Admits reports whether the envelope offers the verb. A note offers Polish
// alone; the composer offers every verb.
func (e Envelope) Admits(v Verb) bool {
	if _, known := instructions[v]; !known {
		return false
	}
	switch e {
	case EnvelopeEmail:
		return true
	case EnvelopeNote:
		return v == VerbPolish
	default:
		return false
	}
}
