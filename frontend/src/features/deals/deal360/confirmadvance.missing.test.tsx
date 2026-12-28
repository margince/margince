// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import type { components } from "../../../api/schema";
import { takesPress } from "../../../design-system/pressable";
import { LocaleProvider } from "../../../i18n";
import { en } from "../../../i18n/en";
import { ProblemError } from "../../../lib/problem";
import { completedBillingRead } from "../deals.testkit";
import { ConfirmAdvanceModal } from "./confirmadvance";
import { WIN_GAP_COPY, type WinGap } from "./winevidence";

// The win dialog says which part of the signed agreement is missing. The
// evidence read or the server's refusal names it.

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const WON: components["schemas"]["Stage"] = {
  id: "stage-won",
  pipeline_id: "pl-1",
  name: "Closed won",
  position: 4,
  semantic: "won",
  win_probability: 100,
};

const GAPS = Object.keys(WIN_GAP_COPY) as WinGap[];

function stubEvidence(body: Record<string, unknown>) {
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: Request | string | URL) => {
      const billing = completedBillingRead(input);
      if (billing) return billing;
      const url = input instanceof Request ? input.url : String(input);
      return url.includes("/win-evidence")
        ? Response.json(body)
        : Response.json({ data: [], page: { has_more: false } });
    }),
  );
}

function open(onConfirm: (input: unknown) => Promise<unknown>) {
  render(
    <QueryClientProvider client={new QueryClient()}>
      <LocaleProvider initial="en">
        <ConfirmAdvanceModal
          pending={{ dealId: "deal-a", version: 3, toStage: WON }}
          onClose={() => {}}
          onConfirm={onConfirm}
        />
      </LocaleProvider>
    </QueryClientProvider>,
  );
}

it.each(GAPS)(
  "names %s when the evidence read says it is missing",
  async (gap) => {
    stubEvidence({ has_signed_contract: false, missing: gap });
    open(async () => undefined);
    expect(await screen.findByText(en[WIN_GAP_COPY[gap]])).toBeTruthy();
  },
);

it("falls back to the general line when the read names nothing", async () => {
  stubEvidence({ has_signed_contract: false });
  open(async () => undefined);
  expect(await screen.findByText(en["deals.winNoEvidence"])).toBeTruthy();
});

it("names what the server's refusal says is missing, over the earlier read", async () => {
  stubEvidence({ has_signed_contract: true });
  const refusal = new ProblemError({
    code: "validation_error",
    details: {
      errors: [
        {
          field: "won_without_contract_reason",
          code: "win_evidence_required",
          message: "a won deal needs a signed contract",
          params: { missing: "contract_unsigned" },
        },
      ],
    },
  });
  const user = userEvent.setup();
  open(async () => {
    throw refusal;
  });
  await waitFor(() =>
    expect(takesPress(screen.getByRole("button", { name: "Confirm" }))).toBe(
      true,
    ),
  );
  await user.click(screen.getByRole("button", { name: "Confirm" }));
  expect(
    await screen.findByText(en["deals.winMissingContractUnsigned"]),
  ).toBeTruthy();
});
