// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */

import { cleanup, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { en } from "../../i18n/en";
import { jsonResponse, render, stubApi } from "../../testing/brief.testkit";
import { meFixture } from "../../testing/mefixture";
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
