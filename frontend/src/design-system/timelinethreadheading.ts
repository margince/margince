import type { Locale, useT } from "../i18n";
import { type ContactOn, withWhom } from "./participants";
import { TIMELINE_KIND_LABEL, type TimelineEntry } from "./timelineentry";

// Who was on the other side of a message, for the row's lead line and the
// thread's participant list. The server's own counterparty comes first (it is
// the row model EmailEntry draws), then the resolved link names. Never for a
// withheld row: the name beside a message a reader may not open is the thing
// the audience limited. EmailEntry and TimelineRow both drop it there.
export function otherSideOf(entry: TimelineEntry): string | undefined {
  if (entry.withheld) {
    return undefined;
  }
  return entry.emailSummary?.counterparty?.trim() || entry.counterparts;
}

// The same contacts one at a time, for a set and for a face. The adapter's
// when it had any; otherwise the one phrase the row shows, the best name there
// is and its own key. Nothing on a withheld row, as above.
function otherSide(entry: TimelineEntry): readonly ContactOn[] {
  if (entry.withheld) {
    return [];
  }
  if (entry.counterpartContacts?.length) {
    return entry.counterpartContacts;
  }
  const who = otherSideOf(entry);
  return who ? [{ key: who, name: who }] : [];
}

// Who a thread was with, as one phrase: the other side's names, each once,
// joined once at the end. Joining per message and then collecting the
// phrases listed one contact under two spellings. Our own seats are not
// listed. Every thread on this record is with us, and a name that appears
// on all of them tells a reader nothing.
export function threadParticipants(
  entries: readonly TimelineEntry[],
  t: ReturnType<typeof useT>,
  locale: Locale,
): string | undefined {
  const names = new Set<string>();
  for (const entry of entries) {
    for (const contact of otherSide(entry)) {
      names.add(contact.name);
    }
  }
  return withWhom([...names], t, locale);
}

type ThreadHeading = Readonly<{
  subject: string | undefined;
  chatTitle: string | undefined;
  titledByWords: TimelineEntry | undefined;
  source: TimelineEntry["provenance"];
  sourceInTitle: boolean;
}>;

// The title, from a member whose words the reader may read. A thread every
// member of which is withheld says so where its subject would go.
export function threadHeading(
  entries: readonly TimelineEntry[],
  newest: TimelineEntry,
  participants: string | undefined,
  t: ReturnType<typeof useT>,
): ThreadHeading {
  const titled = entries.find((entry) => !entry.withheld);
  // A chat has no subject, and one message's words as its title would empty
  // that message's row and change with every reply. Where and with whom stay.
  const chatTitle =
    titled?.kind === "message" && !titled.subject?.trim()
      ? [titled.channel ?? t(TIMELINE_KIND_LABEL.message), participants]
          .filter(Boolean)
          .join(" · ")
      : undefined;
  // A chat came in through its channel, whoever wrote last, unless an agent or
  // a relay wrote last: its tag must stay. A title naming the channel says the rest.
  const tagged =
    newest.provenance.kind === "agent" ||
    (newest.provenance.kind === "system" && newest.provenance.relay);
  const source =
    chatTitle && !tagged
      ? (entries.find((entry) => entry.provenance.kind === "connector")
          ?.provenance ?? newest.provenance)
      : newest.provenance;
  return {
    subject: chatTitle ?? titled?.title,
    chatTitle,
    // Any other conversation with no subject is titled by its words. Its
    // message then says only who and when, not those words again.
    titledByWords: chatTitle || titled?.subject?.trim() ? undefined : titled,
    source,
    sourceInTitle:
      chatTitle !== undefined &&
      Boolean(titled?.channel) &&
      source.kind === "connector",
  };
}
