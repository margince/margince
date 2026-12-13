// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package mailcopy owns localized outbound vocabulary.
// The screen-label parity gate keeps shared metric definitions consistent.
package mailcopy

import (
	"slices"
	"strings"
)

// Language is a base language this installation can send in. The set is the
// contract's `base_language` enum, and English is what an installation that
// names none is treated as speaking.
type Language string

// The languages this build has copy for, which the gate holds equal to the
// contract's own base_language enum.
const (
	English    Language = "en"
	German     Language = "de"
	Vietnamese Language = "vi"
)

// Fallback keeps password links and other notices readable when a language has no copy.
const Fallback = English

// Languages is every language this build carries copy for, in a stable order.
//
// DERIVED from the catalog rather than restated. The set is already written
// three times — the constants above, the map catalog.go builds, and
// textlang.Shipped — and a fourth hand-written list would be the one that goes
// stale: a language added to the catalog but forgotten here would publish two
// wordings where three are needed and pin two hashes where three are, with
// nothing failing to say so.
//
// Sorted so a caller writing one row per language writes them the same way on
// every boot. Map iteration is random, and a bootstrap that inserted three rows
// in a different order each time would be harder to read in an audit log than
// it needs to be.
//
// Held by: TestTheMailCatalogSpeaksEveryLanguageTheContractAdmits
// (backend/gates/mailcopy_test.go), which fails when the contract admits a
// language the catalog has no copy for — so a set this returns short is a set
// that gate has already refused.
func Languages() []Language {
	out := make([]Language, 0, len(catalog))
	for language := range catalog {
		out = append(out, language)
	}
	slices.Sort(out)
	return out
}

// For is the copy one installation's mail is written in.
func For(language string) Copy {
	return catalog[Carried(language)]
}

// Carried is the language a mail in language is written in: language itself
// when this build has copy for it, else Fallback.
func Carried(language string) Language {
	if Known(language) {
		return Language(language)
	}
	return Fallback
}

// Known reports whether this build carries copy for a language.
//
// Separate from For because For ANSWERS for every language — that is what makes
// it safe to call — and a caller asking "is this one carried?" cannot tell a
// real entry from the fallback by looking at what came back. Comparing a field
// against English would call a language missing the moment one of its labels
// legitimately matched English's.
func Known(language string) bool {
	_, known := catalog[Language(language)]
	return known
}

// Copy holds the strings the senders need, in one language.
//
// A field left out of an entry below is the empty string, which for a subject
// is a message a mail client files as blank. A keyed struct literal does not
// require every field, so the compiler will not say so — and neither would a
// map. What says so is
// TestTheMailCatalogSpeaksEveryLanguageTheContractAdmits, which walks every
// field of every language: that is what stops a language reaching a mailbox
// half-written.
type Copy struct {
	MailCurrent          string
	MailStale            string
	MailMembersCounted   string
	MailManagerResponse  string
	BusinessPurpose      string
	MarketingPurpose     string
	TransactionalPurpose string
	WeeklyLeads          string
	WeeklyAnswered       string
	WeeklyBreached       string
	WeeklyMeetings       string
	WeeklyNextSteps      string
	WeeklyPromises       string

	MailTeamOpen string
	MailTeamDay  string

	WeeklyWonOne   string
	WeeklyWonMany  string
	WeeklyDoneOne  string
	WeeklyDoneMany string
	MailOpenNow    string
	MailDecisions  string
	MailUpdates    string

	RoomSharedBy   string
	ControllerFrom string
	// The labels over the particulars a controller mail discloses, each in
	// the mail's language where a translation is stated.
	DisclosureController     string
	DisclosurePrivacyContact string
	DisclosureObjection      string
	DisclosureAdvertiser     string
	AdvertisementLabel       string // identifies advertising as such; %s names the advertiser
	AdvertisingRefusal       string // closes advertising where a pack asks; %s names the advertiser
	AdvertisingDataChoice    string
	// PoweredBy is the small line under the letterhead of mail the system
	// relay sends as the installation.
	PoweredBy string

	ConfirmRecordAction  string
	ConfirmConsentAction string
	NoticeAction         string
	WeeklyWonRevenue     string
	WeeklyOverview       string
	MailDeadline         string
	ConsentPurposeLabel  string
	// The facts an approval email names, and the card's three sentences for
	// why the reader is asked.
	MailAbout           string
	MailProposal        string
	MailSetOnApproval   string
	MailBurstCount      string
	MailReadFrom        string
	MailPromisedBy      string
	MailInTheirWords    string
	MailWhyYou          string
	MailAlsoChanges     string
	MailPreviewStatus   string
	MailTranscriptOf    string
	MailReasonRequested string
	MailReasonOnBehalf  string
	MailReasonAuthority string

	Language               Language
	MorningPreview         string
	WeeklyPreview          string
	DigestPreview          string
	NotificationPreview    string
	ResetPreview           string
	InvitePreview          string
	RoomPreview            string
	NoticePreview          string
	ConfirmRecordPreview   string
	ConfirmConsentPreview  string
	OptOutAckPreview       string
	RequestAckPreview      string
	RestrictionLiftPreview string

	MailPersonal    string
	MailTeam        string
	MailHelp        string
	MailMissing     string
	InviteBy        string
	MailWhy         string
	MailCoverage    string
	MailReview      string
	MailReply       string
	MailPrepare     string
	MailTask        string
	MailOwner       string
	MailDue         string
	WeeklyCompleted string
	WeeklyResults   string
	RoomSubject     string
	RoomIntro       string
	RoomAction      string
	RoomPersonal    string
	RoomIgnore      string
	RoomDisclosure  string

	// The unsubscribe footer under an outgoing message. A German mail with
	// an English footer is the product speaking two languages in one
	// message, and the footer is the half a recipient reads when they want
	// it to stop.
	UnsubscribeLabel       string
	ManagePreferencesLabel string

	// The closing a send appends for a sender who has written no signature of
	// their own, above their name. Plain, because the sender chose no words
	// for it.
	SignOffClosing string

	// The password reset a colleague asked for.
	ResetSubject string
	ResetIntro   string
	ResetAction  string
	ResetIgnore  string

	// The link an erased subject asked for to be stored again.
	ReturnSubject string
	ReturnIntro   string
	ReturnAction  string
	ReturnIgnore  string
	// ReturnConsentWording is what the subject agrees to by confirming the
	// link. The consent proof records it with ReturnConsentVersion.
	ReturnConsentWording string

	// The invitation an administrator sent on somebody's behalf.
	InviteSubject string
	InviteIntro   string
	InviteAction  string
	InviteIgnore  string

	// The Monday retrospective. WeeklySubject and WeeklyHeading both name the
	// week, because the subject is what tells two of these apart in a list and
	// the heading is what a reader sees once the message is open.
	WeeklySubject        string
	WeeklyHeading        string
	WeeklyTasksDelivered string
	// WeeklyOfDue is the panel's own "{done} of {due}" template, with the two
	// counts as %d in the order the language puts them.
	WeeklyOfDue     string
	WeeklyDealsWon  string
	WeeklyDealsLost string
	WeeklyMoved     string
	WeeklyDecided   string
	WeeklyYes       string
	WeeklyNo        string
	WeeklyQueue     string
	WeeklyActed     string
	WeeklyDismissed string
	WeeklyCarried   string
	WeeklyWhatMoved string
	WeeklyAndMore   string
	WeeklyFullWeek  string
	// The question the message closes on, in the panel's own words. The weekly
	// mail reported the week and asked nothing, so it read as a receipt for
	// work already done — while the screen it links to opens with a panel
	// inviting the reader to plan the next one.
	// The three outcomes a deal line reports, lower-case because they are read
	// inside a sentence rather than as a label.
	WeeklyOutcomeWon   string
	WeeklyOutcomeLost  string
	WeeklyOutcomeMoved string
	// What a figure says in place of a count its source did not fully measure.
	// They are the panel's words, with {date} and {value} kept as placeholders.
	WeeklyNotRecorded   string
	WeeklyRecordedFrom  string
	WeeklyNoRecords     string
	WeeklyPartialFrom   string
	WeeklyPartialValue  string
	WeeklyBeforeHistory string
	// WeeklyUnavailable stands where Won would be when its bookings were not read.
	WeeklyUnavailable string

	// The two links the installation sends as ITSELF rather than on a rep's
	// behalf: the confirm-details link and the double-opt-in link.
	//
	// These are the hardest copy in the catalog to get wrong safely. Both go to
	// somebody who did not ask for them and may not remember the company, so a
	// bare "confirm your details" reads exactly like a phishing mail; and both
	// are EVIDENCE — the consent proof records which version a contact was
	// shown, so what these say is what an installation will one day have to
	// stand behind. A translation that softens "we will not write to you about
	// it" into a pleasantry changes what was promised, not just how it reads.
	ConfirmRecordSubject  string
	ConfirmRecordBody     string
	ConfirmConsentSubject string
	ConfirmConsentBody    string
	// The PRIVACY NOTICE, which asks for nothing.
	//
	// It is a separate message from the record confirmation beside it because
	// the two do different jobs and only one of them is owed. Art. 14 requires
	// telling somebody we hold their data; it requires no answer from them. The
	// record confirmation discharges that duty and ALSO asks whether they want
	// to hear from us — a marketing question riding a legal obligation, which
	// is the arrangement a supervisory authority reads as consent obtained
	// under pressure.
	//
	// It also reaches contacts the other one cannot. A contact who asked us to
	// stop is still owed their disclosure, and only the privacy-notice category
	// survives that stop (consent/authorizesuppression.go's
	// survivesARestriction). Before this template existed the duty was owed and
	// undeliverable.
	NoticeSubject string
	NoticeBody    string
	// ConfirmMarketingAsk is the QUESTION ON THE PAGE, not in the mail — the
	// sentence beside the yes/no a subject actually answers.
	//
	// It lives in this catalog rather than in the frontend's because it is the
	// proposition a consent is given to, and a proof row that quoted a string
	// the client sent would be evidence the client wrote. Published through the
	// same text-version machinery as the mail wording, so the grant can name
	// the row the controller published.
	//
	// ConfirmMarketingYes and ConfirmMarketingNo are the two answers, here for
	// the same reason: what a subject chose is part of what they were asked.
	ConfirmMarketingAsk string
	ConfirmMarketingYes string
	ConfirmMarketingNo  string
	// ConfirmSubscriptionAsk is the OTHER question: a dedicated subscription
	// link names the purpose it was minted for. Binding either door to the
	// other's sentence would record somebody agreeing to something they were
	// not asked. A confirm page fills {purpose}, {controller}, {frequency} and
	// {privacy_page}. The Unscheduled one, for a purpose that is not
	// advertising, names no frequency and no unsubscribe link, and
	// ConfirmConsentConfirm confirms it.
	ConfirmSubscriptionAsk            string
	ConfirmSubscriptionAskUnscheduled string
	ConfirmSubscriptionConfirm        string
	ConfirmConsentConfirm             string
	// The words a purpose's frequency is named by inside that sentence.
	FrequencyWeekly    string
	FrequencyMonthly   string
	FrequencyQuarterly string
	// ControllerFallback names the sender in a question when the installation
	// has stated no legal name. The confirm screen's confirm.controllerFallback
	// holds the same words.
	ControllerFallback string
	// ConfirmPersonal says the link is the reader's alone. ConfirmExpiry is
	// APPENDED to it when the link has a date, with the date as %s.
	//
	// Two strings rather than one sentence with a substitution: the shipped
	// English replaced a phrase inside its own body text, which only works
	// while every language spells that sentence the same way.
	ConfirmPersonal string
	ConfirmExpiry   string
	// ZoneOfCountry names the recipient's local time by their country, with
	// the country's name as %s.
	ZoneOfCountry string
	// The closing line, different for the two messages: a record confirmation
	// asks nothing of its reader, while an unanswered opt-in withholds the
	// permission until they answer.
	ConfirmRecordIgnore  string
	ConfirmConsentIgnore string
	// The details check for a recipient who may not be asked about news in
	// it: the same invitation and closing, with no word about news.
	ConfirmRecordCheckBody   string
	ConfirmRecordCheckIgnore string
	// The privacy notice's closing line. It asks for nothing, so it says so:
	// a reader who does nothing has lost nothing, which is what makes this a
	// notice rather than a request.
	NoticeIgnore string

	// PreviewLinkMarker stands where the link goes in a preview, which mints none.
	// SentLinkMarker stands for it in the timeline copy of a sent mail.
	PreviewLinkMarker string
	SentLinkMarker    string

	// The opt-out acknowledgement, which Decree 91/2020/ND-CP Art. 20 owes a
	// Vietnamese recipient who refuses advertising email: a receipt sent at once.
	// OptOutAckBody takes the time the refusal arrived (%[1]s), the time
	// sending stopped (%[2]s) and their offset from UTC (%[3]s). The Vietnamese
	// wording names Vietnam time instead, as the decree's receipt reads.
	//
	// IT CARRIES NO LINK and no advertising of its own. This is the one message
	// the product sends to somebody who has just told it to stop, so anything
	// in it beyond "we heard you" would be the thing they asked not to receive
	// — and a link asking them to do something more would read as a message
	// that did not take the first answer.
	OptOutAckSubject string
	OptOutAckBody    string
	OptOutAckIgnore  string

	// The request receipt: the first answer a data-subject request is owed
	// under a pack that sets one, such as Decree 356/2025/ND-CP Art. 5.
	// RequestAckBody takes the time the request arrived (%[1]s), the date it
	// is carried out by (%[2]s) and their offset from UTC (%[3]s). It carries
	// no link, as the opt-out receipt does not.
	RequestAckSubject string
	RequestAckBody    string

	// The notice GDPR Art. 18(3) owes a contact before their restriction of
	// processing is lifted. It carries no link: it tells, and asks nothing.
	RestrictionLiftSubject string
	RestrictionLiftBody    string

	// The morning brief. Shorter than the weekly on purpose: it arrives every
	// working day, so it names the top of the queue and links to the rest
	// rather than restating a day a reader is about to open anyway.
	MorningSubject string
	// MorningTop heads the ranked lines. MorningAndMore is the "%d more"
	// tail when the queue runs past the cap.
	MorningTop     string
	MorningAndMore string
	// MorningQuiet is the whole body when the queue is empty and the rep asked
	// to hear about quiet days anyway. Nothing else is sent in that case: a
	// heading over an empty list reads as a message that failed to render.
	MorningQuiet   string
	MorningOpenDay string
	// MorningChanges heads the deals Margince changed overnight ("%d" deals);
	// the four kinds label each deal's line.
	MorningChanges, MorningChangesUndo                                 string
	MorningChangeClosed, MorningChangeRedated                          string
	MorningChangeRevalued, MorningChangeProbability, MorningChangeMore string
	MorningChangeMoved                                                 string
	MorningChangeOpened                                                string
	MorningChangeReopened                                              string
	// The deals of Home's read. MorningDeals heads the deals that owe the
	// reader a call today and MorningSuggested the one call Margince suggests.
	// MorningUnchanged marks advice the last email already carried. MorningMoreDeals
	// counts the rest ("%d"), MorningNextReview names the next planned check ("%s")
	// and MorningBuyer labels the buyer's name on a deal line.
	MorningDeals, MorningSuggested, MorningUnchanged  string
	MorningMoreDeals, MorningNextReview, MorningBuyer string
	// MorningSystemIssues counts stopped sources and automations ("%d").
	MorningSystemIssues string

	// The one notice that leaves the product: a decision waiting on a
	// colleague, mailed because they asked for that class by mail.
	//
	// Shorter than either digest, and deliberately so. It carries no counts and
	// no ranking — the notice's own line is the whole of what it has to say —
	// because it arrives the moment the decision is staged rather than on a
	// schedule, and a reader opening it is deciding whether to switch tabs now.
	//
	// NotificationSubject is a PREFIX the notice's own subject follows, the
	// shape the two digests take: the subject is what tells two of these apart
	// in a list, and what it names has to be the thing waiting rather than the
	// message.
	NotificationSubject string
	NotificationIntro   string
	NotificationOpen    string
	WebsiteLeadOpen     string

	// The morning notification digest: the same queue as the line above, for a
	// colleague who asked to hear about a class once a day rather than each time
	// it moves.
	//
	// DigestSubject is a NAME the count follows in brackets, not a prefix a
	// record's title completes: a batch is about five things, and putting one of
	// them in the subject would make the message look like it is about that one.
	//
	// DigestAndMore is the "%d more" tail, and it counts everything the body did
	// not print — the lines that did not fit and the ones the reader's own scope
	// withheld, together.
	//
	// ONE number rather than two, and what that buys is not secrecy: see
	// digestLines in compose/notificationdigestrender.go for what the count does
	// and does not disclose. It is that a second number would be a second thing
	// to keep true, and it would tell this reader only which of their OWN
	// waiting notices had its subject withheld — a set their notification centre
	// already shows them in full.
	DigestSubject string
	DigestIntro   string
	DigestAndMore string
	DigestOpen    string

	// The worklist notices the product raises for itself.
	//
	// Stored on the notice row rather than rendered per reader, and the digest
	// mail quotes the subject verbatim.
	//
	// So a notice is this installation's copy in both places, or it disagrees
	// with itself in one.
	//
	// NoticeBacklogBody counts the waiting decisions, so it carries one %d.
	NoticeSLASubject     string
	NoticeSLABody        string
	NoticeBacklogSubject string
	NoticeBacklogBody    string

	MergeSubject, MergeIntro, MergeWhich, MergeAction, MergeIgnore, MergePreview string
}

// OneLine collapses any run of line breaks and other control separators into
// single spaces, so a stored string cannot forge structure in a message.
//
// EVERY rendered string goes through this, not only the ones that look
// dangerous. A mail body is a line-oriented format a human reads as
// authoritative, so any value reaching it that can hold a newline can write a
// line that looks like ours — a fake count, a fake heading, a "From:" that
// reads as a header. Deal labels, stage names and a model's own sentence are
// each typed or generated somewhere that does not reject a newline, and asking
// every caller to remember is how one of them comes not to.
//
// Here rather than in one sender, because there are two now: the weekly
// retrospective and the morning brief. A second copy of this is a second thing
// to remember to fix.
//
// mailer.Send refuses line breaks in the recipient and the subject, which are
// the header fields. The body is the sender's to keep honest.
func OneLine(text string) string {
	return strings.Join(strings.FieldsFunc(text, LineBreak), " ")
}

// LineBreak reports a rune some reader of plain text draws as a new line.
func LineBreak(r rune) bool {
	return r == '\n' || r == '\r' || r == '\v' || r == '\f' ||
		r == '\u0085' || r == '\u2028' || r == '\u2029'
}
