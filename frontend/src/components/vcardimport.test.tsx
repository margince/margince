// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  act,
  cleanup,
  fireEvent,
  render as rtlRender,
  screen,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { LocaleProvider } from "../i18n";
import { en } from "../i18n/en";
import { ACCEPTED_ATTACHMENT_EXTENSIONS } from "../lib/attachmentupload";
import { meFixture, seedWriter } from "../testing/mefixture";
import { UnsavedGuard, useHasUnsavedChanges } from "./unsaved";
import { CompanyVCardImport, VCardImportDrawer } from "./vcardimport";
import { CARD_PHOTO_EXTENSIONS, isCardPhoto } from "./vcardimport.files";

// The drawer's flow: the pick, the wait, the answer and the way out. The
// report's own rows are held in vcardimport.report.test.tsx.

function jsonResponse(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

function render(ui: ReactNode, seeded = true) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  });
  if (seeded) {
    seedWriter(client);
  }
  return {
    client,
    ...rtlRender(
      <QueryClientProvider client={client}>
        <LocaleProvider initial="en">{ui}</LocaleProvider>
      </QueryClientProvider>,
    ),
  };
}

function drawer(companyId?: string, onClose = () => {}) {
  return <VCardImportDrawer open onClose={onClose} companyId={companyId} />;
}

const VCARD = new File(
  ["BEGIN:VCARD\nVERSION:3.0\nFN:Ada Lovelace\nEND:VCARD"],
  "cards.vcf",
  { type: "text/vcard" },
);

function fileInput(): HTMLInputElement {
  const input = screen
    .getByTestId("vcard-import-file")
    .querySelector("input[type=file]");
  if (!(input instanceof HTMLInputElement)) {
    throw new Error("the drawer rendered no file input");
  }
  return input;
}

// The drawer reads /me first; the call that matters is the import's.
function importCall(spy: ReturnType<typeof vi.fn>): [string, RequestInit] {
  const call = spy.mock.calls.find(
    ([url]) => typeof url === "string" && url.startsWith("/v1/contacts/"),
  );
  if (!call) {
    throw new Error("the drawer sent no import");
  }
  return [call[0], call[1]];
}

function answering(body: unknown, status = 200) {
  const spy = vi.fn(
    async (_url: string, _init: RequestInit): Promise<Response> =>
      jsonResponse(body, status),
  );
  vi.stubGlobal("fetch", spy);
  return spy;
}

function UnsavedProbe() {
  return (
    <output data-testid="unsaved">
      {useHasUnsavedChanges() ? "dirty" : "clean"}
    </output>
  );
}

beforeEach(() => {
  vi.restoreAllMocks();
});
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  window.location.hash = "";
});

describe("the vCard import drawer", () => {
  it("opens on its title, with both ways in described", () => {
    render(drawer());
    const title = screen.getByRole("heading", {
      name: en["vcardImport.title"],
    });
    expect(title).toHaveFocus();
    const ways = screen.getByRole("list", { name: en["vcardImport.ways"] });
    expect(ways).toHaveTextContent(en["vcardImport.way.vcardBadge"]);
    expect(ways).toHaveTextContent(en["vcardImport.way.photoBody"]);
  });

  it("accepts vCards and photos in the picker, and not HEIC", () => {
    render(drawer());
    const input = fileInput();
    expect(input).toHaveAttribute("accept", expect.stringContaining(".vcf"));
    expect(input).toHaveAttribute(
      "accept",
      expect.stringContaining("image/jpeg"),
    );
    expect(input).not.toHaveAttribute(
      "accept",
      expect.stringMatching(/heic|heif/i),
    );
  });

  it("sends the file as the part the endpoint takes", async () => {
    const user = userEvent.setup();
    const fetchSpy = answering({ results: [], staged_for_review: 0 });
    render(drawer());

    await user.upload(fileInput(), VCARD);

    expect(await screen.findByText(/No cards in this file/)).toBeVisible();
    const [url, init] = importCall(fetchSpy);
    expect(url).toBe("/v1/contacts/vcard-import");
    expect(init.method).toBe("POST");
    const body = init.body;
    if (!(body instanceof FormData)) {
      throw new Error("the import sent something other than a multipart body");
    }
    expect(body.get("file")).toBeInstanceOf(File);
  });

  it("sends a photo to the card photo endpoint", async () => {
    const user = userEvent.setup();
    const fetchSpy = answering({
      results: [{ index: 0, full_name: "Ada Lovelace", outcome: "proposed" }],
      staged_for_review: 1,
    });
    render(drawer());

    await user.upload(
      fileInput(),
      new File(["jpeg"], "cards.jpg", { type: "image/jpeg" }),
    );

    expect(
      await screen.findByText(en["vcardImport.outcome.proposed"]),
    ).toBeVisible();
    expect(importCall(fetchSpy)[0]).toBe("/v1/contacts/card-photos");
  });

  // Leaving does not stop the write, so the guard holds while leaving would
  // lose the report of it.
  it("withdraws the file field and guards the drawer while an import runs", async () => {
    const user = userEvent.setup();
    let answer: (response: Response) => void = () => {};
    vi.stubGlobal(
      "fetch",
      vi.fn(
        () =>
          new Promise<Response>((resolve) => {
            answer = resolve;
          }),
      ),
    );
    render(
      <UnsavedGuard address="#/contacts/import" onKeep={() => {}}>
        {() => (
          <>
            {drawer()}
            <UnsavedProbe />
          </>
        )}
      </UnsavedGuard>,
    );
    expect(screen.getByTestId("unsaved")).toHaveTextContent("clean");

    await user.upload(fileInput(), VCARD);
    expect(
      await screen.findByText(
        en["vcardImport.readingFile"].replace("{name}", "cards.vcf"),
      ),
    ).toBeVisible();
    expect(screen.queryByTestId("vcard-import-file")).toBeNull();
    expect(screen.getByTestId("unsaved")).toHaveTextContent("dirty");

    answer(jsonResponse({ results: [], staged_for_review: 0 }));
    expect(await screen.findByText(/No cards in this file/)).toBeVisible();
    expect(screen.getByTestId("unsaved")).toHaveTextContent("clean");
  });

  it("shows the photo being read beside the notice", async () => {
    const user = userEvent.setup();
    vi.stubGlobal(
      "fetch",
      vi.fn(() => new Promise<Response>(() => undefined)),
    );
    render(drawer());

    await user.upload(
      fileInput(),
      new File(["jpeg"], "desk.jpg", { type: "image/jpeg" }),
    );

    expect(
      await screen.findByRole("img", { name: "Card photo: desk.jpg" }),
    ).toBeInTheDocument();
    expect(screen.getByText(en["vcardImport.readingPhoto"])).toBeVisible();
  });

  it("shows a refused file as a refusal, not as an empty success", async () => {
    const user = userEvent.setup();
    answering(
      {
        title: "Unprocessable Entity",
        detail: "card 2 could not be read",
        status: 422,
      },
      422,
    );
    render(drawer());

    await user.upload(fileInput(), VCARD);

    const failure = await screen.findByTestId("vcard-import-error");
    expect(failure).toHaveTextContent(en["vcardImport.failed"]);
    expect(failure).toHaveFocus();
    expect(screen.queryByTestId("vcard-import-report")).not.toBeInTheDocument();
    expect(fileInput()).toBeInTheDocument();
  });

  it("shows a refused photo beside its failure", async () => {
    const user = userEvent.setup();
    answering({ title: "Unprocessable Entity", status: 422 }, 422);
    render(drawer());

    await user.upload(
      fileInput(),
      new File(["jpeg"], "desk.jpg", { type: "image/jpeg" }),
    );

    await screen.findByTestId("vcard-import-error");
    expect(
      screen.getByRole("img", { name: "Card photo: desk.jpg" }),
    ).toBeInTheDocument();
  });

  it("lands the reader on the report's counts and announces them", async () => {
    const user = userEvent.setup();
    answering({
      results: [
        { index: 0, full_name: "Ada Lovelace", outcome: "created" },
        { index: 1, full_name: "Grace Hopper", outcome: "updated" },
      ],
      staged_for_review: 0,
    });
    render(drawer());
    await user.upload(fileInput(), VCARD);

    const summary = await screen.findByTestId("vcard-import-summary");
    expect(document.activeElement).toBe(summary);
    expect(summary).toHaveAttribute("role", "status");
    expect(summary).toHaveTextContent("2 cards");
    expect(summary).toHaveTextContent("1 added");
  });

  it("lands the reader on a file that held no card, with the field still under it", async () => {
    const user = userEvent.setup();
    answering({ results: [], staged_for_review: 0 });
    render(drawer());
    await user.upload(fileInput(), VCARD);

    const none = await screen.findByTestId("vcard-import-none");
    expect(none).toHaveFocus();
    expect(fileInput()).toBeInTheDocument();
  });

  it("starts the next import from an empty field and puts focus on it", async () => {
    const user = userEvent.setup();
    answering({
      results: [{ index: 0, full_name: "Ada Lovelace", outcome: "created" }],
      staged_for_review: 0,
    });
    render(drawer());
    await user.upload(fileInput(), VCARD);
    expect(await screen.findByTestId("vcard-import-report")).toBeVisible();
    expect(screen.queryByTestId("vcard-import-file")).toBeNull();

    await user.click(screen.getByTestId("vcard-import-next"));

    expect(screen.queryByTestId("vcard-import-report")).not.toBeInTheDocument();
    expect(screen.queryByTestId("vcard-import-next")).toBeNull();
    expect(fileInput()).toHaveFocus();
  });

  it("closes on Done, the one primary verb once cards were imported", async () => {
    const user = userEvent.setup();
    const onClose = vi.fn();
    answering({
      results: [{ index: 0, full_name: "Ada Lovelace", outcome: "created" }],
      staged_for_review: 0,
    });
    render(drawer(undefined, onClose));
    // The corner control and Escape close an idle drawer; it has no foot.
    expect(document.querySelector(".drawer-foot")).toBeNull();

    await user.upload(fileInput(), VCARD);
    await user.click(
      await screen.findByRole("button", { name: en["vcardImport.done"] }),
    );

    expect(onClose).toHaveBeenCalledTimes(1);
  });

  it("offers only Close when nothing was imported", async () => {
    const user = userEvent.setup();
    answering({ results: [], staged_for_review: 0 });
    render(drawer());
    await user.upload(fileInput(), VCARD);
    await screen.findByTestId("vcard-import-none");

    const foot = document.querySelector(".drawer-foot");
    if (!(foot instanceof HTMLElement)) {
      throw new Error("the answered drawer has no foot");
    }
    expect(within(foot).getAllByRole("button")).toHaveLength(1);
    expect(
      within(foot).getByRole("button", { name: en["common.close"] }),
    ).not.toHaveClass("btn-primary");
  });

  // A file picked is sent at once, so no field shows before the seat's access
  // is read.
  it("offers no file field while the seat's access is on its way", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(() => new Promise<Response>(() => undefined)),
    );
    render(drawer(), false);

    await screen.findByRole("heading", { name: en["vcardImport.title"] });
    expect(screen.queryByTestId("vcard-import-file")).toBeNull();
  });

  it("shows a refused seat why, and no file field", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () =>
        jsonResponse(meFixture({ allow: { contact: ["read"] } })),
      ),
    );
    render(drawer(), false);

    expect(await screen.findByText(en["record.roleReadsOnly"])).toBeVisible();
    expect(document.querySelector("input[type=file]")).toBeNull();
  });

  // Only the file field gives way to a later refusal: a sent import keeps its report.
  it("keeps the report of a sent import when the seat loses the right", async () => {
    const user = userEvent.setup();
    answering({
      results: [{ index: 0, full_name: "Ada Lovelace", outcome: "created" }],
      staged_for_review: 0,
    });
    const { client } = render(drawer());
    await user.upload(fileInput(), VCARD);
    expect(await screen.findByTestId("vcard-import-report")).toBeVisible();

    act(() => {
      client.setQueryData(["me"], meFixture({ allow: { contact: ["read"] } }));
    });
    expect(await screen.findByText(en["record.roleReadsOnly"])).toBeVisible();
    expect(screen.getByTestId("vcard-import-report")).toBeVisible();
  });
});

describe("the drawer for one company", () => {
  it("names the company and sends it with the vCard", async () => {
    const user = userEvent.setup();
    const fetchSpy = answering({ results: [], staged_for_review: 0 });
    render(drawer("co-acme"));
    expect(screen.getByTestId("vcard-import-company")).toHaveTextContent(
      en["vcardImport.forCompany"],
    );

    await user.upload(fileInput(), VCARD);

    await screen.findByText(/No cards in this file/);
    expect(importCall(fetchSpy)[0]).toBe(
      "/v1/contacts/vcard-import?company_id=co-acme",
    );
  });

  it("says before the pick that a photo files under no company, and where it goes", () => {
    render(drawer("co-acme"));
    const ways = screen.getByRole("list", { name: en["vcardImport.ways"] });
    expect(ways).toHaveTextContent(en["vcardImport.way.photoCompany"]);
    expect(
      within(ways).getByRole("link", {
        name: en["vcardImport.way.photoCompanyLink"],
      }),
    ).toHaveAttribute("href", expect.stringMatching(/#\/contacts\/import$/));
  });

  it("takes vCards only in the picker", () => {
    render(drawer("co-acme"));
    expect(fileInput().accept).toBe(".vcf,text/vcard");
    expect(screen.getByText(en["vcardImport.dropVcard"])).toBeVisible();
    expect(screen.getByText(en["vcardImport.acceptsVcard"])).toBeVisible();
  });

  // A dropped file passes no picker filter.
  it("sends a dropped card photo nowhere, because it files under no company", async () => {
    const fetchSpy = answering({ results: [], staged_for_review: 0 });
    render(drawer("co-acme"));

    fireEvent.drop(fileInput(), {
      dataTransfer: {
        files: [new File(["x"], "card.jpg", { type: "image/jpeg" })],
      },
    });

    expect(
      await screen.findByTestId("vcard-import-photo-refused"),
    ).toHaveTextContent(en["vcardImport.companyPhoto"]);
    expect(screen.getByTestId("vcard-import-photo-refused")).toHaveFocus();
    expect(fileInput()).toBeInTheDocument();
    expect(
      fetchSpy.mock.calls.some(
        ([url]) => typeof url === "string" && url.startsWith("/v1/contacts/"),
      ),
    ).toBe(false);
  });
});

describe("the import verb on a company's Contacts tab", () => {
  it("opens the drawer in place, naming the company", async () => {
    const user = userEvent.setup();
    answering({ results: [], staged_for_review: 0 });
    window.location.hash = "#/companies/co-acme/contacts";
    render(<CompanyVCardImport companyId="co-acme" />);

    await user.click(screen.getByTestId("vcard-import"));

    const dialog = await screen.findByRole("dialog");
    expect(
      within(dialog).getByTestId("vcard-import-company"),
    ).toBeInTheDocument();
    expect(window.location.hash).toBe("#/companies/co-acme/contacts");
  });

  it("refuses the verb for a seat that may not write contacts", async () => {
    const user = userEvent.setup();
    vi.stubGlobal(
      "fetch",
      vi.fn(async () =>
        jsonResponse(meFixture({ allow: { contact: ["read"] } })),
      ),
    );
    render(<CompanyVCardImport companyId="co-acme" />, false);

    expect(await screen.findByText(en["record.roleReadsOnly"])).toBeVisible();
    await user.click(screen.getByTestId("vcard-import"));
    expect(screen.queryByRole("dialog")).toBeNull();
  });
});

describe("isCardPhoto", () => {
  it("tells a photo from a vCard by type or by extension", () => {
    expect(isCardPhoto(new File([""], "a.vcf", { type: "text/vcard" }))).toBe(
      false,
    );
    expect(isCardPhoto(new File([""], "a.jpg", { type: "image/jpeg" }))).toBe(
      true,
    );
    // A HEIC dragged in still goes to the photo endpoint, which says to save it
    // as JPEG or PNG. It often carries no content type at all.
    expect(isCardPhoto(new File([""], "IMG_1.HEIC", { type: "" }))).toBe(true);
  });

  it("only offers photo types the attachment mirror accepts", () => {
    for (const extension of CARD_PHOTO_EXTENSIONS) {
      expect(ACCEPTED_ATTACHMENT_EXTENSIONS).toContain(extension);
    }
  });
});
