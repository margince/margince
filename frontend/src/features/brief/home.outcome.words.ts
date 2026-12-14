// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { MessageKey } from "../../i18n/en";
import type { LoggedKind } from "./home.outcomelog";

/** The words of one outcome, on its button and in the day's list. */
export const OUTCOME_WORD: Readonly<Record<LoggedKind, MessageKey>> = {
  no_answer: "home.outcome.noAnswer",
  voicemail: "home.outcome.voicemail",
  call_back_later: "home.outcome.callBack",
  wrong_contact: "home.outcome.wrongContact",
  meeting_booked: "home.outcome.meetingBooked",
  follow_up_set: "home.outcome.followUp",
  not_interested: "home.outcome.notInterested",
  sent: "home.outcome.sent",
};
