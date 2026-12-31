/** @vitest-environment happy-dom */
import { cleanup, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { SignatureHtml } from "../../components/signaturehtml";
import { PageSaveBar, SavePageProvider } from "../../design-system/savepage";
import { translate } from "../../i18n";
import { en as englishCopy } from "../../i18n/en";
import { meFixture } from "../../testing/mefixture";
import { jsonResponse, render } from "../../testing/settings.testkit";
import { steppedClock } from "../../testing/steppedclock";
import { SignatureTemplateCard } from "./signaturetemplatecard";

// A workspace signature template: an admin writes the layout once, and it draws
// every member's signature.

type Call = { url: string; method: string; body: unknown };

const RENDERED = "<p><b>Ada Lovelace</b><br>Head of Sales</p>";
const LOGO_URL = "/v1/companies/c1/logo";

function backend(calls: Call[]) {
  return vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
    const request = input instanceof Request ? input : null;
    const url = String(request ? request.url : input);
    const method = request ? request.method : (init?.method ?? "GET");
    const raw = request ? await request.text() : String(init?.body ?? "");
    calls.push({ url, method, body: raw ? JSON.parse(raw) : undefined });
    if (url.endsWith("/v1/me")) {
      return jsonResponse({
        ...meFixture({ allow: { installation_settings: ["read", "update"] } }),
        installation_brand: { display_name: "Company A", logo_url: LOGO_URL },
      });
    }
    if (url.endsWith(LOGO_URL)) {
      return new Response(new Blob(["logo"], { type: "image/png" }));
    }
    if (url.includes("/emails:sign-off")) {
      return jsonResponse({
        text: "Ada Lovelace",
        html: RENDERED,
        kind: "template",
      });
    }
    if (url.includes("/email-signature-template")) {
      return jsonResponse({ template: "<p><b>{name}</b><br>{title}</p>" });
    }
    return jsonResponse({});
  });
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

function TemplatePage() {
  return (
    <SavePageProvider>
      <SignatureTemplateCard />
      <PageSaveBar />
    </SavePageProvider>
  );
}

describe("the template card", () => {
  it("saves the admin's layout through the page's save bar, in one PUT", async () => {
    const user = steppedClock();
    const calls: Call[] = [];
    vi.stubGlobal("fetch", backend(calls));
    render(<TemplatePage />);

    const box = await screen.findByRole("textbox", {
      name: englishCopy["signatureTemplate.label"],
    });
    await user.type(box, " Gradion");
    // The preview asks for the layout as typed, before it is saved.
    await waitFor(() =>
      expect(
        calls.some(
          (c) =>
            c.url.endsWith("/emails:sign-off") &&
            JSON.stringify(c.body).includes("{title}</p> Gradion"),
        ),
      ).toBe(true),
    );
    await user.click(screen.getByRole("button", { name: "Save" }));
    await waitFor(() =>
      expect(
        calls.filter(
          (c) =>
            c.method === "PUT" && c.url.endsWith("/email-signature-template"),
        ),
      ).toEqual([
        expect.objectContaining({
          body: { template: "<p><b>{name}</b><br>{title}</p> Gradion" },
        }),
      ]),
    );
  });

  it("holds a typed layout as an unsaved change, and Discard puts the saved one back", async () => {
    const user = userEvent.setup();
    const calls: Call[] = [];
    vi.stubGlobal("fetch", backend(calls));
    render(<TemplatePage />);

    const box = await screen.findByRole("textbox", {
      name: englishCopy["signatureTemplate.label"],
    });
    expect(screen.queryByRole("button", { name: "Save" })).toBeNull();
    await user.type(box, " Gradion");
    expect(
      await screen.findByText(englishCopy["saveBar.unsaved"]),
    ).toBeTruthy();
    await user.click(screen.getByRole("button", { name: "Discard" }));

    expect((box as HTMLTextAreaElement).value).toBe(
      "<p><b>{name}</b><br>{title}</p>",
    );
    expect(screen.queryByRole("button", { name: "Save" })).toBeNull();
    expect(calls.some((c) => c.method === "PUT")).toBe(false);
  });
});

describe("a rendered signature", () => {
  it("shows the embedded logo from the workspace logo's bytes", async () => {
    vi.stubGlobal("fetch", backend([]));
    render(
      <SignatureHtml
        html='<p><img src="cid:signature-logo@margince" alt="" width="150">Ada</p>'
        title="Signature preview"
      />,
    );
    const frame = await screen.findByTitle(
      translate("en", "settings.signaturePreview"),
    );
    await waitFor(() =>
      expect(frame.getAttribute("srcdoc")).toContain(
        'src="data:image/png;base64,',
      ),
    );
    expect(frame.getAttribute("srcdoc")).not.toContain("cid:");
  });
});
