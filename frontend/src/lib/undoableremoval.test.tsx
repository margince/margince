// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */

import "@testing-library/jest-dom/vitest";
import { cleanup, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ToastProvider, ToastRegion } from "../design-system/toast";
import { en } from "../i18n/en";
import { jsonResponse, render, stubApi } from "../testing/brief.testkit";
import { meFixture } from "../testing/mefixture";
import { useUndoableRemoval } from "./undoableremoval";

afterEach(cleanup);

const seat = (id: string) => {
  const me = meFixture({});
  return { ...me, user: { ...me.user, id } };
};

function Removal({ restore }: Readonly<{ restore: (id: string) => void }>) {
  const toasts = useUndoableRemoval<string>({
    removed: "Row removed",
    restored: "Row back",
  });
  return (
    <button
      type="button"
      onClick={() => toasts.removed(restore).onSuccess("row-1")}
    >
      Remove
    </button>
  );
}

/** Seat-a removes a row, then presses Undo; `probe` is who the server says is there. */
async function undoWith(probe: () => Response) {
  stubApi({ "GET /me": probe });
  const restore = vi.fn();
  const { client } = render(
    <ToastProvider>
      <Removal restore={restore} />
      <ToastRegion />
    </ToastProvider>,
  );
  client.setQueryData(["me"], seat("seat-a"));
  const user = userEvent.setup();
  await user.click(screen.getByText("Remove"));
  await user.click(
    await screen.findByRole("button", { name: en["common.undo"] }),
  );
  return { restore, client };
}

describe("the Undo of a removal, asking who is signed in", () => {
  it("restores while the same reader is signed in", async () => {
    const { restore } = await undoWith(() => jsonResponse(seat("seat-a")));
    await waitFor(() => expect(restore).toHaveBeenCalledWith("row-1"));
  });

  it.each<[string, () => Response]>([
    ["another reader is signed in", () => jsonResponse(seat("seat-b"))],
    ["no one is", () => jsonResponse({ code: "unauthorized" }, 401)],
  ])("restores nothing and reports nothing once %s", async (_, probe) => {
    const { restore, client } = await undoWith(probe);
    // The check marks the cached session stale once it has its answer.
    await waitFor(() =>
      expect(client.getQueryState(["me"])?.isInvalidated).toBe(true),
    );
    expect(restore).not.toHaveBeenCalled();
    expect(screen.queryByText(en["common.errorNoCause"])).toBeNull();
  });

  it("offers another try when the server cannot tell who it is", async () => {
    let answers = 0;
    const { restore } = await undoWith(() => {
      answers += 1;
      return answers === 1
        ? jsonResponse({}, 502)
        : jsonResponse(seat("seat-a"));
    });
    expect(await screen.findByText(en["common.errorNoCause"])).toBeVisible();
    expect(restore).not.toHaveBeenCalled();

    await userEvent
      .setup()
      .click(screen.getByRole("button", { name: en["common.retry"] }));
    await waitFor(() => expect(restore).toHaveBeenCalledWith("row-1"));
  });
});
