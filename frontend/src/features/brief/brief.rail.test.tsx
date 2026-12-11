/** @vitest-environment happy-dom */
import { cleanup, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { en } from "../../i18n/en";
import { readingsDay } from "../../testing/brief.fixtures";
import {
  fleetDeal,
  jsonResponse,
  render,
  stubApi,
} from "../../testing/brief.testkit";
import { customerPayments } from "../../testing/customerpayments.fixtures";
import { meFixture } from "../../testing/mefixture";
import { BriefScreen } from "./brief";

// Context panels keep their own loading and failure states so a failed source
// cannot erase an independently available answer.

// The idle preload imports several chunks after the last case ends. A worker
// that closes mid-import fails the shard, and no case here depends on it.
vi.mock("./brief.deferred", async (importOriginal) => ({
  ...(await importOriginal<typeof import("./brief.deferred")>()),
  warmWhenIdle: () => {},
}));

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  window.location.hash = "";
});

// ── The context rail ──

describe("BriefScreen — the context rail", () => {
  // A clear watch list is not a panel. The box, the header band and the
  // hairline stood around one grey sentence beside the panels that did have
  // news, so the news was read last. The sentence moves to the rail's quiet
  // panel — the RailQuiet cases at the foot of this file.
  it("draws no watch panel when nothing has gone quiet", async () => {
    stubApi({ "GET /deals": () => jsonResponse({ data: [fleetDeal] }) });
    render(<BriefScreen />);

    await waitFor(() =>
      expect(document.querySelector("[aria-busy='true']")).toBeNull(),
    );
    expect(document.querySelector("#brief-watch")).toBeNull();
  });

  // The panel keeps its box wherever it has something to SAY. Past the end of
  // Brief's one page an empty list is "nothing on the page we read" rather than
  // "nothing has gone quiet", and that caveat is content.
  it("does not duplicate risks in a second panel on a partial page", async () => {
    stubApi({
      "GET /worklist": () =>
        jsonResponse({ ...readingsDay({}, []), next_cursor: "next" }),
    });
    const { container } = render(<BriefScreen />);
    await screen.findByText(en["brief.first.title"]);
    expect(container.querySelector("#brief-watch")).toBeNull();
  });
});

// The payments card under the day reads as the page's other sheets: a small
// title and no band or rule under it.
it("draws the payments card with the flat head", async () => {
  stubApi({
    "GET /me": () =>
      jsonResponse(
        meFixture({
          allow: { company: ["read"], deal: ["read"], finance: ["read"] },
        }),
      ),
    "GET /finance/customer-payments": () => jsonResponse(customerPayments()),
  });
  render(<BriefScreen />);
  const payments = await screen.findByRole("heading", {
    name: en["payments.title"],
  });
  expect(payments.closest(".panel-head")?.className).toContain(
    "panel-head-flat",
  );
});
