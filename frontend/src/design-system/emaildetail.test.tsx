// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */

// What the email drawer shows about a message beyond its words: the files that
// came with it, who it was with, what it is filed against, and the verb that
// answers it.
//
// Each of these is something the server had been sending all along and the
// drawer drew none of: a rep could see that a contract was mentioned and had
// no way to open it, could read a name and had no way to reach the contact,
// and could read a message and had no way to reply to it without going back
// for the row they opened it from. These are the claims that replaced that.

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { type ReactNode, useState } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { LocaleProvider } from "../i18n";
import { en as englishCopy } from "../i18n/en";
import { ACTIVITY, presentation } from "../testing/emailpresentation.fixtures";
import { Button } from "./atoms";
import { EmailDetail } from "./emaildetail";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

function stubRead(body: unknown) {
  vi.stubGlobal(
    "fetch",
    vi.fn(
      async () =>
        new Response(JSON.stringify(body), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        }),
    ),
  );
}

// The envelope (From, To, Sent, Bcc) opens from the "to …" line under the
// sender, as a mail client's does.
async function openEnvelope() {
  fireEvent.click(
    await screen.findByRole("button", { name: /^(to |Details)/ }),
  );
}

function draw(node: ReactNode) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return render(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">{node}</LocaleProvider>
    </QueryClientProvider>,
  );
}

function open() {
  return (
    <EmailDetail
      activityId={ACTIVITY}
      onClose={() => {}}
      formatWhen={(iso) => iso}
    />
  );
}

const ANA = "01a05500-0000-7000-8000-0000000000c1";
const BRANDT = "01a05500-0000-7000-8000-0000000000o1";

describe("the email drawer's attachments", () => {
  it("names each file and downloads it from the attachment endpoint", async () => {
    stubRead(presentation());
    draw(open());

    await waitFor(() => expect(screen.getByText("contract.pdf")).toBeTruthy());
    expect(screen.getByText("2 attachments")).toBeTruthy();

    // The NAME is the download — the pattern the contact and account file
    // lists already use, rather than a second action word at the end of a row.
    const link = screen.getByText("contract.pdf").closest("a");
    expect(link).not.toBeNull();
    expect(link?.getAttribute("href")).toBe(
      "/v1/attachments/01a05500-0000-7000-8000-0000000000f1",
    );
    expect(link?.getAttribute("download")).toBe("contract.pdf");

    // formatBytes' own scale: decimal units, so 248000 bytes is 248 kB. The
    // second file's size was never recorded and is absent rather than drawn as
    // zero bytes, which would be a claim about the file.
    expect(screen.getByText("248 kB")).toBeTruthy();
    expect(screen.queryByText(/0 byte/)).toBeNull();
  });

  it("names a private message's withheld file without a download", async () => {
    stubRead(
      presentation({
        attachments: [
          {
            id: "01a05500-0000-7000-8000-0000000000f3",
            filename: "payslip.pdf",
            byte_size: 120000,
            content_type: "application/pdf",
            bytes_withheld: true,
          },
        ],
      }),
    );
    draw(open());

    await waitFor(() => expect(screen.getByText("payslip.pdf")).toBeTruthy());
    expect(screen.getByText("payslip.pdf").closest("a")).toBeNull();
    expect(
      screen.getByText(englishCopy["email.detail.attachmentWithheld"]),
    ).toBeTruthy();
    expect(screen.getByText("120 kB")).toBeTruthy();
  });

  it("says a file waits for a copy addressed to a colleague", async () => {
    stubRead(
      presentation({
        attachments: [
          {
            id: "01a05500-0000-7000-8000-0000000000f4",
            filename: "offer.pdf",
            byte_size: 120000,
            content_type: "application/pdf",
            bytes_withheld: true,
            withheld_reason: "not_addressed",
          },
        ],
      }),
    );
    draw(open());

    await waitFor(() => expect(screen.getByText("offer.pdf")).toBeTruthy());
    expect(screen.getByText("offer.pdf").closest("a")).toBeNull();
    expect(
      screen.getByText(englishCopy["email.detail.attachmentNotAddressed"]),
    ).toBeTruthy();
    expect(
      screen.queryByText(englishCopy["email.detail.attachmentWithheld"]),
    ).toBeNull();
  });

  it("draws no region for a message that carried nothing", async () => {
    stubRead(
      presentation({
        attachments: [],
        summary: {
          ...presentation().summary,
          attachment_count: 0,
        },
      }),
    );
    draw(open());

    await waitFor(() =>
      expect(screen.getByText("Attached, as agreed.")).toBeTruthy(),
    );
    // A heading over nothing says the message had files and they are missing,
    // which is a different claim from having had none.
    expect(screen.queryByText(/attachment/i)).toBeNull();
  });

  // The count is content. A reader outside the audience is told neither what
  // the files are nor that any arrived — knowing a contract was exchanged is
  // knowing something about the message.
  it("tells a reader outside the audience nothing about the files", async () => {
    // A HOSTILE fixture: withheld access alongside a full file list, which the
    // server does not send. That is the point — the drawer's own check is what
    // must refuse it, and a fixture that arrived already stripped would pass
    // with no check at all.
    stubRead(
      presentation({
        access: {
          ...presentation().access,
          content_state: "withheld",
          display_status: "withheld",
        },
      }),
    );
    draw(open());

    // Waits for the READ to land, not for the Modal: the dialog renders before
    // the fetch resolves, so a wait on it asserts against a loading state and
    // would pass however badly the loaded one behaved.
    await waitFor(() =>
      expect(
        screen.getByText(englishCopy["email.withheldSubject"]),
      ).toBeTruthy(),
    );
    // Asked of document.body, NOT of render()'s container: Modal renders into
    // a PORTAL, so the container is empty and every assertion made against it
    // passes whatever the drawer draws. That mistake hid this very mutation.
    expect(document.body.textContent).not.toContain("contract.pdf");
    expect(document.body.textContent).not.toContain("annex.pdf");
    expect(document.body.querySelector(".emaildetail__files")).toBeNull();
    // Fails loudly if the fixture ever stops carrying files: this test's whole
    // claim is that a PRESENT list is refused, and a fixture that quietly lost
    // its attachments would assert nothing.
    if (presentation().attachments.length === 0) {
      throw new Error(
        "the hostile fixture carries no files; the claim is vacuous",
      );
    }
  });
});

// Who a message was with, as contacts a reader can go and look at.
//
// The header printed names as text, so a rep who wanted the contact behind an
// address had to close the message, remember the name and search for it. The
// address is already resolved on the server — `contact_id` is set only for a
// contact this caller may see — and the header simply threw that away.
describe("the drawer's participants", () => {
  it("links a party the server resolved to a contact", async () => {
    stubRead(
      presentation({
        from: [
          {
            address: "ana@brandt.example",
            display_name: "Ana Sommer",
            contact_id: ANA,
          },
        ],
      }),
    );
    draw(open());
    await openEnvelope();

    const contact = await screen.findByRole("link", { name: "Ana Sommer" });
    expect(contact.getAttribute("href")).toBe(
      `/r/contacts/${ANA}#/contacts/${ANA}`,
    );
    // BESIDE the message, not over it: the reader is part-way through a mail
    // in a drawer over the record they were working on, and following the
    // contact in this tab would close both to reach a page they could have
    // opened from behind it.
    expect(contact.getAttribute("target")).toBe("_blank");
    expect(contact.getAttribute("rel")).toBe("noopener noreferrer");
  });

  it("keeps an unresolved address as text rather than a dead link", async () => {
    // An address the server could not put a contact to. A link here would go
    // to a record that does not exist, or to one this reader may not see —
    // which is the same page either way, and neither is the contact.
    stubRead(
      presentation({
        from: [{ address: "stranger@elsewhere.example", display_name: null }],
      }),
    );
    draw(open());

    const party = await screen.findByText(/stranger@elsewhere.example/);
    expect(party.closest("a")).toBeNull();
  });
});

/**
 * A host of the shape the real one has: a render prop returns an ELEMENT, and
 * the component inside it decides whether to draw anything.
 *
 * This is the whole point of the case below. `OpenEmailDrawer` returns
 * `<EmailRecordLinks …/>`, which is a truthy object whatever that component
 * goes on to render — so a drawer that decided by testing the returned node
 * drew its label over every message filed against nothing, and a test that
 * handed back a literal `null` reported it green.
 */
function NamesNothing() {
  return null;
}

// What the message is filed against, named by the host and labelled here.
describe("the drawer's filing line", () => {
  it("labels the records the host could name", async () => {
    stubRead(
      presentation({
        links: [{ entity_type: "company", entity_id: BRANDT }],
      }),
    );
    draw(
      <EmailDetail
        activityId={ACTIVITY}
        onClose={() => {}}
        formatWhen={(iso) => iso}
        renderRecords={() => <span>Brandt Automotive</span>}
      />,
    );

    await waitFor(() => expect(screen.getByText("Filed under")).toBeTruthy());
    expect(screen.getByText("Brandt Automotive")).toBeTruthy();
  });

  it("draws no label for a message filed against nothing", async () => {
    // A label over an empty value says the message is filed somewhere and the
    // drawer has lost track of where, which is a different claim from a
    // message filed against nothing.
    //
    // The host here returns an element, as the real one does. Swap the
    // drawer's check back to testing that node and this case fails while
    // everything else stays green — which is what makes it worth having.
    stubRead(presentation({ links: [] }));
    draw(
      <EmailDetail
        activityId={ACTIVITY}
        onClose={() => {}}
        formatWhen={(iso) => iso}
        renderRecords={() => <NamesNothing />}
      />,
    );

    await waitFor(() =>
      expect(screen.getByText("Attached, as agreed.")).toBeTruthy(),
    );
    expect(screen.queryByText("Filed under")).toBeNull();
  });
});

// Message actions must use the message whose words surround them.
describe("the drawer's actions", () => {
  it("draws the host's verbs under the message", async () => {
    stubRead(presentation());
    draw(
      <EmailDetail
        activityId={ACTIVITY}
        onClose={() => {}}
        formatWhen={(iso) => iso}
        renderActions={() => <Button>Reply</Button>}
      />,
    );

    const verb = await screen.findByRole("button", { name: "Reply" });
    expect(verb.closest("article")?.textContent).toContain(
      "Attached, as agreed.",
    );
  });

  it("asks for no verb before the message has arrived", () => {
    // The host decides from the presentation — `can_reply` is the server's
    // answer — so there is nothing to ask until the read lands.
    stubRead(presentation());
    const renderActions = vi.fn(() => null);
    draw(
      <EmailDetail
        activityId={ACTIVITY}
        onClose={() => {}}
        formatWhen={(iso) => iso}
        renderActions={renderActions}
      />,
    );

    expect(renderActions).not.toHaveBeenCalled();
  });
});

// A REOPEN MUST NOT PAINT THE LAST OPEN'S ANSWER.
//
// The drawer stays mounted so it can animate out, so its query keeps an
// observer and `gcTime: 0` — which evicts only once a query has none — never
// fires. Without a key of its own per open, the second open renders the first
// one's presentation while its own request is still out: an authorization
// result somebody may have narrowed in between, which is somebody's mail shown
// to a reader who may no longer read it.
//
// The second answer is HELD open on purpose. That is the whole window the
// defect lived in, and a test that let the 403 land first would assert against
// a drawer that had already been corrected by it.
function Reopenable({ startsOpen = true }: Readonly<{ startsOpen?: boolean }>) {
  const [open, setOpen] = useState(startsOpen);
  return (
    <>
      <button type="button" onClick={() => setOpen((was) => !was)}>
        toggle
      </button>
      <EmailDetail
        activityId={ACTIVITY}
        open={open}
        onClose={() => setOpen(false)}
        formatWhen={(iso) => iso}
      />
    </>
  );
}

describe("reopening the drawer after access was withdrawn", () => {
  it("shows nothing of the message it showed last, until the new read answers", async () => {
    let release: (answer: Response) => void = () => undefined;
    const held = new Promise<Response>((resolve) => {
      release = resolve;
    });
    const answers: Promise<Response>[] = [
      Promise.resolve(
        new Response(JSON.stringify(presentation()), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        }),
      ),
      held,
    ];
    vi.stubGlobal(
      "fetch",
      vi.fn(
        () => answers.shift() ?? Promise.reject(new Error("one read per open")),
      ),
    );

    draw(<Reopenable />);
    await waitFor(() =>
      expect(screen.getByText("The signed contract")).toBeTruthy(),
    );

    // Closed, then open again. `EmailDetail` itself never unmounts — only the
    // dialog inside it does — so the observer, and the answer under it, would
    // still be there for the second open to draw.
    const toggle = screen.getByRole("button", { name: "toggle" });
    fireEvent.click(toggle);
    fireEvent.click(toggle);
    await waitFor(() =>
      expect(screen.queryByText("The signed contract")).toBeNull(),
    );
    expect(screen.getByText(englishCopy["email.detail.loading"])).toBeTruthy();

    // And when the answer is a refusal, it stays off the screen.
    release(
      new Response(JSON.stringify({ title: "forbidden" }), {
        status: 403,
        headers: { "Content-Type": "application/json" },
      }),
    );
    await waitFor(() =>
      expect(screen.getByText(englishCopy["state.failed"])).toBeTruthy(),
    );
    expect(screen.queryByText("The signed contract")).toBeNull();
  });
});

// The first read answers, and every later one is held open.
function answerOnce() {
  let answered = 0;
  const read = vi.fn(() => {
    answered += 1;
    return answered === 1
      ? Promise.resolve(
          new Response(JSON.stringify(presentation()), {
            status: 200,
            headers: { "Content-Type": "application/json" },
          }),
        )
      : new Promise<Response>(() => undefined);
  });
  vi.stubGlobal("fetch", read);
  return read;
}

describe("two drawers on one page for the same message", () => {
  it("asks for itself rather than painting what the other one read", async () => {
    const read = answerOnce();
    draw(
      <>
        <Reopenable />
        <Reopenable startsOpen={false} />
      </>,
    );
    expect(await screen.findByText("The signed contract")).toBeTruthy();
    for (const toggle of screen.getAllByText("toggle")) {
      fireEvent.click(toggle);
    }
    expect(screen.queryByText("The signed contract")).toBeNull();
    expect(screen.getByText(englishCopy["email.detail.loading"])).toBeTruthy();
    expect(read).toHaveBeenCalledTimes(2);
  });

  it("reads once per mount and never paints the answer an earlier mount had", async () => {
    const read = answerOnce();
    const page = (shown: boolean) => (
      <>
        <EmailDetail
          activityId={ACTIVITY}
          open={false}
          onClose={() => {}}
          formatWhen={(iso) => iso}
        />
        {shown && open()}
      </>
    );
    const client = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    });
    const tree = (shown: boolean) => (
      <QueryClientProvider client={client}>
        <LocaleProvider initial="en">{page(shown)}</LocaleProvider>
      </QueryClientProvider>
    );
    const { rerender } = render(tree(true));
    expect(await screen.findByText("The signed contract")).toBeTruthy();
    expect(read).toHaveBeenCalledTimes(1);

    rerender(tree(false));
    const unheld = () =>
      client
        .getQueryCache()
        .getAll()
        .filter((query) => query.getObserversCount() === 0);
    await waitFor(() => expect(unheld()).toEqual([]));
    rerender(tree(true));
    expect(screen.queryByText("The signed contract")).toBeNull();
    expect(screen.getByText(englishCopy["email.detail.loading"])).toBeTruthy();
    expect(read).toHaveBeenCalledTimes(2);
  });
});

// A mail whose text the server could not decode still has a body: the From and
// To lines. The drawer says the rest is missing, so the mail does not read as
// complete.
describe("a mail whose text could not be read", () => {
  it("says so above the body", async () => {
    stubRead(
      presentation({
        body: "From: dana@acme.test\nTo: me@ours.test",
        body_completeness: "unreadable",
      }),
    );
    draw(open());

    expect(
      await screen.findByText(englishCopy["email.thread.textUnreadable"]),
    ).toBeTruthy();
    expect(
      screen.getByText(englishCopy["email.thread.textUnreadableHint"]),
    ).toBeTruthy();
  });

  it("says when only part of the text was read", async () => {
    stubRead(presentation({ body_completeness: "partial" }));
    draw(open());

    expect(
      await screen.findByText(englishCopy["email.thread.textPartial"]),
    ).toBeTruthy();
    expect(screen.getByText("Attached, as agreed.")).toBeTruthy();
  });

  it("says when the text is a forwarded original's", async () => {
    stubRead(presentation({ body_completeness: "forwarded" }));
    draw(open());

    expect(
      await screen.findByText(englishCopy["email.thread.textForwarded"]),
    ).toBeTruthy();
  });

  it("explains what unverified text prevents and how to follow up", async () => {
    stubRead(
      presentation({
        body: "From: dana@acme.test\nTo: me@ours.test",
        body_completeness: "unassessed",
      }),
    );
    draw(open());

    expect(
      await screen.findByText(englishCopy["email.thread.textUnassessed"]),
    ).toBeTruthy();
    expect(
      screen.getByText(englishCopy["email.thread.textUnassessedHint"]),
    ).toBeTruthy();
    expect(
      screen.queryByText(englishCopy["email.thread.textUnreadableHint"]),
    ).toBeNull();
  });

  // A mail whose original is gone will never be checked, so its notice says so
  // and promises no check.
  it("says a mail with no original left can no longer be checked", async () => {
    stubRead(
      presentation({
        body: "From: dana@acme.test\nTo: me@ours.test",
        body_completeness: "unverifiable",
      }),
    );
    draw(open());

    expect(
      await screen.findByText(englishCopy["email.thread.textUnverifiable"]),
    ).toBeTruthy();
    expect(screen.getByText(/Its stored original is gone/)).toBeTruthy();
    expect(
      screen.queryByText(englishCopy["email.thread.textUnassessed"]),
    ).toBeNull();
  });

  // A hostile fixture: the server sends no completeness on a withheld mail,
  // so the drawer's own check is what must refuse it.
  it("says nothing of a withheld mail's text", async () => {
    stubRead(
      presentation({
        body_completeness: "unassessed",
        access: {
          ...presentation().access,
          content_state: "withheld",
          display_status: "withheld",
        },
      }),
    );
    draw(open());

    await waitFor(() =>
      expect(
        screen.getByText(englishCopy["email.withheldSubject"]),
      ).toBeTruthy(),
    );
    expect(
      screen.queryByText(englishCopy["email.thread.textUnassessed"]),
    ).toBeNull();
  });

  it("says nothing for a mail that was read", async () => {
    stubRead(presentation({ body_completeness: "complete" }));
    draw(open());

    await screen.findByText("Attached, as agreed.");
    expect(screen.queryByText(/could not be read/)).toBeNull();
  });
});

describe("a mail the installation's relay sent for a rep", () => {
  const REP = "01a05500-0000-7000-8000-0000000000u1";
  const COLLEAGUE = "01a05500-0000-7000-8000-0000000000u2";
  // As the read answers it: the rep is the activity's participant, the relay
  // is what sent it.
  const relayed = (fromAddress: string | null) =>
    presentation({
      from: [
        { address: "anna@kps.test", display_name: "Anna Weber", user_id: REP },
      ],
      to: [{ address: "lena@kps.test", display_name: "Lena Hoffmann" }],
      controller_send: { from_address: fromAddress },
    });

  function openAs(viewer: string) {
    return (
      <EmailDetail
        activityId={ACTIVITY}
        onClose={() => {}}
        formatWhen={(iso) => iso}
        viewerUserId={viewer}
      />
    );
  }

  it("says Margince sent it for the reader, from the relay's address", async () => {
    stubRead(relayed("privacy@kps.test"));
    draw(openAs(REP));

    expect(
      await screen.findByText(englishCopy["trust.relayForYou"]),
    ).toBeTruthy();
    expect(screen.getByText("From privacy@kps.test")).toBeTruthy();
    await openEnvelope();
    const from = screen.getByText("From", {
      selector: ".emaildetail__partyLabel",
    });
    expect(from.parentElement?.textContent).toBe("Fromprivacy@kps.test");
    expect(screen.queryByText("Anna Weber")).toBeNull();
    expect(screen.queryByText("anna@kps.test")).toBeNull();
  });

  it("tells a colleague it was sent for a colleague", async () => {
    stubRead(relayed("privacy@kps.test"));
    draw(openAs(COLLEAGUE));

    expect(
      await screen.findByText(englishCopy["trust.relayForColleague"]),
    ).toBeTruthy();
    expect(screen.queryByText(englishCopy["trust.relayForYou"])).toBeNull();
  });

  it("names no sender address the relay did not record, and still not the rep", async () => {
    stubRead(relayed(null));
    draw(openAs(REP));

    expect(
      await screen.findByText(englishCopy["trust.relayForYou"]),
    ).toBeTruthy();
    expect(screen.queryByText(/^From /)).toBeNull();
    await openEnvelope();
    expect(
      screen.queryByText("From", { selector: ".emaildetail__partyLabel" }),
    ).toBeNull();
    expect(screen.queryByText("Anna Weber")).toBeNull();
  });

  it("leaves a mail the rep sent from their own mailbox as it was", async () => {
    stubRead(
      presentation({
        from: [
          {
            address: "anna@kps.test",
            display_name: "Anna Weber",
            user_id: REP,
          },
        ],
      }),
    );
    draw(openAs(REP));

    expect(await screen.findAllByText("Anna Weber")).not.toHaveLength(0);
    expect(screen.queryByText(/Sent by Margince/)).toBeNull();
  });
});
