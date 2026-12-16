/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { DealsScreen } from "./deals";
import { render, stages, stubBackend } from "./deals.testkit";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  window.location.hash = "";
  localStorage.clear();
});

describe("an empty pipeline's create link", () => {
  it("opens the form on the pipeline the reader is looking at", async () => {
    window.location.hash = "#/deals?pipeline_id=pl2";
    vi.stubGlobal(
      "fetch",
      stubBackend([], {
        pipelines: [
          { id: "pl", name: "Sales", is_default: true, position: 0, stages },
          {
            id: "pl2",
            name: "Renewals",
            is_default: false,
            position: 1,
            stages: [{ ...stages[0], id: "s2", pipeline_id: "pl2" }],
          },
        ],
      }),
    );
    render(<DealsScreen />);

    await screen.findByText(/No deals in Renewals yet\./);
    // The empty line's link and the empty stage's both open it.
    const links = screen.getAllByRole("link", { name: "New deal" });
    expect(links).toHaveLength(2);
    for (const link of links) {
      expect(
        new URLSearchParams(link.getAttribute("href")?.split("?")[1]).get(
          "pipeline_id",
        ),
      ).toBe("pl2");
      expect(link.getAttribute("href")).toMatch(/^\/#\/deals\/new\?/);
    }
  });
});
