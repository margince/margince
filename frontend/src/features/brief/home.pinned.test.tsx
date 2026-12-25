/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  act,
  cleanup,
  fireEvent,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import { en } from "../../i18n/en";
import type { HomeDealRow } from "../../lib/homedeals";
import { homeDealsKey } from "../../lib/homedeals";
import { jsonResponse, render, stubApi } from "../../testing/brief.testkit";
import { dealRow, homeDeals } from "../../testing/home.fixtures";
import { BriefScreen } from "./brief";

vi.mock("./brief.deferred", async (importOriginal) => ({
  ...(await importOriginal<typeof import("./brief.deferred")>()),
  warmWhenIdle: () => {},
}));

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  window.localStorage.clear();
  window.sessionStorage.clear();
  window.location.hash = "";
});

const callRow = (
  id: string,
  rank: number,
  over: Partial<HomeDealRow> = {},
): HomeDealRow =>
  dealRow(id, "act_now", {
    rank,
    action: { kind: "call", label: { verb: "Call", object: `Mira ${id}` } },
    contact: {
      id: `contact-${id}`,
      name: `Mira ${id}`,
      phone: "+49 151 5550 0198",
      has_phone: true,
      has_email: true,
      call: { permitted: true, verdict: "allowed", consent_recorded: true },
      email: { permitted: true, verdict: "allowed", consent_recorded: true },
      missing: [],
    },
    ...over,
  } as Partial<HomeDealRow>);

function stubHome(first: HomeDealRow[]) {
  let deals = first;
  const calls = stubApi({
    "GET /home/deals": () => jsonResponse(homeDeals(deals)),
    "POST /home/call-outcomes": (body) => {
      const { item } = body as { item: { kind: "deal"; id: string } };
      return jsonResponse({
        status: "recorded",
        item,
        deal: callRow(item.id, 1, {
          state: "waiting",
          counts_for_today: false,
        }),
        attempts: 1,
        propose_email: false,
        window_cannot_be_met: false,
        receipt: { call_id: "call-1", item, outcome: "no_answer" },
      });
    },
  });
  return {
    outcomes: () => calls.filter((call) => call.method === "POST"),
    settleElsewhere: (next: HomeDealRow[]) => {
      deals = next;
    },
  };
}

async function dialFirst() {
  const user = userEvent.setup();
  await user.click(
    await screen.findByRole("button", { name: en["home.workThrough"] }),
  );
  const dial = await screen.findByRole("link", { name: /^Call Mira/ });
  // The press is a tel: link; the browser hands it to the phone app.
  dial.addEventListener("click", (event) => event.preventDefault());
  fireEvent.click(dial);
  return { user, dial };
}

// A needed field's label ends in its own mark.
const AGREED = new RegExp(`^${en["home.outcome.agreed"]}`);

const outcomeGroup = () =>
  screen.findByRole("region", { name: en["home.outcome.title"] });

it("dials with a tel: link and records nothing by itself", async () => {
  const home = stubHome([callRow("a", 1)]);
  render(<BriefScreen />);
  const { dial } = await dialFirst();
  expect(dial.getAttribute("href")).toBe("tel:+4915155500198");
  expect(home.outcomes()).toEqual([]);
  expect(screen.queryByRole("dialog", { name: /Log/ })).toBeNull();
});

it("keeps the dialled buyer and says what changed when the row is settled elsewhere", async () => {
  const home = stubHome([callRow("a", 1), callRow("b", 2)]);
  const { client } = render(<BriefScreen />);
  const { user } = await dialFirst();
  home.settleElsewhere([
    callRow("a", 1, {
      state: "waiting",
      counts_for_today: false,
      action: undefined,
      sentence: {
        text: "Jonas booked a meeting.",
        made_by: "rule",
        made_at: "2026-08-31T05:00:00Z",
      },
    }),
    callRow("b", 2),
  ]);
  await act(() => client.invalidateQueries({ queryKey: homeDealsKey }));
  expect(
    await screen.findByText(
      "This changed in the meantime: Jonas booked a meeting.",
    ),
  ).not.toBeNull();
  const drawer = within(screen.getByRole("dialog"));
  expect(drawer.getByRole("heading", { name: "Deal a" })).not.toBeNull();
  expect(drawer.getByText("The sentence for a.")).not.toBeNull();
  expect(drawer.queryByRole("heading", { name: "Deal b" })).toBeNull();

  await user.click(
    within(await outcomeGroup()).getByRole("button", {
      name: en["home.outcome.noAnswer"],
    }),
  );
  await waitFor(() => expect(home.outcomes()).toHaveLength(1));
  expect(home.outcomes()[0]?.body).toMatchObject({
    item: { kind: "deal", id: "a" },
  });
  expect(await drawer.findByRole("heading", { name: "Deal b" })).not.toBeNull();
});

it("keeps what was typed in an outcome while the row is settled elsewhere", async () => {
  const home = stubHome([callRow("a", 1), callRow("b", 2)]);
  const { client } = render(<BriefScreen />);
  const { user } = await dialFirst();
  const group = await outcomeGroup();
  await user.click(
    within(group).getByRole("button", { name: en["home.outcome.reached"] }),
  );
  await user.click(
    within(group).getByRole("button", { name: en["home.outcome.followUp"] }),
  );
  const agreed = within(group).getByLabelText(AGREED);
  await user.type(agreed, "Send the copy");
  home.settleElsewhere([
    callRow("a", 1, {
      state: "waiting",
      counts_for_today: false,
      action: undefined,
      sentence: {
        text: "Jonas booked a meeting.",
        made_by: "rule",
        made_at: "2026-08-31T05:00:00Z",
      },
    }),
    callRow("b", 2),
  ]);
  await act(() => client.invalidateQueries({ queryKey: homeDealsKey }));
  expect(
    await screen.findByText(/This changed in the meantime/),
  ).not.toBeNull();
  expect(
    within(await outcomeGroup()).getByLabelText<HTMLInputElement>(AGREED).value,
  ).toBe("Send the copy");
});

it("is still on the buyer when the page loads again after the dialler", async () => {
  stubHome([callRow("a", 1), callRow("b", 2)]);
  const first = render(<BriefScreen />);
  await first.findByRole("button", { name: en["home.workThrough"] });
  const user = userEvent.setup();
  await user.click(
    screen.getByRole("button", { name: en["home.workThrough"] }),
  );
  const queue = await screen.findByRole("list", {
    name: en["brief.queue.title"],
  });
  await user.click(within(queue).getByRole("button", { name: /Deal b/ }));
  const dial = await screen.findByRole("link", { name: /^Call Mira/ });
  dial.addEventListener("click", (event) => event.preventDefault());
  fireEvent.click(dial);
  // A page load drops the tree without running what closing the drawer runs.
  const address = window.location.hash;
  cleanup();
  window.location.hash = address;
  render(<BriefScreen />);
  const drawer = within(await screen.findByRole("dialog"));
  expect(await drawer.findByRole("heading", { name: "Deal b" })).not.toBeNull();
});

it("lets go of the buyer when the seller picks another row", async () => {
  const home = stubHome([callRow("a", 1), callRow("b", 2)]);
  render(<BriefScreen />);
  const { user } = await dialFirst();
  const queue = screen.getByRole("list", { name: en["brief.queue.title"] });
  await user.click(within(queue).getByRole("button", { name: /Deal b/ }));
  await user.click(
    within(await outcomeGroup()).getByRole("button", {
      name: en["home.outcome.noAnswer"],
    }),
  );
  await waitFor(() =>
    expect(home.outcomes()[0]?.body).toMatchObject({ item: { id: "b" } }),
  );
});

it("says the row changed when the deal got another contact during the call", async () => {
  const home = stubHome([callRow("a", 1)]);
  const { client } = render(<BriefScreen />);
  await dialFirst();
  const now = callRow("a", 1);
  home.settleElsewhere([
    {
      ...now,
      contact: { ...now.contact, id: "contact-new", name: "Jan Novak" },
    } as HomeDealRow,
  ]);
  await act(() => client.invalidateQueries({ queryKey: homeDealsKey }));
  expect(
    await screen.findByText(/^This changed in the meantime/),
  ).not.toBeNull();
  expect(screen.getByText("Mira a")).not.toBeNull();
});

it("has let go of the buyer after a look at another tab", async () => {
  stubHome([callRow("a", 1), callRow("b", 2)]);
  render(<BriefScreen />);
  const { user } = await dialFirst();
  expect(
    window.sessionStorage.getItem("margince.home.pinnedCall"),
  ).not.toBeNull();
  await user.click(screen.getByRole("button", { name: /^Decisions/ }));
  expect(window.sessionStorage.getItem("margince.home.pinnedCall")).toBeNull();
});

it("withdraws the dialled buyer on a narrower successful read", async () => {
  const home = stubHome([callRow("a", 1), callRow("b", 2)]);
  const { client } = render(<BriefScreen />);
  await dialFirst();
  home.settleElsewhere([callRow("b", 2)]);
  await act(() => client.invalidateQueries({ queryKey: homeDealsKey }));
  await waitFor(() => {
    expect(screen.queryByText("The sentence for a.")).toBeNull();
    expect(screen.queryByText(/Deal a/)).toBeNull();
  });
  expect(home.outcomes()).toEqual([]);
});
