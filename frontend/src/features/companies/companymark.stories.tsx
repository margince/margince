// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, userEvent, waitFor, within } from "storybook/test";
import type { components } from "../../api/schema";
import { en as englishCopy } from "../../i18n/en";
import { installFetchStub, StoryProviders } from "../../testing/story-utils";
import { CompanyMark } from "./companymark";

// The installation's own face, first on the company page: the two marks it can
// wear, the monogram when it wears neither, and the read-only panel.

type CompanyProfile = components["schemas"]["CompanyProfile"];

const COMPANY = "00000000-0000-4000-8000-000000000010";

const WITHOUT_MARK: CompanyProfile = {
  company_id: COMPANY,
  display_name: "Brandt Automotive GmbH",
};

// Data-URI stand-ins, because Storybook serves no object store. The shapes are
// the case: a 4:1 wordmark in the wide tile, a 1:1 badge in the square one.
const WORDMARK =
  "data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 700 200'%3E%3Crect width='700' height='200' fill='white'/%3E%3Ctext x='350' y='125' text-anchor='middle' font-family='sans-serif' font-size='92' font-weight='700' fill='%23ff6500'%3EGRADION%3C/text%3E%3C/svg%3E";
const BADGE =
  "data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 200 200'%3E%3Crect width='200' height='200' rx='36' fill='%23ff6500'/%3E%3Ctext x='100' y='142' text-anchor='middle' font-family='sans-serif' font-size='128' font-weight='700' fill='white'%3EG%3C/text%3E%3C/svg%3E";

const BOTH: CompanyProfile = {
  ...WITHOUT_MARK,
  logo_url: WORDMARK,
  logo_icon_url: BADGE,
};

const meta = {
  title: "Settings/Company/Company profile/Brand",
  component: CompanyMark,
  parameters: { layout: "padded" },
  render: (args) => (
    <StoryProviders>
      <CompanyMark {...args} />
    </StoryProviders>
  ),
} satisfies Meta<typeof CompanyMark>;
export default meta;

type Story = StoryObj<typeof meta>;

// Two empty tiles in their own shapes, each with the initials inside it.
export const NoMarkYet: Story = {
  args: { profile: WITHOUT_MARK, canEdit: true },
};

// The ordinary case for an installation whose website read resolved a logo: the
// wide tile filled, the square one still empty.
export const WideMarkOnly: Story = {
  args: { profile: { ...WITHOUT_MARK, logo_url: WORDMARK }, canEdit: true },
};

export const BothMarks: Story = {
  args: { profile: BOTH, canEdit: true },
};

// Every derived colour follows the dark token lift, so a tile can read on light
// and lose contrast on dark with no test noticing.
export const BothMarksDark: Story = {
  ...BothMarks,
  globals: { theme: "dark" },
};

// At 390px the pair stacks, each mark at its own size.
export const BothMarksPhone: Story = {
  ...BothMarks,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

// The wide logo's Edit menu, open over a stored mark.
export const WideLogoMenuOpen: Story = {
  ...BothMarks,
  play: async ({ canvasElement }) => {
    // state: the menu opens from the Edit pill, which no prop presses
    await userEvent.click(
      within(canvasElement).getByRole("button", {
        name: englishCopy["settings.companyMarkEditWide"],
      }),
    );
    await within(canvasElement.ownerDocument.body).findByRole("button", {
      name: englishCopy["settings.companyMarkRemoveWide"],
    });
  },
};

export const WideLogoMenuOpenDark: Story = {
  ...WideLogoMenuOpen,
  globals: { theme: "dark" },
};

// An upload still out: that slot's Edit pill waits, the other stays free.
export const SquareIconUploading: Story = {
  args: { profile: WITHOUT_MARK, canEdit: true },
  render: (args) => {
    installFetchStub({
      "POST /company/logo/icon": () => new Promise<Response>(() => undefined),
    });
    return (
      <StoryProviders>
        <CompanyMark {...args} />
      </StoryProviders>
    );
  },
  play: async ({ canvasElement }) => {
    // state: the upload goes in flight from choosing a file, which no prop does
    const region = await within(canvasElement).findByRole("region", {
      name: "Square icon",
    });
    const tile = region.querySelector<HTMLInputElement>("input[type=file]");
    if (tile === null) {
      throw new Error("the square icon tile takes no file");
    }
    await userEvent.upload(
      tile,
      new File(["png"], "icon.png", { type: "image/png" }),
    );
    await waitFor(() =>
      expect(region.querySelector("[aria-busy=true]")).not.toBeNull(),
    );
  },
};

// Read-only: the marks are facts about the company, so they are still shown.
// The Edit pills and the drop target go; the profile card below says why.
export const NotYoursToChange: Story = {
  args: { profile: BOTH, canEdit: false },
};

const UNSUPPORTED = {
  type: "about:blank",
  title: "Unsupported media type",
  status: 415,
  code: "unsupported_media_type",
  detail:
    "the upload is not an image this server can read; PNG, JPEG, GIF, WebP, ICO and SVG work",
};

const SVG_TEXT = {
  type: "about:blank",
  title: "Unprocessable Entity",
  status: 422,
  code: "svg_text_not_outlined",
  detail:
    "the SVG draws its words as text, which this server cannot render; convert the text to outlines in your design tool, or upload a PNG",
};

const SVG_NOT_DRAWABLE = {
  type: "about:blank",
  title: "Unprocessable Entity",
  status: 422,
  code: "svg_not_drawable",
  detail:
    "the SVG has parts this server cannot draw, such as embedded images; export it as a PNG",
};

function refuseUploads(
  problem: typeof UNSUPPORTED | typeof SVG_TEXT | typeof SVG_NOT_DRAWABLE,
  ...paths: string[]
) {
  const refuse = () =>
    new Response(JSON.stringify(problem), {
      status: problem.status,
      headers: { "content-type": "application/problem+json" },
    });
  installFetchStub(
    Object.fromEntries(paths.map((path) => [`POST ${path}`, refuse])),
  );
}

async function refuseUpload(canvasElement: HTMLElement, slotName: string) {
  const region = await within(canvasElement).findByRole("region", {
    name: slotName,
  });
  const tile = region.querySelector<HTMLInputElement>("input[type=file]");
  if (tile === null) {
    throw new Error(`the ${slotName} tile takes no file`);
  }
  await userEvent.upload(
    tile,
    new File(["not an image"], "mark.png", { type: "image/png" }),
  );
}

// The server judges an image: the picker filters on media type only. The
// refusal sits below the tiles, so the pair stays on one row.
export const TheServerRefusesTheWideLogo: Story = {
  args: { profile: WITHOUT_MARK, canEdit: true },
  render: (args) => {
    refuseUploads(UNSUPPORTED, "/company/logo");
    return (
      <StoryProviders>
        <CompanyMark {...args} />
      </StoryProviders>
    );
  },
  play: async ({ canvasElement }) => {
    // state: the refusal comes back from choosing a file, which no prop does
    await refuseUpload(canvasElement, "Wide logo");
    await within(canvasElement).findByText(
      englishCopy["settings.companyMarkUploadFailedWide"],
    );
  },
};

export const TheServerRefusesTheSquareIcon: Story = {
  ...TheServerRefusesTheWideLogo,
  render: (args) => {
    refuseUploads(UNSUPPORTED, "/company/logo/icon");
    return (
      <StoryProviders>
        <CompanyMark {...args} />
      </StoryProviders>
    );
  },
  play: async ({ canvasElement }) => {
    // state: the refusal comes back from choosing a file, which no prop does
    await refuseUpload(canvasElement, "Square icon");
    await within(canvasElement).findByText(
      englishCopy["settings.companyMarkUploadFailedIcon"],
    );
  },
};

export const TheServerRefusesBothImages: Story = {
  ...TheServerRefusesTheWideLogo,
  render: (args) => {
    refuseUploads(UNSUPPORTED, "/company/logo", "/company/logo/icon");
    return (
      <StoryProviders>
        <CompanyMark {...args} />
      </StoryProviders>
    );
  },
  play: async ({ canvasElement }) => {
    // state: the refusal comes back from choosing a file, which no prop does
    await refuseUpload(canvasElement, "Square icon");
    await refuseUpload(canvasElement, "Wide logo");
    await within(canvasElement).findByText(
      englishCopy["settings.companyMarkUploadFailedWide"],
    );
    await within(canvasElement).findByText(
      englishCopy["settings.companyMarkUploadFailedIcon"],
    );
  },
};

export const TheServerRefusesBothImagesPhone: Story = {
  ...TheServerRefusesBothImages,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

// The sentence tells the admin how to fix the file.
export const TheServerRefusesAnSvgWithLiveText: Story = {
  ...TheServerRefusesTheWideLogo,
  render: (args) => {
    refuseUploads(SVG_TEXT, "/company/logo");
    return (
      <StoryProviders>
        <CompanyMark {...args} />
      </StoryProviders>
    );
  },
  play: async ({ canvasElement }) => {
    // state: the refusal comes back from choosing a file, which no prop does
    await refuseUpload(canvasElement, "Wide logo");
    await within(canvasElement).findByText(
      englishCopy["settings.companyMarkSvgText"],
    );
  },
};

export const TheServerRefusesAnSvgWithLiveTextPhone: Story = {
  ...TheServerRefusesAnSvgWithLiveText,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

export const TheServerRefusesAnSvgItCannotDraw: Story = {
  ...TheServerRefusesTheWideLogo,
  render: (args) => {
    refuseUploads(SVG_NOT_DRAWABLE, "/company/logo");
    return (
      <StoryProviders>
        <CompanyMark {...args} />
      </StoryProviders>
    );
  },
  play: async ({ canvasElement }) => {
    // state: the refusal comes back from choosing a file, which no prop does
    await refuseUpload(canvasElement, "Wide logo");
    await within(canvasElement).findByText(
      englishCopy["settings.companyMarkSvgNotDrawable"],
    );
  },
};
