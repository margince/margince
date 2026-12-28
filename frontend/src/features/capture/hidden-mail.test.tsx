// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */

import { cleanup, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it } from "vitest";
import { en } from "../../i18n/en";
import { jsonResponse, render, stubApi } from "../../testing/brief.testkit";
import { meFixture } from "../../testing/mefixture";
import { HiddenMail } from "./hidden-mail";

afterEach(cleanup);

const thread = {
  thread_key: "t1",
  messages: 3,
  last_at: "2026-09-01T09:15:00Z",
  subject: "Weekly product newsletter",
  protected: false,
};

const me = () => jsonResponse(meFixture({ allow: { activity: ["update"] } }));

describe("the hidden mail list", () => {
  it("restores a thread from its row", async () => {
    const calls = stubApi({
      "GET /me": me,
      "GET /capture/hidden-mail": () =>
        jsonResponse({ threads: [thread], digest: "d" }),
      "POST /activities/threads/t1/restore": () =>
        jsonResponse({ changed: [thread], skipped: [] }),
    });
    render(<HiddenMail />);

    const restore = await screen.findByRole("button", {
      name: en["hiddenMail.restoreNamed"].replace("{subject}", thread.subject),
    });
    await userEvent.setup().click(restore);

    await waitFor(() =>
      expect(
        calls.some((call) => call.path.endsWith("/threads/t1/restore")),
      ).toBe(true),
    );
  });

  it("lists a thread without a Restore for a reader who may not change mail", async () => {
    stubApi({
      "GET /me": () =>
        jsonResponse(meFixture({ allow: { activity: ["read"] } })),
      "GET /capture/hidden-mail": () =>
        jsonResponse({ threads: [thread], digest: "d" }),
    });
    render(<HiddenMail />);

    expect(await screen.findByText(thread.subject)).toBeTruthy();
    expect(screen.queryByText(en["hiddenMail.restore"])).toBeNull();
  });

  it("says so when nothing is hidden", async () => {
    stubApi({
      "GET /me": me,
      "GET /capture/hidden-mail": () =>
        jsonResponse({ threads: [], digest: "d" }),
    });
    render(<HiddenMail />);

    expect(await screen.findByText(en["hiddenMail.empty"])).toBeTruthy();
  });
});
