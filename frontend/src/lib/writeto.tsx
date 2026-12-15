// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { createContext, type ReactNode, useContext } from "react";
import type { RelinkKind } from "./recordtargets";

/**
 * Writing to an address, from wherever the address is shown.
 *
 * An address on a record header, in a rail's details row, on a card listing
 * the account's contacts: each is a way to ACT, and the act is the product's
 * composer — the one place a message is drafted, gated on consent, sent and
 * filed against the record it was written from. Handing the address to the
 * reader's own mail client instead (a `mailto:`) sent the message AROUND the
 * product: nothing was filed, no consent was asked, and the thread the record
 * shows had a hole where the reply arrived.
 *
 * ONE host, mounted once in the authenticated shell, so a surface that shows an
 * address needs to know nothing about composers: it names the record the
 * address belongs to and calls. A page that already keeps a composer of its
 * own — the contact page, whose drawer also offers chat transports — answers
 * the same call with that one through `WriteToProvider`, so its address and
 * its header verb open the same drawer rather than two.
 * The host is `WriteToHost` in `features/settings/writetohost.tsx`.
 *
 * The composer opens even when the reader has no mailbox to send from. It then
 * says so, links to Connections and keeps Send disabled. A `mailto:` only
 * stands in where nothing hosts a composer.
 */

/** The record an address belongs to, which a message to it is filed under. */
export type WriteToRecord = Readonly<{
  entityType: RelinkKind;
  entityId: string;
}>;

/**
 * What a caller asks to write: the record, and the address the message goes
 * to when the caller is holding one — a first message to a record nobody has
 * written to yet has no thread to resolve an addressee from, so the address
 * the reader pressed is the one the composer offers.
 */
export type WriteToTarget = WriteToRecord &
  Readonly<{
    address?: string;
    initialMessage?: Readonly<{ subject: string; body: string }>;
    // Set by an AI verb: the composer drafts on arrival, steered by these
    // words. An empty string still drafts; only an absent one opens empty.
    draftIntent?: string;
  }>;

export type WriteTo = (target: WriteToTarget) => void;

const WriteToContext = createContext<WriteTo | null>(null);

/**
 * The way to write to an address from the product. It is null when nothing
 * hosts a composer, such as a story or a test that mounts a surface alone. A
 * surface answers null with the reader's own mail client, never with a press
 * that opens nothing.
 */
export function useWriteTo(): WriteTo | null {
  return useContext(WriteToContext);
}

/**
 * A page's own answer to the call, for one that keeps its own composer — or
 * null, "nothing writes from here". Always a provider and never the bare
 * children, so the page under it never remounts.
 */
export function WriteToProvider({
  writeTo,
  children,
}: Readonly<{ writeTo: WriteTo | null; children: ReactNode }>) {
  return (
    <WriteToContext.Provider value={writeTo}>
      {children}
    </WriteToContext.Provider>
  );
}
