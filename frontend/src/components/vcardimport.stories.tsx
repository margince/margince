// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, userEvent, waitFor, within } from "storybook/test";
import { en } from "../i18n/en";
import { cardPhotoFile } from "../testing/cardphoto.fixture";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  type RouteMap,
  StoryProviders,
  visibleDialog,
} from "../testing/story-utils";
import { VCardImportDrawer } from "./vcardimport";

// The drawer from end to end. A report's own states are drawn row by row in
// vcardimport.report.stories.tsx; here each one is reached by a real upload.

const meta: Meta<typeof VCardImportDrawer> = {
  title: "Patterns/vCard import",
  component: VCardImportDrawer,
  parameters: { layout: "fullscreen" },
};
export default meta;

type Story = StoryObj<typeof VCardImportDrawer>;

const VCARD_ROUTE = "POST /contacts/vcard-import";
const PHOTO_ROUTE = "POST /contacts/card-photos";

const IMPORTER = meRoute({ contact: ["read", "create", "update"] });

function drawer(routes: RouteMap, companyId?: string, me = IMPORTER) {
  installFetchStub({ "GET /me": me, ...routes });
  return (
    <StoryProviders>
      <VCardImportDrawer open onClose={() => {}} companyId={companyId} />
    </StoryProviders>
  );
}

async function fileField() {
  const dialog = await visibleDialog();
  const holder = await within(dialog).findByTestId("vcard-import-file");
  const input = holder.querySelector("input[type=file]");
  if (!(input instanceof HTMLInputElement)) {
    throw new Error("the drawer drew no file input");
  }
  return { dialog, input };
}

async function upload(file: File) {
  const { dialog, input } = await fileField();
  await userEvent.upload(input, file);
  return dialog;
}

const VCARD = new File(["BEGIN:VCARD\nEND:VCARD"], "messe-2026.vcf", {
  type: "text/vcard",
});

const never = () => new Promise<Response>(() => undefined);

export const Idle: Story = { render: () => drawer({}) };

export const IdleForACompany: Story = {
  render: () => drawer({}, "01a04fdf-7a3c-75f6-bdf6-5f868ea3a7c0"),
};

export const IdleDark: Story = { ...Idle, globals: { theme: "dark" } };

export const IdlePhone: Story = {
  ...Idle,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

export const IdleGerman: Story = {
  render: () => {
    installFetchStub({ "GET /me": IMPORTER });
    return (
      <StoryProviders locale="de">
        <VCardImportDrawer open onClose={() => {}} />
      </StoryProviders>
    );
  },
};

export const ReadingAPhoto: Story = {
  render: () => drawer({ [PHOTO_ROUTE]: never }),
  play: async () => {
    // state: the reading is the wait after an upload, so no arg reaches it
    const dialog = await upload(cardPhotoFile());
    const photo = await within(dialog).findByRole("img");
    await waitFor(() => expect(photo).toBeVisible());
  },
};

export const ReadingAVCard: Story = {
  render: () => drawer({ [VCARD_ROUTE]: never }),
  play: async () => {
    // state: the reading is the wait after an upload, so no arg reaches it
    const dialog = await upload(VCARD);
    await within(dialog).findByText(/messe-2026\.vcf/);
  },
};

export const Report: Story = {
  render: () =>
    drawer({
      [VCARD_ROUTE]: () =>
        jsonResponse({
          results: [
            {
              index: 0,
              full_name: "Ada Lovelace",
              outcome: "created",
              contact_id: "01a04fdf-7a3c-75f6-bdf6-5f868ea3a701",
              fields: [
                { field: "name", value: "Ada Lovelace", action: "imported" },
                { field: "phone", value: "+49301234567", action: "imported" },
                { field: "mobile_phone", action: "not_in_card" },
              ],
            },
            {
              index: 1,
              full_name: "Grace Hopper",
              outcome: "updated",
              contact_id: "01a04fdf-7a3c-75f6-bdf6-5f868ea3a702",
              fields: [
                { field: "title", value: "Rear Admiral", action: "replaced" },
                { field: "company_name", value: "Navy", action: "kept" },
              ],
            },
            {
              index: 2,
              full_name: "Alan Turing",
              outcome: "needs_review",
              contact_id: "01a04fdf-7a3c-75f6-bdf6-5f868ea3a703",
            },
          ],
          staged_for_review: 1,
        }),
    }),
  play: async () => {
    // state: the report answers only an uploaded file, so no arg reaches it
    const dialog = await upload(VCARD);
    const report = await within(dialog).findByTestId("vcard-import-report");
    await waitFor(() => expect(report).toBeVisible());
    await expect(
      within(dialog).getByTestId("vcard-import-summary"),
    ).toHaveFocus();
  },
};

export const ReportDark: Story = { ...Report, globals: { theme: "dark" } };

export const ReportPhone: Story = {
  ...Report,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

export const NoCards: Story = {
  render: () =>
    drawer({
      [VCARD_ROUTE]: () => jsonResponse({ results: [], staged_for_review: 0 }),
    }),
  play: async () => {
    // state: the answer comes only after an upload, so no arg reaches it
    const dialog = await upload(VCARD);
    await within(dialog).findByText(/No cards in this file/);
  },
};

// A card the parser could not read fails the whole request. A skipped card
// would drop a contact with no line saying so.
export const ImportFailed: Story = {
  render: () =>
    drawer({
      [VCARD_ROUTE]: () =>
        jsonResponse(
          {
            title: "Unprocessable Entity",
            detail: "Card 2 could not be read.",
            status: 422,
          },
          422,
        ),
    }),
  play: async () => {
    // state: the refusal answers only an uploaded file, so no arg reaches it
    const dialog = await upload(VCARD);
    const error = await within(dialog).findByTestId("vcard-import-error");
    await waitFor(() => expect(error).toBeVisible());
    await expect(within(dialog).getByTestId("vcard-import-file")).toBeVisible();
  },
};

export const PhotoFailed: Story = {
  render: () =>
    drawer({
      [PHOTO_ROUTE]: () =>
        jsonResponse(
          {
            title: "Unprocessable Entity",
            detail:
              "Send a JPEG, PNG, GIF or WebP photo. Export or save HEIC photos as JPEG or PNG first.",
            status: 422,
          },
          422,
        ),
    }),
  play: async () => {
    // state: the refusal answers only an uploaded photo, so no arg reaches it
    const dialog = await upload(cardPhotoFile());
    await within(dialog).findByTestId("vcard-import-error");
    await expect(within(dialog).getByRole("img")).toBeVisible();
  },
};

export const PhotoFormatNotCarried: Story = {
  render: () =>
    drawer({
      [PHOTO_ROUTE]: () =>
        jsonResponse(
          {
            title: "Unprocessable Entity",
            status: 422,
            code: "validation_error",
            detail: "the server's own words",
            details: {
              errors: [
                {
                  field: "file",
                  code: "format_not_carried",
                  message: "the server's own words",
                },
              ],
            },
          },
          422,
        ),
    }),
  play: async () => {
    // state: the refusal answers only an uploaded photo, so no arg reaches it
    const dialog = await upload(cardPhotoFile());
    const words = await within(dialog).findByText(
      en["vcardImport.photoRefused.formatNotCarried"],
    );
    await waitFor(() => expect(words).toBeVisible());
    await expect(within(dialog).getByRole("img")).toBeVisible();
  },
};

export const PhotoForACompany: Story = {
  render: () => drawer({}, "01a04fdf-7a3c-75f6-bdf6-5f868ea3a7c0"),
  play: async () => {
    // state: the refusal answers only a dropped photo, so no arg reaches it
    const { dialog, input } = await fileField();
    // The picker takes vCards only here; a drop passes no filter.
    const dropped = new DataTransfer();
    dropped.items.add(cardPhotoFile());
    input.dispatchEvent(
      new DragEvent("drop", {
        bubbles: true,
        cancelable: true,
        dataTransfer: dropped,
      }),
    );
    await within(dialog).findByTestId("vcard-import-photo-refused");
    await expect(within(dialog).getByTestId("vcard-import-file")).toBeVisible();
  },
};

export const RefusedSeat: Story = {
  render: () =>
    drawer({}, undefined, meRoute({ contact: ["read"] }, { roles: ["rep"] })),
};
