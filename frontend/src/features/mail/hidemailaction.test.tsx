// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */

import { cleanup, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ToastProvider, ToastRegion } from "../../design-system/toast";
import { en } from "../../i18n/en";
import { jsonResponse, render, stubApi } from "../../testing/brief.testkit";
import { meFixture } from "../../testing/mefixture";
import {
  NEXT_READER,
  nextReaderSeen,
  READER,
} from "../../testing/seat.testkit";
import { steppedClock } from "../../testing/steppedclock";
import { HideMailAction } from "./hidemailaction";

afterEach(cleanup);

const writer = () =>
  jsonResponse(meFixture({ allow: { activity: ["update"] } }));

describe("the hide as not relevant action", () => {
  it("hides the thread and closes the drawer", async () => {
    const calls = stubApi({
      "GET /me": writer,
      "POST /activities/threads/t1/hide": () =>
        jsonResponse({ changed: [], skipped: [] }),
    });
    const onHidden = vi.fn();
    render(<HideMailAction threadKey="t1" eligible onHidden={onHidden} />);

    await userEvent
      .setup()
      .click(await screen.findByText(en["hiddenMail.action"]));

    await waitFor(() => expect(onHidden).toHaveBeenCalledOnce());
    expect(calls.some((call) => call.path.endsWith("/threads/t1/hide"))).toBe(
      true,
    );
  });

  it("undoes a hide, and retries a refused undo, once the drawer is gone", async () => {
    let undos = 0;
    stubApi({
      "GET /me": writer,
      "POST /activities/threads/t1/hide": () =>
        jsonResponse({ changed: [], skipped: [] }),
      "POST /activities/threads/t1/restore": () => {
        undos += 1;
        return undos === 1
          ? jsonResponse(
              { title: "Conflict", status: 409, detail: "The thread is busy." },
              409,
            )
          : jsonResponse({ changed: [], skipped: [] });
      },
    });
    function Drawer() {
      const [open, setOpen] = useState(true);
      return open ? (
        <HideMailAction
          threadKey="t1"
          eligible
          onHidden={() => setOpen(false)}
        />
      ) : null;
    }
    render(
      <ToastProvider>
        <Drawer />
        <ToastRegion />
      </ToastProvider>,
    );
    const user = userEvent.setup();
    await user.click(await screen.findByText(en["hiddenMail.action"]));
    await user.click(
      await screen.findByRole("button", { name: en["common.undo"] }),
    );
    expect(await screen.findByText("The thread is busy.")).toBeDefined();
    expect(screen.queryByText(en["hiddenMail.action"])).toBeNull();

    await user.click(screen.getByRole("button", { name: en["common.retry"] }));
    await waitFor(() => expect(undos).toBe(2));
    await waitFor(() =>
      expect(screen.queryByText("The thread is busy.")).toBeNull(),
    );
  });

  it("undoes nothing once another member is signed in", async () => {
    let reader = READER;
    const calls = stubApi({
      "GET /me": () => jsonResponse(reader),
      "POST /activities/threads/t1/hide": () =>
        jsonResponse({ changed: [], skipped: [] }),
    });
    const { client } = render(
      <ToastProvider>
        <HideMailAction threadKey="t1" eligible onHidden={() => {}} />
        <ToastRegion />
      </ToastProvider>,
    );
    const user = steppedClock();
    await user.click(await screen.findByText(en["hiddenMail.action"]));
    const undo = await screen.findByRole("button", {
      name: en["common.undo"],
    });
    reader = NEXT_READER;
    await user.click(undo);

    await nextReaderSeen(client);
    expect(calls.some(({ path }) => path.endsWith("/restore"))).toBe(false);
  });

  // The sibling that is drawn proves the session was read. The absence asked
  // of the other is then the component's own decision, not a pending read.
  it.each([
    {
      name: "a message with no thread",
      props: { threadKey: null, eligible: true },
    },
    {
      name: "a reader the server does not let change the thread",
      props: { threadKey: "t1", eligible: false },
    },
  ])("offers nothing for $name", async ({ props }) => {
    stubApi({ "GET /me": writer });
    render(
      <>
        <HideMailAction threadKey="t2" eligible onHidden={() => {}} />
        <HideMailAction {...props} onHidden={() => {}} />
      </>,
    );

    await screen.findByText(en["hiddenMail.action"]);
    expect(screen.getAllByText(en["hiddenMail.action"])).toHaveLength(1);
  });
});
