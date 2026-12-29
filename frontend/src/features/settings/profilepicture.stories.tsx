// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, userEvent, waitFor, within } from "storybook/test";
import { en as englishCopy } from "../../i18n/en";
import { PORTRAIT } from "../../testing/seatphotos";
import { accountStory } from "./account-settings.stories";
import { ProfilePicture } from "./profilepicture";

// The profile card with the seat's picture in each of its states.
const meta: Meta<typeof ProfilePicture> = {
  title: "Settings/You/Account/Profile picture",
  component: ProfilePicture,
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj<typeof ProfilePicture>;

// The picture is written on pick, so these frames drive the real input.
function pickPicture(file: File) {
  return async ({ canvasElement }: { canvasElement: HTMLElement }) => {
    const page = within(canvasElement);
    await userEvent.upload(
      await page.findByLabelText(englishCopy["account.pictureLabel"], {
        selector: "input",
      }),
      file,
      { applyAccept: false },
    );
  };
}

const PICTURE = new File(["png"], "me.png", { type: "image/png" });

function problem(status: number, code: string) {
  return () =>
    new Response(JSON.stringify({ status, code }), {
      status,
      headers: { "content-type": "application/problem+json" },
    });
}

export const PictureUploaded: Story = {
  render: accountStory(["rep"], {}, { avatar_url: PORTRAIT }),
};

export const PictureUploadedPhone: Story = {
  ...PictureUploaded,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

export const PictureUploadedDark: Story = {
  ...PictureUploaded,
  globals: { theme: "dark" },
};

async function openEdit({ canvasElement }: { canvasElement: HTMLElement }) {
  await userEvent.click(
    await within(canvasElement).findByRole("button", {
      name: englishCopy["account.pictureEdit"],
    }),
  );
}

// The Edit menu over a stored picture: upload another, or remove it.
export const PictureMenuOpen: Story = {
  ...PictureUploaded,
  play: async (context) => {
    // state: the Edit menu opens only on a press, and no prop opens it
    await openEdit(context);
    await within(context.canvasElement.ownerDocument.body).findByRole(
      "button",
      {
        name: englishCopy["account.pictureRemove"],
      },
    );
  },
};

export const PictureMenuOpenDark: Story = {
  ...PictureMenuOpen,
  globals: { theme: "dark" },
};

export const PictureMenuOpenPhone: Story = {
  ...PictureMenuOpen,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

// Remove asks first.
export const PictureRemoveAsked: Story = {
  ...PictureUploaded,
  play: async (context) => {
    // state: the question opens only from the menu's Remove
    await openEdit(context);
    const page = within(context.canvasElement.ownerDocument.body);
    await userEvent.click(
      await page.findByRole("button", {
        name: englishCopy["account.pictureRemove"],
      }),
    );
    await page.findByRole("dialog", {
      name: englishCopy["account.pictureRemoveTitle"],
    });
  },
};

export const PictureRemoveAskedPhone: Story = {
  ...PictureRemoveAsked,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

// No picture yet: the initials, and one button that uploads.
export const PictureEmpty: Story = { render: accountStory(["rep"]) };

// The upload is still out: nothing takes a file and the button waits.
export const PictureUploading: Story = {
  render: accountStory(["rep"], {
    "POST /me/avatar": () => new Promise<Response>(() => undefined),
  }),
  play: async (context) => {
    // state: busy lasts only while a picked file's upload is out, and no arg picks one
    await pickPicture(PICTURE)(context);
    await waitFor(async () =>
      expect(
        await within(context.canvasElement).findByRole("button", {
          name: englishCopy["account.pictureAdd"],
        }),
      ).toHaveAttribute("aria-busy", "true"),
    );
  },
};

// Refused before it is sent: the size is checked in the browser first.
export const PictureTooLarge: Story = {
  render: accountStory(["rep"]),
  play: async (context) => {
    // state: the refusal answers only a picked file, and no arg picks one
    await pickPicture(
      new File([new Uint8Array(5 * 1024 * 1024 + 1)], "big.png", {
        type: "image/png",
      }),
    )(context);
    await within(context.canvasElement).findByText(
      englishCopy["account.pictureTooLarge"],
    );
  },
};

export const PictureWrongType: Story = {
  render: accountStory(["rep"]),
  play: async (context) => {
    // state: the refusal answers only a picked file, and no arg picks one
    await pickPicture(new File(["gif"], "me.gif", { type: "image/gif" }))(
      context,
    );
    await within(context.canvasElement).findByText(
      englishCopy["account.pictureWrongType"],
    );
  },
};

export const PictureWrongTypePhone: Story = {
  ...PictureWrongType,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

// An installation with no object store answers 501, and says so in words.
export const PictureNoStorage: Story = {
  render: accountStory(["rep"], {
    "POST /me/avatar": problem(501, "not_implemented"),
  }),
  play: async (context) => {
    // state: the 501 answers only an upload, and no arg sends one
    await pickPicture(PICTURE)(context);
    await within(context.canvasElement).findByText(
      englishCopy["account.pictureNoStorage"],
    );
  },
};

export const PictureLongName: Story = {
  render: accountStory(
    ["rep"],
    {},
    {
      display_name:
        "Maximiliane Alexandra von Hohenstein-Wittelsbach-Schwarzenberg",
      avatar_url: PORTRAIT,
    },
  ),
};

export const PictureLongNamePhone: Story = {
  ...PictureLongName,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};
