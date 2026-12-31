// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { cleanup, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { useToast } from "../../design-system/toast";
import { en as englishCopy } from "../../i18n/en";
import { NO_SIGNATURE } from "../../testing/emailsignature.fixtures";
import { meFixture } from "../../testing/mefixture";
import { jsonResponse, render } from "../../testing/settings.testkit";
import { steppedClock } from "../../testing/steppedclock";
import { SignatureSettingRow } from "./settingssignaturerow";

type Call = { url: string; method: string; body: unknown };

function backend(calls: Call[], templateActive: boolean) {
  return vi.fn(async (request: Request) => {
    const { url, method } = request;
    const raw = await request.text();
    calls.push({ url, method, body: raw ? JSON.parse(raw) : undefined });
    if (url.endsWith("/v1/me")) {
      return jsonResponse(meFixture());
    }
    if (url.includes("/me/email-signature")) {
      return jsonResponse({
        ...NO_SIGNATURE,
        title: "Head of Sales",
        template_active: templateActive,
      });
    }
    if (url.includes("/emails:sign-off")) {
      return jsonResponse({
        text: "Ada Lovelace",
        html: "<p><b>Ada Lovelace</b><br>Head of Sales</p>",
        kind: "template",
      });
    }
    return jsonResponse({});
  });
}

function Row() {
  return <SignatureSettingRow toast={useToast()} />;
}

async function loadedEdit() {
  const edit = await screen.findByRole<HTMLButtonElement>("button", {
    name: englishCopy["settings.signatureEdit"],
  });
  await waitFor(() => expect(edit.disabled).toBe(false));
  return edit;
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe("a member under a workspace template", () => {
  it("fills in title and phone instead of writing a signature, and sees it rendered", async () => {
    const user = steppedClock();
    const calls: Call[] = [];
    vi.stubGlobal("fetch", backend(calls, true));
    render(<Row />);

    await user.click(await loadedEdit());
    const dialog = await screen.findByRole("dialog");
    const boxes = within(dialog).getAllByRole<HTMLInputElement>("textbox");
    expect(boxes.map((box) => box.labels?.[0]?.textContent)).toEqual([
      englishCopy["settings.signatureTitle"],
      englishCopy["settings.signaturePhone"],
    ]);
    expect(
      await within(dialog).findByTitle(
        englishCopy["settings.signaturePreview"],
      ),
    ).toBeTruthy();
    await user.type(
      within(dialog).getByRole("textbox", {
        name: englishCopy["settings.signaturePhone"],
      }),
      "+49 30 1234",
    );
    await user.click(within(dialog).getByRole("button", { name: "Save" }));

    await waitFor(() =>
      expect(
        calls.some(
          (c) =>
            c.method === "PUT" &&
            c.url.endsWith("/me/email-signature") &&
            JSON.stringify(c.body) ===
              JSON.stringify({ body: "", phone: "+49 30 1234" }),
        ),
      ).toBe(true),
    );
  });

  it("keeps the plain signature box when the workspace has no template", async () => {
    const user = steppedClock();
    vi.stubGlobal("fetch", backend([], false));
    render(<Row />);
    await user.click(await loadedEdit());
    expect(
      await screen.findByRole("textbox", {
        name: englishCopy["settings.signatureLabel"],
      }),
    ).toBeTruthy();
  });
});
