/** @vitest-environment happy-dom */
import { cleanup, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { writeMessage } from "../../design-system/richtext-testing";
import { en } from "../../i18n/en";
import {
  type Activity,
  activity202,
  findThreadChoice,
  installComposeClock,
  jsonResponse,
  pickWhy,
  pressSend,
  render,
  stubRoutes,
  WHY_ASK,
  WHY_LABEL,
} from "../../testing/compose.testkit";
import { pressDraft } from "../../testing/composedraft.testkit";
import { steppedClock } from "../../testing/steppedclock";
import { ComposeWindow } from "./composewindow";

beforeEach(installComposeClock);

beforeEach(installComposeClock);

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  vi.useRealTimers();
});

// What the composer claims a message is, and when it claims nothing.
//
// The rule: a reply to the subject's own message derives reply_to_inbound from
// the anchor, so the composer asks nothing and sends no claim. Everything else
// has to be asked, because there is nothing to derive from.
describe("what the composer says this message is", () => {
  const inbound: Activity = {
    ...activity202,
    thread_key: "<t-why@mail>",
    body: "Can you send the revised quote?",
    direction: "inbound",
  };

  it("asks nothing on a reply, and says why not", async () => {
    stubRoutes({ "GET /activities/act-1": () => jsonResponse(inbound) });
    render(
      <ComposeWindow
        activityId="act-1"
        entityType="contact"
        entityId="p-1"
        open
        onClose={vi.fn()}
      />,
    );

    // A reader who is shown a dropdown here is being asked to restate what
    // the thread in front of them says. The warning bar stays empty.
    await screen.findByText(/Replying to “Re: Q3”/);
    expect(screen.queryByLabelText(en["compose.why"])).toBeNull();
  });

  it("sends a reply with no claim at all", async () => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    const sent = stubRoutes({
      "GET /activities/act-1": () => jsonResponse(inbound),
      "POST /activities/act-1/send-email": () => jsonResponse(activity202, 202),
    });
    render(
      <ComposeWindow
        activityId="act-1"
        entityType="contact"
        entityId="p-1"
        open
        onClose={vi.fn()}
      />,
    );

    await screen.findByText(/Replying to “Re: Q3”/);
    await user.type(screen.getByLabelText("To"), "a@x.com");
    await user.tab();
    await user.type(screen.getByLabelText("Subject"), "Re: quote");
    writeMessage("Body", "Attached.");
    await pressSend(user);

    await waitFor(() =>
      expect(
        sent.find((r) => r.key === "POST /activities/act-1/send-email"),
      ).toBeTruthy(),
    );
    const body = sent.find((r) => r.key === "POST /activities/act-1/send-email")
      ?.body as Record<string, unknown>;
    // Neither key. The engine resolves reply_to_inbound from the anchor, and a
    // claim on top could only agree with it or contradict it. A contradiction
    // is recorded as a claim the evidence does not carry.
    expect(body).not.toHaveProperty("communication_context");
    expect(body).not.toHaveProperty("consent_purpose");
  });

  it("drops a stale answer when the composer moves onto a reply", async () => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    // On a reply the question never renders. So a composer that passed its own
    // state through would look correct, as the state is empty when nothing set
    // it. It stops looking correct once a reader answers on an unanchored
    // message and then opens a reply, one click in the same drawer.
    //
    // The thread is the stronger evidence either way, so the stale pick must
    // not travel. The server would record it as a claim the evidence does not
    // carry.
    const sent = stubRoutes({
      "GET /activities/act-1": () => jsonResponse(inbound),
      "POST /activities/act-1/send-email": () => jsonResponse(activity202, 202),
    });
    // A parent that flips the anchor on demand, so the same mounted composer
    // moves from unanchored to answering. A rep does that by clicking Reply
    // beside a message. Remounting instead would reset the state and prove
    // nothing about a stale answer surviving.
    function Harness() {
      const [anchored, setAnchored] = useState(false);
      return (
        <>
          <button type="button" onClick={() => setAnchored(true)}>
            anchor it
          </button>
          <ComposeWindow
            activityId={anchored ? "act-1" : undefined}
            entityType="contact"
            entityId="p-1"
            open
            onClose={vi.fn()}
          />
        </>
      );
    }
    render(<Harness />);

    await screen.findByRole("combobox", { name: WHY_ASK });
    await pickWhy(user, WHY_LABEL.marketing);

    await user.click(screen.getByRole("button", { name: "anchor it" }));
    await screen.findByText(/Replying to “Re: Q3”/);

    await user.type(screen.getByLabelText("To"), "a@x.com");
    await user.tab();
    await user.type(screen.getByLabelText("Subject"), "Re: quote");
    writeMessage("Body", "Attached.");
    await pressSend(user);

    await waitFor(() =>
      expect(
        sent.find((r) => r.key === "POST /activities/act-1/send-email"),
      ).toBeTruthy(),
    );
    const body = sent.find((r) => r.key === "POST /activities/act-1/send-email")
      ?.body as Record<string, unknown>;
    expect(body).not.toHaveProperty("communication_context");
  });

  it("asks on a first message, and sends what the reader answered", async () => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    const sent = stubRoutes({
      "POST /emails": () => jsonResponse(activity202, 202),
    });
    render(
      <ComposeWindow
        entityType="contact"
        entityId="p-1"
        open
        onClose={vi.fn()}
      />,
    );

    await screen.findByRole("combobox", { name: WHY_ASK });
    await user.type(screen.getByLabelText("To"), "a@x.com");
    await user.tab();
    await user.type(screen.getByLabelText("Subject"), "Hello");
    writeMessage("Body", "First contact.");
    await pickWhy(user, WHY_LABEL.requestedFollowup);
    await pressSend(user);

    await waitFor(() =>
      expect(sent.find((r) => r.key === "POST /emails")).toBeTruthy(),
    );
    const body = sent.find((r) => r.key === "POST /emails")?.body as Record<
      string,
      unknown
    >;
    expect(body.communication_context).toBe("requested_followup");
  });

  it("refuses to send a first message until the reader says why", async () => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    let sent = false;
    stubRoutes({
      "POST /emails": () => {
        sent = true;
        return jsonResponse(activity202, 202);
      },
    });
    render(
      <ComposeWindow
        entityType="contact"
        entityId="p-1"
        open
        onClose={vi.fn()}
      />,
    );

    await user.type(await screen.findByLabelText("To"), "a@x.com");
    await user.tab();
    await user.type(screen.getByLabelText("Subject"), "Hello");
    writeMessage("Body", "First contact.");
    await pressSend(user);

    expect(await screen.findByText(en["compose.missingWhy"])).toBeTruthy();
    expect(sent).toBe(false);
  });
});

// The conversation a reply is answering: the thread menu above the fields, and
// the earlier messages quoted under the words.
describe("the composer's conversation pane", () => {
  const threadMenu = () => {
    const menu = document.querySelector<HTMLElement>(".compose-threadmenu");
    if (!menu) throw new Error("the thread menu is shut");
    return menu;
  };
  const threaded: Activity = {
    ...activity202,
    thread_key: "<t-1@mail>",
    body: "The signed order is attached.",
    direction: "inbound",
  };
  const sibling: Activity = {
    ...threaded,
    id: "act-0",
    subject: "Q3 order",
    body: "Sending the order over today.",
    direction: "outbound",
    occurred_at: "2026-06-28T00:00:00Z",
  };

  it("quotes only the selected message even when other thread rows are newer", async () => {
    const user = steppedClock();
    const newer = {
      ...sibling,
      id: "act-newer",
      body: "Later invoice discussion",
      occurred_at: "2026-07-02T00:00:00Z",
    };
    stubRoutes({
      "GET /activities/act-1": () => jsonResponse(threaded),
      "GET /activities": () =>
        jsonResponse({
          data: [newer, threaded, sibling],
          page: { has_more: false },
        }),
    });
    render(
      <ComposeWindow
        activityId="act-1"
        entityType="company"
        entityId="o-1"
        open
        onClose={vi.fn()}
      />,
    );
    const showOriginal = await screen.findByText(en["compose.selectedShow"]);
    expect(showOriginal.getAttribute("aria-expanded")).toBe("false");
    await user.click(showOriginal);
    expect(
      screen
        .getByText(en["compose.selectedHide"])
        .getAttribute("aria-expanded"),
    ).toBe("true");
    const quote = document.querySelector<HTMLElement>(".compose-earlier");
    if (!quote) throw new Error("reply quote is absent");
    expect(
      within(quote).getByText("The signed order is attached."),
    ).toBeTruthy();
    expect(within(quote).queryByText("Later invoice discussion")).toBeNull();
    expect(
      within(quote).queryByText("Sending the order over today."),
    ).toBeNull();
  });

  it("changes the quote, target line and draft request when another message is selected", async () => {
    const user = steppedClock();
    const second: Activity = {
      ...threaded,
      id: "act-2",
      subject: "Invoice",
      body: "Please confirm the invoice address.",
      occurred_at: "2026-07-02T00:00:00Z",
    };
    const sent = stubRoutes({
      "GET /activities/act-1": () => jsonResponse(threaded),
      "GET /activities/act-2": () => jsonResponse(second),
      "GET /activities": () =>
        jsonResponse({ data: [second, threaded], page: { has_more: false } }),
      "POST /activities/act-2/draft-email": () =>
        jsonResponse({
          subject: "Re: Invoice",
          body: "Invoice draft.",
          ai_generated: true,
        }),
    });
    render(
      <ComposeWindow
        activityId="act-1"
        entityType="company"
        entityId="o-1"
        open
        onClose={vi.fn()}
      />,
    );
    await user.click(
      await screen.findByRole("button", { name: en["compose.selectedShow"] }),
    );
    await screen.findByText("The signed order is attached.");
    await user.click(screen.getByRole("button", { name: /Change$/ }));
    await user.click(
      await within(threadMenu()).findByRole("button", { name: /Invoice/ }),
    );
    await screen.findByText(/Replying to “Invoice”/);
    const quote = document.querySelector<HTMLElement>(".compose-earlier");
    if (!quote) throw new Error("selected quote is absent");
    expect(within(quote).getByText(second.body ?? "")).toBeTruthy();
    expect(within(quote).queryByText(threaded.body ?? "")).toBeNull();
    await pressDraft(user);
    await waitFor(() =>
      expect(
        sent.some((call) => call.key === "POST /activities/act-2/draft-email"),
      ).toBe(true),
    );
    expect(
      sent.some((call) => call.key === "POST /activities/act-1/draft-email"),
    ).toBe(false);
  });

  it("labels a colleague-authored inbound message as our follow-up and names its author", async () => {
    const user = steppedClock();
    const colleague: Activity = {
      ...threaded,
      voice: {
        author: {
          kind: "colleague",
          display_name: "Anna Team",
          is_reader: false,
        },
      },
    };
    stubRoutes({ "GET /activities/act-1": () => jsonResponse(colleague) });
    render(
      <ComposeWindow
        activityId="act-1"
        entityType="company"
        entityId="o-1"
        open
        onClose={vi.fn()}
      />,
    );
    await screen.findByText(/Following up on “Re: Q3”/);
    await user.click(
      screen.getByRole("button", { name: en["compose.selectedShow"] }),
    );
    const quote = document.querySelector<HTMLElement>(".compose-quoted");
    if (!quote) throw new Error("selected quote is absent");
    expect(quote.textContent).toContain("Anna Team");
    expect(quote.textContent).not.toContain("You wrote");
  });

  it("marks the thread it is answering in the menu above the fields", async () => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    stubRoutes({
      "GET /activities/act-1": () => jsonResponse(threaded),
      "GET /activities": () =>
        jsonResponse({ data: [threaded, sibling], page: { has_more: false } }),
    });
    render(
      <ComposeWindow
        activityId="act-1"
        entityType="company"
        entityId="o-1"
        open
        onClose={vi.fn()}
      />,
    );

    // The thread the draft answers is marked in the menu the bar opens.
    await user.click(await screen.findByRole("button", { name: /Change$/ }));
    expect(
      await within(threadMenu()).findByRole("button", { pressed: true }),
    ).toBeTruthy();
    expect(document.querySelector(".docked .compose-threadbar")).not.toBeNull();
  });

  it("draws a message it may not read as a held place, not a gap", async () => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    // A thread can run through an audience this reader is not in. Dropping the
    // row would make the conversation look continuous when it is not. The
    // reply would be written into a silence the writer cannot see.
    const withheld: Activity = {
      ...sibling,
      id: "act-2",
      subject: null,
      body: null,
      content_state: "withheld",
    };
    stubRoutes({
      "GET /activities/act-1": () => jsonResponse(threaded),
      "GET /activities": () =>
        jsonResponse({ data: [threaded, withheld], page: { has_more: false } }),
    });
    render(
      <ComposeWindow
        activityId="act-1"
        entityType="company"
        entityId="o-1"
        open
        onClose={vi.fn()}
      />,
    );

    // The words the draft answers are quoted under it; the withheld one is
    // not, since nobody here may read it.
    await user.click(
      await screen.findByRole("button", { name: en["compose.selectedShow"] }),
    );
    expect(
      await screen.findByText("The signed order is attached."),
    ).toBeTruthy();
    // The menu still holds the withheld message's place in the thread.
    await user.click(screen.getByRole("button", { name: /Change$/ }));
    await waitFor(() =>
      expect(
        threadMenu().querySelectorAll(".compose-threadlist-others > li"),
      ).toHaveLength(1),
    );
  });

  it("anchors nothing until the reader picks a thread", async () => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    // Nothing is chosen on the reader's behalf: the threads are offered and
    // the reader takes one.
    stubRoutes({
      "GET /activities": () =>
        jsonResponse({ data: [threaded, sibling], page: { has_more: false } }),
      // Choosing a thread reads its newest message, the way a Reply on the
      // History tab does.
      "GET /activities/act-1": () => jsonResponse(threaded),
    });
    render(
      <ComposeWindow
        entityType="company"
        entityId="o-1"
        open
        onClose={vi.fn()}
      />,
    );

    expect(await screen.findByText("New thread")).toBeTruthy();
    const choice = await findThreadChoice(user, /Re: Q3/);
    expect(choice.getAttribute("aria-pressed")).toBe("false");
    expect(screen.queryByRole("button", { name: "New email" })).toBeNull();

    // Taking one marks it as the thread the draft answers, with a way back.
    await user.click(choice);
    await user.click(await screen.findByRole("button", { name: /Change$/ }));
    const menu = within(threadMenu());
    await waitFor(() =>
      expect(
        menu
          .getByRole("button", { name: /Re: Q3/ })
          .getAttribute("aria-pressed"),
      ).toBe("true"),
    );
    expect(menu.getByRole("button", { name: "New email" })).toBeTruthy();
  });

  it("draws no thread for a reply to a note", async () => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    // A timeline row offers Write email on a note as readily as Reply on a
    // mail. A note offered as a thread would claim to be an exchange.
    const note: Activity = { ...threaded, kind: "note" };
    const sent = stubRoutes({
      "GET /activities/act-1": () => jsonResponse(note),
    });
    render(
      <ComposeWindow
        activityId="act-1"
        entityType="company"
        entityId="o-1"
        open
        onClose={vi.fn()}
      />,
    );

    // The composer has read the anchor and the record's threads. So the
    // menu's empty list is a decision, not one that had not arrived yet.
    await waitFor(() =>
      expect(
        sent.filter((call) => call.key === "GET /activities/act-1"),
      ).not.toHaveLength(0),
    );
    await screen.findByText(/^About: /);
    await user.click(screen.getByRole("button", { name: /Change$/ }));
    expect(threadMenu().querySelectorAll(".compose-threadrow")).toHaveLength(0);
  });

  it("shows a mail with no thread as the one message it is", async () => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    // Capture assigns a thread key only where a provider reported a
    // conversation. A mail without one is a conversation of one message.
    // Asking the server for every activity that has no thread is the wrong
    // question.
    const loose: Activity = { ...threaded, thread_key: null };
    const sent = stubRoutes({
      "GET /activities/act-1": () => jsonResponse(loose),
    });
    render(
      <ComposeWindow
        activityId="act-1"
        entityType="company"
        entityId="o-1"
        open
        onClose={vi.fn()}
      />,
    );

    await user.click(
      await screen.findByRole("button", { name: en["compose.selectedShow"] }),
    );
    await waitFor(() =>
      expect(document.querySelector(".compose-earlier")?.textContent).toContain(
        "The signed order is attached.",
      ),
    );
    expect(
      sent.filter(
        (call) =>
          call.key === "GET /activities" && call.query.has("thread_key"),
      ),
    ).toHaveLength(0);
  });

  it("searches a long record's threads and reads older ones a page at a time", async () => {
    const user = steppedClock();
    const older: Activity = {
      ...sibling,
      id: "act-9",
      subject: "Invoice 1040",
    };
    const lastYear: Activity = {
      ...sibling,
      id: "act-8",
      subject: "Q2 renewal",
      thread_key: "<t-renewal@mail>",
    };
    // The first read has more behind it; the next is the record's last page.
    let reads = 0;
    const sent = stubRoutes({
      "GET /activities": () => {
        reads += 1;
        return jsonResponse(
          reads === 1
            ? { data: [threaded], page: { has_more: true, next_cursor: "c-2" } }
            : { data: [lastYear], page: { has_more: false } },
        );
      },
    });
    render(
      <ComposeWindow
        entityType="company"
        entityId="o-1"
        open
        onClose={vi.fn()}
      />,
    );
    await user.click(
      await screen.findByRole("button", { name: /Continue a thread$/ }),
    );

    // Older mail is a page away, read on asking.
    await user.click(
      await within(threadMenu()).findByRole("button", { name: "Show more" }),
    );
    await waitFor(() =>
      expect(
        sent.some(
          (call) =>
            call.key === "GET /activities" &&
            call.query.get("cursor") === "c-2",
        ),
      ).toBe(true),
    );
    expect(
      await within(threadMenu()).findByRole("button", { name: /Q2 renewal/ }),
    ).toBeTruthy();
    expect(
      within(threadMenu()).queryByRole("button", { name: "Show more" }),
    ).toBeNull();

    // Words typed are asked of the server, not filtered from one page.
    const searched = stubRoutes({
      "GET /activities": () =>
        jsonResponse({ data: [older], page: { has_more: false } }),
    });
    await user.type(within(threadMenu()).getByRole("searchbox"), "invoice");
    expect(
      await within(threadMenu()).findByRole("button", { name: /Invoice 1040/ }),
    ).toBeTruthy();
    expect(
      searched.some(
        (call) =>
          call.key === "GET /activities" && call.query.get("q") === "invoice",
      ),
    ).toBe(true);
  });
});

it.each([false, true])(
  "uses the initial reason and lets the sender change it: %s",
  async (change) => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    const sent = stubRoutes({
      "POST /emails": () => jsonResponse(activity202, 202),
      "GET /deals/d-1": () =>
        jsonResponse({ id: "d-1", name: "Open negotiation", status: "open" }),
    });
    render(
      <ComposeWindow
        entityType="contact"
        entityId="p-1"
        initialDealId="d-1"
        initialReason="active_deal_followup"
        open
        onClose={vi.fn()}
      />,
    );
    const reason = await screen.findByRole("combobox", { name: WHY_ASK });
    expect(reason.textContent).toContain(en["compose.why.openDeal"]);
    await user.type(screen.getByLabelText("To"), "a@x.com");
    await user.tab();
    await user.type(screen.getByLabelText("Subject"), "Meeting proposal");
    writeMessage("Body", "Please choose a time.");
    if (change) await pickWhy(user, WHY_LABEL.requestedFollowup);
    await pressSend(user);
    await waitFor(() =>
      expect(sent.find((r) => r.key === "POST /emails")).toBeTruthy(),
    );
    expect(sent.find((r) => r.key === "POST /emails")?.body).toMatchObject({
      links: expect.arrayContaining([
        { entity_type: "deal", entity_id: "d-1" },
        { entity_type: "contact", entity_id: "p-1" },
      ]),
      communication_context: change
        ? "requested_followup"
        : "active_deal_followup",
    });
  },
);
