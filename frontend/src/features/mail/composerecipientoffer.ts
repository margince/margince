// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useCallback, useState } from "react";
import { addressKey } from "../../lib/addresskey";
import { useReplyRecipient } from "./composereplyrecipient";

// Where the recipient offer stands, parked with a conversation on a switch.
export type OfferSnapshot = Readonly<{
  offeredAddress: string | undefined;
  offered: boolean;
}>;

type StandingOffer = OfferSnapshot &
  Readonly<{
    /** The conversation the offer stands in. */
    anchor: string | undefined;
    /** A parked offer coming back, which must not re-offer an address the reader removed. */
    restoring: boolean;
    /** The address a change of conversation took out of the offer's slot. The next
     *  one fills that slot even beside recipients the reader typed. */
    vacated: string | undefined;
  }>;

// The field with the offered address in it. A drafted or committed recipient
// outranks the offer, unless the field holds values beside a vacated slot. An
// address already in Cc or Bcc stays there.
export function withOffer(
  current: string[],
  address: string,
  fillsVacancy: boolean,
  copies: readonly string[],
): string[] {
  return offerLands(current, address, fillsVacancy, copies)
    ? [...current, address]
    : current;
}

function offerLands(
  current: readonly string[],
  address: string,
  fillsVacancy: boolean,
  copies: readonly string[],
): boolean {
  if (current.length > 0 && !fillsVacancy) {
    return false;
  }
  const key = addressKey(address);
  return ![...current, ...copies].some((held) => addressKey(held) === key);
}

// The field with a withdrawn offer taken out, in whatever case it stands.
export function withoutOffer(current: string[], previous: string): string[] {
  const key = addressKey(previous);
  return current.filter((address) => addressKey(address) !== key);
}

function movedTo(
  offer: StandingOffer,
  anchor: string | undefined,
): StandingOffer {
  if (offer.restoring) return { ...offer, anchor, restoring: false };
  return {
    anchor,
    offered: false,
    offeredAddress: undefined,
    restoring: false,
    vacated: offer.offeredAddress ?? offer.vacated,
  };
}

// The address the composer offers into To: the thread's counterparty, or the
// record's own address on a first message. It is offered once per
// conversation, and a reader's typing or removal outranks it.
export function useRecipientOffer({
  open,
  isChannelReply,
  answering,
  recordAddress,
  to,
  setTo,
  copies,
}: Readonly<{
  open: boolean;
  isChannelReply: boolean;
  answering: string | undefined;
  recordAddress: string | undefined;
  /** The To on screen. */
  to: readonly string[];
  setTo: (update: (current: string[]) => string[]) => void;
  /** The Cc and Bcc on screen. */
  copies: readonly string[];
}>) {
  // A channel reply resolves its recipient on the server and asks nothing.
  const asksAddress = open && !isChannelReply;
  const { address: replyRecipient } = useReplyRecipient(
    asksAddress ? answering : undefined,
  );
  // The thread wins over the record: the address on the answered message is
  // who that conversation is with.
  const threadRecipient =
    replyRecipient ?? (asksAddress && !answering ? recordAddress : undefined);
  // Keyed on the recipient rather than an empty field. An empty `to` can hide
  // uncommitted typing, or a prefill the reader just deleted.
  const [offer, setOffer] = useState<StandingOffer>({
    anchor: answering,
    offered: false,
    offeredAddress: undefined,
    restoring: false,
    vacated: undefined,
  });
  // The reader has taken the field over. The first keystroke is the signal,
  // because committed values stay empty until Enter.
  const settle = useCallback(
    () =>
      setOffer((current) =>
        current.offered ? current : { ...current, offered: true },
      ),
    [],
  );
  if (offer.anchor !== answering) {
    // The previous offer leaves on the change of conversation itself, so a
    // slow or empty lookup cannot leave the old counterparty as the recipient.
    const previous = offer.restoring ? undefined : offer.offeredAddress;
    setOffer(movedTo(offer, answering));
    if (previous !== undefined) {
      setTo((current) => withoutOffer(current, previous));
    }
  } else if (threadRecipient !== undefined && !offer.offered) {
    const fillsVacancy = offer.vacated !== undefined;
    // Only an offer that lands is the offer's to withdraw on the next switch.
    const lands = offerLands(to, threadRecipient, fillsVacancy, copies);
    setOffer({
      ...offer,
      offered: true,
      offeredAddress: lands ? threadRecipient : offer.offeredAddress,
      vacated: undefined,
    });
    setTo((current) =>
      withOffer(current, threadRecipient, fillsVacancy, copies),
    );
  }

  return {
    standing: {
      offeredAddress: offer.offeredAddress,
      offered: offer.offered,
    } satisfies OfferSnapshot,
    settle,
    // The offer is per conversation, and a new transport is a new one.
    rearm: () => setOffer((current) => ({ ...current, offered: false })),
    load: (next: OfferSnapshot, restoring: boolean) =>
      setOffer((current) => ({
        ...current,
        ...next,
        restoring,
        vacated: undefined,
      })),
  };
}

export type RecipientOffer = ReturnType<typeof useRecipientOffer>;
