/** @vitest-environment happy-dom */

import { useQuery } from "@tanstack/react-query";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import { ToastProvider, ToastRegion } from "../design-system/toast";
import { worklistKey } from "../lib/workkeys";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../testing/story-utils";
import { LeadSpam } from "./leadspam";

afterEach(cleanup);
function mount(writable: boolean) {
  let open = true;
  const close = vi.fn((_body: unknown) => {
    open = false;
    return jsonResponse({ id: "lead1" });
  });
  installFetchStub({
    "GET /me": meRoute(
      { lead: writable ? ["read", "update", "delete"] : ["read"] },
      { seat: "full" },
    ),
    "GET /lead-disqualify-reasons": () =>
      jsonResponse({
        data: [
          { id: "wrong", active: true, label: "Duplicate or spam" },
          {
            id: "builtin",
            active: true,
            label_key: "leadReasons.builtin.duplicate_or_spam",
            label: "Different wording",
          },
        ],
      }),
    "DELETE /leads/lead1": (body) => close(body),
    "POST /leads/lead1/reopen": () => {
      open = true;
      return jsonResponse({ id: "lead1" });
    },
  });
  function Row() {
    const result = useQuery({
      queryKey: worklistKey,
      queryFn: async () => open,
    });
    return result.data ? (
      <div>
        Lead one
        <LeadSpam id="lead1" />
      </div>
    ) : null;
  }
  render(
    <StoryProviders>
      <ToastProvider>
        <Row />
        <ToastRegion />
      </ToastProvider>
    </StoryProviders>,
  );
  return close;
}
it("uses the built-in reason once, refreshes work and offers Undo", async () => {
  const close = mount(true);
  const user = userEvent.setup();
  await user.click(await screen.findByRole("button", { name: "Spam" }));
  await waitFor(() => expect(screen.queryByText("Lead one")).toBeNull());
  expect(close).toHaveBeenCalledExactlyOnceWith({
    reason_id: "builtin",
    note: null,
  });
  await user.click(await screen.findByRole("button", { name: "Undo" }));
  expect(await screen.findByText("Lead one")).toBeTruthy();
});
it("leaves Spam off a read-only lead", async () => {
  mount(false);
  await screen.findByText("Lead one");
  expect(screen.queryByRole("button", { name: "Spam" })).toBeNull();
});
