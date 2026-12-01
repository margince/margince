// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */

// Whether the drawer offers to answer the message it is showing, and what such
// a reply would be filed under.
//
// Reply follows the server's `can_reply` and nothing else.
// Forward follows the server's `can_forward` and nothing else.

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";

import type { components } from "../../api/schema";
import { LocaleProvider } from "../../i18n";
import { en as englishCopy } from "../../i18n/en";
import { EmailDrawerActions, replyAnchor } from "./emailreply";

type EmailPresentation = components["schemas"]["EmailPresentation"];
type ActivityLink = components["schemas"]["ActivityLink"];

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const ACTIVITY = "01a05500-0000-7000-8000-0000000000a1";
const ANA = "01a05500-0000-7000-8000-0000000000c1";
const BRANDT = "01a05500-0000-7000-8000-0000000000o1";
const DEAL = "01a05500-0000-7000-8000-0000000000d1";

/**
 * One presentation, typed as the generated contract shape rather than a
 * literal: a fixture that drifts from what the server sends fails the build
 * instead of proving the component handles a message nobody will ever receive.
 */
function presentation(over: Partial<EmailPresentation>): EmailPresentation {
  return {
    id: ACTIVITY,
    lifecycle: "delivered",
    occurred_at: "2026-09-01T09:15:00Z",
    occurred_precision: "instant",
    summary: {
      activity_id: ACTIVITY,
      occurred_at: "2026-09-01T09:15:00Z",
      occurred_precision: "instant",
      version: 3,
      subject: "Angebot Q4",
      preview: "Können wir Dienstag kurz sprechen?",
      display_status: "team",
      move: "needs_reply",
      attachment_count: 0,
    },
    body: "Können wir Dienstag kurz sprechen?",
    thread_key: "t1",
    from: [],
    to: [],
    cc: [],
    bcc: [],
    bcc_withheld: false,
    attachments: [],
    links: [{ entity_type: "contact", entity_id: ANA }],
    thread: { members: [], next_cursor: null },
    access: {
      content_state: "available",
      display_status: "team",
      audience: "workspace",
      can_change: false,
      change_mode: "none",
    },
    can_reply: true,
    can_forward: true,
    can_relink: false,
    version: 3,
    ...over,
  };
}

/**
 * Draw the action with `fetch` stubbed to reject, so a request this component
 * should not make fails loudly rather than hanging: the verb is decided from
 * the presentation the drawer already read, and a read of its own here would
 * be a second answer to a question the server has already given.
 */
function draw(node: ReactNode) {
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL) => {
      throw new Error(`unexpected request: ${String(input)}`);
    }),
  );
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return render(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">{node}</LocaleProvider>
    </QueryClientProvider>,
  );
}

/**
 * The verb, or null when the drawer offers none.
 *
 * By ROLE and label rather than by test id: what a reader can press is what
 * these cases are about, and a query that found a hidden node or a plain span
 * would pass on a verb nobody can reach.
 */
function reply() {
  return screen.queryByRole("button", { name: "Reply" });
}

function actions(over: Partial<EmailPresentation>) {
  return (
    <EmailDrawerActions
      presentation={presentation(over)}
      onReply={vi.fn()}
      onForward={vi.fn()}
      onRelink={vi.fn()}
    />
  );
}

describe("answering the message the drawer is showing", () => {
  it("offers the verb for a message this reader may answer", () => {
    draw(actions({}));

    expect(reply()).not.toBeNull();
  });

  it("offers nothing for a message the server says cannot be answered", () => {
    // What a withheld presentation carries. Offering to answer a message in
    // the same header that refuses to show it claims access to words this
    // reader was just told are not theirs.
    draw(
      actions({
        can_reply: false,
        can_forward: false,
        access: {
          content_state: "withheld",
          display_status: "withheld",
          can_change: false,
          change_mode: "none",
        },
      }),
    );

    expect(reply()).toBeNull();
    expect(screen.queryByRole("button", { name: "Forward" })).toBeNull();
  });

  it("offers nothing for a message filed against no record", () => {
    // The composer files a send under the record it was anchored to. A reply
    // anchored to nothing is a message the product sends and can then show on
    // no timeline, so the verb is withheld rather than the send being made.
    draw(actions({ links: [] }));

    expect(reply()).toBeNull();
    expect(screen.queryByRole("button", { name: "Forward" })).toBeNull();
  });

  it("offers Forward on can_forward where Reply is not, and files elsewhere only on can_relink", () => {
    const onRelink = vi.fn();
    draw(
      <EmailDrawerActions
        presentation={presentation({
          can_reply: false,
          can_forward: true,
          can_relink: true,
        })}
        onReply={vi.fn()}
        onForward={vi.fn()}
        onRelink={onRelink}
      />,
    );

    expect(reply()).toBeNull();
    expect(screen.getByRole("button", { name: "Forward" })).toBeTruthy();
    fireEvent.click(
      screen.getByRole("button", { name: englishCopy["record.moreActions"] }),
    );
    fireEvent.click(
      screen.getByRole("button", { name: englishCopy["email.fileUnder"] }),
    );
    expect(onRelink).toHaveBeenCalledTimes(1);
  });

  it("offers Reply on can_reply where Forward is not", () => {
    draw(actions({ can_reply: true, can_forward: false }));

    expect(reply()).not.toBeNull();
    expect(screen.queryByRole("button", { name: "Forward" })).toBeNull();
  });

  it("offers neither verb to a seat that may not write", () => {
    draw(actions({ can_reply: false, can_forward: false }));

    expect(reply()).toBeNull();
    expect(screen.queryByRole("button", { name: "Forward" })).toBeNull();
  });

  it("keeps More for a seat that may not write but may file the message elsewhere", () => {
    draw(actions({ can_reply: false, can_forward: false, can_relink: true }));

    expect(
      screen.getByRole("button", { name: englishCopy["record.moreActions"] }),
    ).toBeTruthy();
    expect(reply()).toBeNull();
    expect(screen.queryByRole("button", { name: "Forward" })).toBeNull();
  });

  it("leads an invitation with its answers and keeps Reply quiet beside them", () => {
    const base = presentation({});
    draw(
      actions({
        summary: {
          ...base.summary,
          calendar_invitation: { response: "needs_action" },
        },
      }),
    );

    expect(reply()?.className).not.toContain("btn-primary");
    expect(screen.getByRole("button", { name: "Accept" })).toBeTruthy();
    expect(screen.getByRole("button", { name: "Forward" })).toBeTruthy();
  });

  it("hides More when the message may not be moved", () => {
    draw(actions({ can_relink: false }));

    expect(
      screen.queryByRole("button", { name: englishCopy["record.moreActions"] }),
    ).toBeNull();
  });
});

describe("what a reply from the drawer is filed under", () => {
  // The drawer is opened from surfaces that are not a record page — a search
  // hit, the worklist, a brief's citation — so the anchor comes from the
  // message's own filing rather than from where it was opened.
  const contact: ActivityLink = { entity_type: "contact", entity_id: ANA };
  const company: ActivityLink = {
    entity_type: "company",
    entity_id: BRANDT,
  };
  const deal: ActivityLink = { entity_type: "deal", entity_id: DEAL };

  it("prefers the contact, whose timeline reads as the conversation", () => {
    // Order in the list must not decide it: the server sends links in its own
    // order, and a precedence that came out of that would move with it.
    expect(replyAnchor([company, deal, contact])).toEqual(contact);
  });

  it("takes the work it is about when no contact is named", () => {
    expect(replyAnchor([company, deal])).toEqual(deal);
  });

  it("takes the account last, being the broadest thing it could be", () => {
    expect(replyAnchor([company])).toEqual(company);
  });

  it("answers nothing for a message filed against nothing", () => {
    expect(replyAnchor([])).toBeNull();
  });
});
