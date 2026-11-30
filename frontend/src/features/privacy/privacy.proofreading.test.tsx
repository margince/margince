// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import type { components } from "../../api/schema";
import { LocaleProvider } from "../../i18n";
import { en } from "../../i18n/en";
import { RequestProof } from "./privacy.proofreading";

afterEach(cleanup);

type Proof = components["schemas"]["DataSubjectRequestProof"];

const ERASED: Proof = {
  request_number: "DSR-0042",
  requester_email: "reader@demo.test",
  request_kind: "erasure",
  identity_check: "address_on_file",
  result: "completed",
  received_at: "2026-01-01T00:00:00Z",
  answered_at: "2026-01-04T00:00:00Z",
  keep_until: "2029-01-04T00:00:00Z",
  erased_counts: { contact: 1, activity: 3 },
  erased_uncounted: [],
  erased_counts_known: true,
  completed_by_type: "system",
};

function show(proof: Proof) {
  render(
    <QueryClientProvider client={new QueryClient()}>
      <LocaleProvider initial="en">
        <RequestProof proof={proof} />
      </LocaleProvider>
    </QueryClientProvider>,
  );
}

describe("a request's proof of what was done", () => {
  it("names the request and totals the records an erasure changed", () => {
    show(ERASED);
    expect(screen.getByText("DSR-0042")).toBeVisible();
    expect(screen.getByText("4")).toBeVisible();
    expect(screen.getByText(en["privacy.proofExportCounts"])).toBeVisible();
  });

  it("claims no total when the erasure left records uncounted", () => {
    show({
      ...ERASED,
      erased_uncounted: ["attachments"],
      erased_counts_known: false,
    });
    expect(screen.queryByText("4")).toBeNull();
    expect(screen.getByText(en["privacy.proofPartialCounts"])).toBeVisible();
  });
});
