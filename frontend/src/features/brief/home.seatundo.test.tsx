// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { cleanup, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeAll, describe, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { ToastProvider, ToastRegion } from "../../design-system/toast";
import { en } from "../../i18n/en";
import { jsonResponse, render, stubApi } from "../../testing/brief.testkit";
import { taskRow } from "../../testing/home.fixtures";
import {
  NEXT_READER,
  nextReaderSeen,
  READER,
  signIn,
  undoRefusedForSeat,
} from "../../testing/seat.testkit";
import { loadTaskPanes } from "./home.focus";
import { OtherItemFocus } from "./home.otherfocus";
import { OtherRow } from "./home.otherwork";

type WorklistItem = components["schemas"]["WorklistItem"];

beforeAll(async () => {
  await loadTaskPanes();
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const TITLE = "Introduce Ana to our finance team";
const item: WorklistItem = {
  ...taskRow("i1", TITLE),
  source: "introduction_request",
  actions: [],
  dispositions: ["snooze", "not_mine"],
};

// What a reader puts down on Home comes back only for that reader.
describe.each([
  [
    "Home's list",
    <OtherRow key="row" item={item} onHold={() => {}} />,
    undoRefusedForSeat,
  ],
  [
    "Home's pane",
    <OtherItemFocus
      key="pane"
      entry={{ kind: "other", key: "introduction_request:i1", item }}
    />,
    nextReaderSeen,
  ],
] as const)("the Undo in %s", (_, place, refused) => {
  it.each([
    [en["home.other.snooze"], "the same reader", READER, 2],
    [en["home.other.snooze"], "another member", NEXT_READER, 1],
    [en["home.other.dismiss"], "the same reader", READER, 2],
    [en["home.other.dismiss"], "another member", NEXT_READER, 1],
  ] as const)("of %s, pressed by %s", async (verb, _who, presser, count) => {
    const user = userEvent.setup();
    let signedIn = READER;
    const calls = stubApi({
      "GET /me": () => jsonResponse(signedIn),
      "PUT /activities/i1/disposition": () => jsonResponse({}),
      "DELETE /activities/i1/disposition": () => jsonResponse({}),
    });
    const { client } = render(
      <ToastProvider>
        {place}
        <ToastRegion />
      </ToastProvider>,
    );
    signIn(client);
    const name = `${verb}: ${TITLE}`;
    await user.click(await screen.findByRole("button", { name }));
    const undo = await screen.findByRole("button", {
      name: en["worklist.disposition.undo"],
    });
    signedIn = presser;
    await user.click(undo);

    const writes = () => calls.filter(({ method }) => method !== "GET");
    if (presser === NEXT_READER) await refused(client);
    await waitFor(() => expect(writes()).toHaveLength(count));
  });
});
