/** @vitest-environment happy-dom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  cleanup,
  render as rtlRender,
  screen,
  waitFor,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { stable } from "../../format/collate";
import { LocaleProvider } from "../../i18n";
import { en } from "../../i18n/en";
import { company, jsonResponse } from "../../testing/company.fixtures";
import { stubFetch } from "../../testing/company.testkit";
import { meFixture } from "../../testing/mefixture";
import { RecordShell } from "../../testing/recordshell.testkit";
import { CompanyScreen } from "./companies";

// The account header's `archivedReasonId` wiring specifically: split out of
// companies.test.tsx (already past the 1000-line ceiling frontend/AGENTS.md
// sets for a test file) rather than grown there.
//
// CompanyHeaderActions and CompanyActionBadges are unit-tested directly in
// companyheaderactions.test.tsx and companyheader.test.tsx; the bug this file
// pins lived one level up, in how CompanyScreen composes them, so a
// leaf-component test with a hand-supplied prop would have exercised the fix,
// not the defect.

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

function render(ui: ReactNode) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return rtlRender(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <RecordShell>{ui}</RecordShell>
      </LocaleProvider>
    </QueryClientProvider>,
  );
}

async function openRecordMenu(
  user: ReturnType<typeof userEvent.setup>,
  testId: string,
): Promise<HTMLElement> {
  await waitFor(() =>
    expect(
      screen.getByRole("button", { name: en["record.moreActions"] }),
    ).toBeTruthy(),
  );
  await user.click(
    screen.getByRole("button", { name: en["record.moreActions"] }),
  );
  await waitFor(() => expect(screen.getByTestId(testId)).toBeTruthy());
  return screen.getByTestId(testId);
}

// A live record this reader may not change: its own verbs are left out and the
// head says why. Distinct from the archived case, whose verbs stay, refused.
describe("CompanyScreen — a live record that is not the viewer's to change", () => {
  it.each([
    ["a writing role", ["read", "update"], en["record.notYoursToChange"]],
    ["a role that only reads", ["read"], en["record.roleReadsOnly"]],
  ] as const)(
    "leaves out edit/merge/archive/share for %s, and says why in the head",
    async (_role, actions, sentence) => {
      const user = userEvent.setup();
      const notMine = {
        ...company,
        owner_id: "u-someone-else",
        writable: false,
      };
      stubFetch(async (url) => {
        if (url.includes("/me")) {
          return jsonResponse(meFixture({ allow: { company: actions } }));
        }
        if (url.includes("/activities")) {
          return jsonResponse({ data: [] });
        }
        return jsonResponse(notMine);
      });
      render(<CompanyScreen id="o-1" />);

      await openRecordMenu(user, "company-full-history");
      for (const verb of ["archive-record", "share-record", "merge-record"]) {
        expect(screen.queryByTestId(verb)).toBeNull();
      }
      // The head's View only chip says why for every verb left out, and the
      // Focus card says it where the work would be.
      const said = await screen.findAllByText(sentence);
      expect(said.map((one) => one.className).toSorted(stable)).toEqual([
        "focus-card-statement",
        "sr-only",
      ]);
      expect(said.find((one) => one.className === "sr-only")).toHaveProperty(
        "parentElement.className",
        "record-split-pills",
      );
    },
  );
});
