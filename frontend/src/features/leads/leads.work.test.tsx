/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { QueryClient } from "@tanstack/react-query";
import { cleanup, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { meFixture } from "../../testing/mefixture";
import { LeadScreen } from "./leads";
import {
  jsonResponse,
  LEAD_GRANTS,
  lead,
  render,
  stubFetch,
} from "./leads.testkit";

// The lead page in German: worked from its own verbs, and promoted by a dialog
// that says what it will do before it does it.

const jonasAsContact = {
  id: "p-1",
  full_name: "Jonas Petersen",
  captured_by: "human:u-1",
  source: "manual",
  version: 1,
};

function renderLead() {
  window.location.hash = "#/leads/l-1";
  render(
    <LeadScreen id="l-1" />,
    new QueryClient({ defaultOptions: { queries: { retry: false } } }),
    "de",
  );
}

// A multipart upload is sent as a URL and a FormData body, not as a Request.
// So it is answered here, and every other request goes to the lead stub.
function catchUploads(): FormData[] {
  const uploads: FormData[] = [];
  const leadStub = globalThis.fetch;
  vi.stubGlobal(
    "fetch",
    async (input: RequestInfo | URL, init?: RequestInit) => {
      if (input instanceof Request) return leadStub(input);
      if (init?.body instanceof FormData) uploads.push(init.body);
      return jsonResponse({ id: "att-1" }, 201);
    },
  );
  return uploads;
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  window.location.hash = "";
});

describe("the lead page, in German", () => {
  it("logs a note against the lead itself, and files its attachment on the activity", async () => {
    const user = userEvent.setup();
    const posted: unknown[] = [];
    stubFetch(async (url, method, request) => {
      if (method === "POST" && url.endsWith("/v1/activities")) {
        posted.push(await request.json());
        return jsonResponse({ id: "act-new", kind: "note" }, 201);
      }
      // Filing a file on the activity it logs is an update of that activity.
      if (url.endsWith("/v1/me")) {
        return jsonResponse(
          meFixture({
            allow: { ...LEAD_GRANTS, activity: ["read", "create", "update"] },
          }),
        );
      }
      if (url.endsWith("/v1/installation/settings")) {
        return jsonResponse({ max_upload_bytes: 1_000_000 });
      }
      return url.endsWith("/v1/leads/l-1")
        ? jsonResponse(lead)
        : jsonResponse({ data: [], page: { next_cursor: null } });
    });
    const uploads = catchUploads();
    renderLead();

    await user.click(
      await screen.findByRole("button", { name: /Aktivität erfassen/ }),
    );
    await user.type(
      await screen.findByLabelText("Betreff *"),
      "Rückruf vereinbart",
    );
    await user.upload(
      await screen.findByLabelText("Dateien anhängen"),
      new File(["%PDF-1.4"], "preisliste.pdf", { type: "application/pdf" }),
    );
    await user.click(screen.getByRole("button", { name: "Erfassen" }));

    await waitFor(() => expect(uploads).toHaveLength(1));
    expect(posted).toEqual([
      expect.objectContaining({
        subject: "Rückruf vereinbart",
        links: [{ entity_type: "lead", entity_id: "l-1" }],
      }),
    ]);
    const [upload] = uploads;
    expect(upload.get("entity_type")).toBe("activity");
    expect(upload.get("entity_id")).toBe("act-new");
    const file = upload.get("file");
    expect(file instanceof File && file.name).toBe("preisliste.pdf");
  });

  it("says what qualifying will do and why, then stays on the lead and names the contact", async () => {
    const user = userEvent.setup();
    stubFetch(async (url, method) => {
      if (url.includes("/promote-preview")) {
        return jsonResponse({ outcome: "create" });
      }
      if (method === "POST" && url.includes("/leads/l-1/promote")) {
        return jsonResponse({
          contact: jonasAsContact,
          merged: false,
          lead_id: "l-1",
        });
      }
      return url.includes("/contacts/")
        ? jsonResponse(jonasAsContact)
        : jsonResponse(lead);
    });
    renderLead();

    await user.click(await screen.findByTestId("lead-qualify"));
    expect(
      await screen.findByText(
        "Das Qualifizieren erstellt einen neuen Kontakt.",
      ),
    ).toBeVisible();
    expect(screen.getByText("Grund: von dir qualifiziert.")).toBeVisible();
    await user.click(
      within(screen.getByRole("dialog")).getByRole("button", {
        name: /^Qualifizieren/,
      }),
    );

    expect(await screen.findByText(/ist jetzt ein Kontakt:/)).toBeVisible();
    expect(window.location.hash).toBe("#/leads/l-1");
  });
});
