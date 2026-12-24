/** @vitest-environment happy-dom */
import { cleanup, renderHook } from "@testing-library/react";
import { StrictMode } from "react";
import { afterEach, expect, it } from "vitest";
import type { CompanySiteReadPage } from "./onboarding-gate";
import { useLatestArrivedPage } from "./onboarding-gate.ticker";

afterEach(cleanup);

const page = (
  path: string,
  status: CompanySiteReadPage["status"],
): CompanySiteReadPage => ({ url: `https://gradion.com/${path}`, status });

// StrictMode renders twice, so a page the first render marked as seen would be
// missing from the second, and the ticker would keep the page before it.
it("names each poll's newly arrived page when every render runs twice", () => {
  const skipped = page("legal", "skipped");
  const { result, rerender } = renderHook(
    ({ pages }) => useLatestArrivedPage(pages),
    {
      initialProps: { pages: [page("about", "fetched"), skipped] },
      wrapper: StrictMode,
    },
  );
  expect(result.current?.url).toBe("https://gradion.com/about");

  rerender({
    pages: [page("about", "fetched"), page("team", "fetched"), skipped],
  });
  expect(result.current?.url).toBe("https://gradion.com/team");

  rerender({
    pages: [page("about", "fetched"), page("team", "fetched"), skipped],
  });
  expect(result.current?.url).toBe("https://gradion.com/team");
});
