// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  cleanup,
  render as rtlRender,
  screen,
  waitFor,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { LocaleProvider } from "../../i18n";
import { en } from "../../i18n/en";
import { ConnectivityError } from "../../lib/connectivity";
import { type DataSubjectRequest, DsrDetail } from "./privacy.requests";
import {
  json,
  LATER,
  NAMED,
  type Patched,
  stub,
} from "./privacy.requests.testkit";

// A colleague's answer saved while this drawer holds a draft, and which saves
// count as this drawer's own.

beforeEach(() => localStorage.setItem("margince.workspaceSlug", "acme"));
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe("a colleague's answer saved while a draft is open", () => {
  const ANSWERED: DataSubjectRequest = {
    ...NAMED,
    kind: "access",
    status: "open",
    resolution: "Sent the package.",
    identity_verified: true,
  };

  function renderRefreshing(first: DataSubjectRequest = ANSWERED) {
    const client = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    });
    const drawer = (dsr: DataSubjectRequest) => (
      <DsrDetail
        dsr={dsr}
        titleId="dsr-title"
        nowMs={Date.parse("2026-07-15T00:00:00Z")}
        onClose={() => {}}
        onFulfilErasure={() => {}}
      />
    );
    const view = rtlRender(drawer(first), {
      wrapper: ({ children }) => (
        <QueryClientProvider client={client}>
          <LocaleProvider initial="en">{children}</LocaleProvider>
        </QueryClientProvider>
      ),
    });
    return (next: DataSubjectRequest) => view.rerender(drawer(next));
  }

  const answerBox = () =>
    screen.findByRole("textbox", { name: en["privacy.resolution"] });
  const moveOn = () =>
    screen.findByRole("button", { name: en["privacy.inProgress"] });

  async function typeOver(
    text: string,
    user: ReturnType<typeof userEvent.setup> = userEvent.setup(),
  ) {
    await user.clear(await answerBox());
    await user.type(await answerBox(), text);
    return user;
  }

  it("keeps the typed answer, names the saved one, and holds the move", async () => {
    const patched: Patched[] = [];
    stub(undefined, patched);
    const refresh = renderRefreshing();
    await typeOver("Mine.");

    refresh({ ...ANSWERED, resolution: "Theirs." });

    expect(await answerBox()).toHaveValue("Mine.");
    const notice = await screen.findByRole("status");
    expect(notice).toHaveTextContent(en["privacy.answerSavedMeanwhile"]);
    expect(notice).toHaveTextContent("Theirs.");
    expect(await moveOn()).toBeDisabled();
  });

  it.each([
    ["privacy.answerUseSaved", "Theirs."],
    ["privacy.answerKeepMine", "Mine."],
  ] as const)("sends the answer %s picks", async (verb, sent) => {
    const patched: Patched[] = [];
    stub(undefined, patched);
    const refresh = renderRefreshing();
    const user = await typeOver("Mine.");
    refresh({ ...ANSWERED, resolution: "Theirs." });

    await user.click(await screen.findByRole("button", { name: en[verb] }));
    expect(await answerBox()).toHaveValue(sent);
    expect(screen.queryByRole("status")).toBeNull();
    await user.click(await moveOn());

    await waitFor(() => expect(patched).toHaveLength(1));
    expect(patched[0]?.body).toEqual({
      status: "in_progress",
      resolution: sent,
      expected_updated_at: NAMED.updated_at,
    });
  });

  // The colleague saved before this drawer refreshed, so only the server knows.
  it("keeps the typed answer when the server refuses a save from an older copy", async () => {
    const patched: Patched[] = [];
    stub(undefined, patched, () =>
      json({ status: 409, code: "version_skew", title: "Conflict" }, 409),
    );
    renderRefreshing();
    const user = await typeOver("Mine.");
    await user.click(await moveOn());

    expect(await screen.findByText(en["privacy.movedOn"])).toBeVisible();
    expect(patched[0]?.body).toMatchObject({
      resolution: "Mine.",
      expected_updated_at: ANSWERED.updated_at,
    });
    expect(await answerBox()).toHaveValue("Mine.");
  });

  it("names the refreshed copy's revision on the next save", async () => {
    const patched: Patched[] = [];
    stub(undefined, patched);
    const refresh = renderRefreshing();
    await answerBox();

    refresh({ ...ANSWERED, updated_at: LATER });
    await userEvent.setup().click(await moveOn());

    await waitFor(() => expect(patched).toHaveLength(1));
    expect(patched[0]?.body).toMatchObject({ expected_updated_at: LATER });
  });

  it("takes the saved answer into a box nobody typed in, with no notice", async () => {
    stub();
    const refresh = renderRefreshing();
    await answerBox();

    refresh({ ...ANSWERED, resolution: "Theirs." });

    expect(await answerBox()).toHaveValue("Theirs.");
    expect(screen.queryByRole("status")).toBeNull();
  });

  // The officer saves, types on before the refresh, and their own saved answer
  // comes back: no colleague saved it, so no notice is raised.
  //
  // Mutation: forget what this drawer sent and the notice names a colleague.
  it("raises no notice for its own save when the officer typed on", async () => {
    const patched: Patched[] = [];
    stub(undefined, patched);
    const refresh = renderRefreshing();
    const user = await typeOver("Mine.");
    await user.click(await moveOn());
    await waitFor(() => expect(patched).toHaveLength(1));
    await user.type(await answerBox(), " More.");

    refresh({ ...ANSWERED, status: "in_progress", resolution: "Mine." });

    expect(await answerBox()).toHaveValue("Mine. More.");
    expect(screen.queryByRole("status")).toBeNull();
  });

  // A save the server refused for good is not this drawer's. A colleague who
  // then saves the same words still raises the notice over the newer draft. A
  // 5xx or a lost connection may follow a save that landed, so it still counts.
  //
  // Mutation: keep the marker after a refusal and the notice is suppressed.
  it.each([
    ["refused", true, () => json({ title: "Forbidden", status: 403 }, 403)],
    [
      "refused as made from an older copy",
      true,
      () => json({ status: 409, code: "version_skew", title: "Conflict" }, 409),
    ],
    [
      "answered 500",
      false,
      () => json({ title: "Server error", status: 500 }, 500),
    ],
    ["lost on the way", false, () => Promise.reject(new TypeError("network"))],
    [
      "never sent from an offline device",
      true,
      () =>
        Promise.reject(
          new ConnectivityError(
            "offline",
            new Request("http://t/data-subject-requests/x", {
              method: "PATCH",
            }),
            new TypeError("offline"),
            true,
          ),
        ),
    ],
  ] as const)(
    "after a save %s, a colleague's same answer raises the notice: %s",
    async (_, notice, answerPatch) => {
      const patched: Patched[] = [];
      stub(undefined, patched, answerPatch);
      const refresh = renderRefreshing();
      const user = await typeOver("Mine.");
      await user.click(await moveOn());
      await waitFor(() => expect(patched).toHaveLength(1));
      await user.type(await answerBox(), " More.");

      refresh({ ...ANSWERED, resolution: "Mine." });

      expect(await answerBox()).toHaveValue("Mine. More.");
      if (notice) {
        expect(await screen.findByRole("status")).toHaveTextContent(
          en["privacy.answerSavedMeanwhile"],
        );
      } else {
        expect(screen.queryByRole("status")).toBeNull();
      }
    },
  );

  // A refused save that sent no answer clears no marker. An earlier save whose
  // outcome is unknown keeps its marker, so its answer coming back is ours.
  //
  // Mutation: clear the marker on any refusal and the notice names a colleague.
  it("keeps an earlier unknown save's marker when a later save is refused", async () => {
    const patched: Patched[] = [];
    const answers = [
      () => Promise.reject(new TypeError("network")),
      () => json({ title: "Forbidden", status: 403 }, 403),
    ];
    stub(undefined, patched, () =>
      (answers[patched.length - 1] ?? answers[1])(),
    );
    const refresh = renderRefreshing();
    const user = userEvent.setup();
    const [box, move] = [await answerBox(), await moveOn()];
    await user.clear(box);
    await user.type(box, "Mine.");
    await user.click(move);
    await waitFor(() => expect(patched).toHaveLength(1));
    await user.clear(box);
    await user.click(move);
    await waitFor(() => expect(patched).toHaveLength(2));
    await user.type(box, "Mine. More.");

    refresh({ ...ANSWERED, resolution: "Mine." });

    expect(await answerBox()).toHaveValue("Mine. More.");
    expect(screen.queryByRole("status")).toBeNull();
  });

  // An uncertain save of an answer, then a refused retry of the same answer. The
  // retry clears its own mark only, so the first save coming back is ours.
  //
  // Mutation: keep one mark for all saves and the notice names a colleague.
  it("keeps an uncertain save's mark when a retry of the same answer is refused", async () => {
    const patched: Patched[] = [];
    const answers = [
      () => Promise.reject(new TypeError("network")),
      () => json({ status: 409, code: "version_skew", title: "Conflict" }, 409),
    ];
    stub(undefined, patched, () =>
      (answers[patched.length - 1] ?? answers[1])(),
    );
    const refresh = renderRefreshing();
    const user = userEvent.setup();
    const [box, move] = [await answerBox(), await moveOn()];
    await user.clear(box);
    await user.type(box, "Mine.");
    await user.click(move);
    await waitFor(() => expect(patched).toHaveLength(1));
    // Move on is disabled until the first save settles.
    await waitFor(() => expect(move).toBeEnabled());
    await user.click(move);
    await waitFor(() => expect(patched).toHaveLength(2));
    await user.type(box, " More.");

    refresh({ ...ANSWERED, resolution: "Mine." });

    expect(await answerBox()).toHaveValue("Mine. More.");
    expect(screen.queryByRole("status")).toBeNull();
  });

  // An answer may be any text, "constructor" included, and still count as this
  // drawer's own save when it comes back.
  //
  // Mutation: keep the marks in a plain object and "constructor" is not counted.
  it("counts an answer named like an object property as its own save", async () => {
    const patched: Patched[] = [];
    stub(undefined, patched, () => Promise.reject(new TypeError("network")));
    const refresh = renderRefreshing();
    const user = userEvent.setup();
    const box = await answerBox();
    await user.clear(box);
    await user.type(box, "constructor");
    await user.click(await moveOn());
    await waitFor(() => expect(patched).toHaveLength(1));
    await user.type(box, " More.");

    refresh({ ...ANSWERED, resolution: "constructor" });

    expect(await answerBox()).toHaveValue("constructor More.");
    expect(screen.queryByRole("status")).toBeNull();
  });

  // A move with an empty answer saves no answer, so a colleague who then clears
  // theirs is no save of this drawer's.
  //
  // Mutation: record the empty answer as sent and the notice is suppressed.
  it("counts a move with no answer as no save of its own", async () => {
    const patched: Patched[] = [];
    stub(undefined, patched);
    const refresh = renderRefreshing();
    const user = userEvent.setup();
    await user.clear(await answerBox());
    await user.click(await moveOn());
    await waitFor(() => expect(patched).toHaveLength(1));
    await user.type(await answerBox(), "Mine.");

    refresh({ ...ANSWERED, status: "in_progress", resolution: null });

    expect(await screen.findByRole("status")).toHaveTextContent(
      en["privacy.answerSavedMeanwhile"],
    );
  });

  // A move that keeps the held answer saves nothing new. A colleague who later
  // puts that answer back is still a colleague.
  //
  // Mutation: record the unchanged answer as sent and the notice goes away.
  it("counts a move that keeps the held answer as no save of its own", async () => {
    const patched: Patched[] = [];
    stub(undefined, patched);
    const refresh = renderRefreshing();
    const user = userEvent.setup();
    await user.click(await moveOn());
    await waitFor(() => expect(patched).toHaveLength(1));
    await typeOver("Mine.", user);
    refresh({ ...ANSWERED, status: "in_progress", resolution: "Theirs." });
    expect(await screen.findByRole("status")).toBeVisible();

    refresh({
      ...ANSWERED,
      status: "in_progress",
      resolution: ANSWERED.resolution,
    });

    expect(await screen.findByRole("status")).toHaveTextContent(
      en["privacy.answerSavedMeanwhile"],
    );
  });

  // A saved answer that is the typed one, trailing space aside, is no conflict,
  // and the officer may go on editing it without a notice.
  it("raises no notice when the saved answer is the typed one, nor while the officer edits on", async () => {
    stub();
    const refresh = renderRefreshing();
    const user = await typeOver("Mine. ");

    refresh({ ...ANSWERED, resolution: "Mine." });
    expect(await answerBox()).toHaveValue("Mine. ");
    await typeOver("Mine, edited.", user);

    expect(screen.queryByRole("status")).toBeNull();
    expect(await moveOn()).toBeEnabled();
  });
});
