// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, userEvent, waitFor, within } from "storybook/test";
import { en as englishCopy } from "../i18n/en";
import {
  emptyPage,
  installFetchStub,
  jsonResponse,
  meRoute,
  type RouteMap,
  StoryProviders,
} from "../testing/story-utils";
import type { HomeCompany } from "./contactformfields";
import { NewContactAction } from "./newcontact";

// The contact form, opened the way a reader opens it. The stub answers every
// company read with one company, so any work email prefills it.

const HOLDER_ID = "01930000-0000-7000-8000-0000000000o2";
const CAROL_ID = "01930000-0000-7000-8000-0000000000c7";

const NORDLICHT: HomeCompany = {
  id: HOLDER_ID,
  name: "Nordlicht Logistik AG",
  listKey: `company-contacts:${HOLDER_ID}`,
};

function form(
  options: Readonly<{
    company?: HomeCompany;
    holder?: string;
    listCreate?: { open: boolean };
    writes?: RouteMap;
  }> = {},
) {
  const holder = options.holder ?? "Nordlicht Logistik AG";
  return () => {
    installFetchStub({
      "GET /me": meRoute({ contact: ["read", "create"] }),
      "GET /companies/for-address": () =>
        jsonResponse({
          company: { company_id: HOLDER_ID, company_name: holder },
        }),
      "GET /companies": () =>
        jsonResponse({
          ...emptyPage,
          data: [{ id: HOLDER_ID, display_name: holder }],
        }),
      ...options.writes,
    });
    return (
      <StoryProviders>
        <NewContactAction
          company={options.company}
          listCreate={options.listCreate}
        />
      </StoryProviders>
    );
  };
}

// Neither write ever answers, so the form stays sending.
const neverAnswers: RouteMap = {
  "POST /contacts/quick-capture": () => new Promise<Response>(() => {}),
  "POST /contacts": () => new Promise<Response>(() => {}),
};

type Canvas = { canvasElement: HTMLElement };
type User = ReturnType<typeof userEvent.setup>;

async function openWith(user: User, { canvasElement }: Canvas) {
  await user.click(
    await within(canvasElement).findByRole("button", { name: /New contact/ }),
  );
  return within(await within(document.body).findByRole("dialog"));
}

async function typeIdentity(user: User, context: Canvas) {
  const dialog = await openWith(user, context);
  await user.type(await dialog.findByLabelText("Full name *"), "Dana Buyer");
  await user.type(dialog.getByLabelText("Job title"), "VP Finance");
  await user.type(
    dialog.getByRole("combobox", { name: "Company" }),
    "Brandt Automotive GmbH",
  );
  return dialog;
}

async function typeReachable(user: User, context: Canvas, email: string) {
  const dialog = await openWith(user, context);
  await user.type(await dialog.findByLabelText("Full name *"), "Dana Buyer");
  await user.type(dialog.getByRole("textbox", { name: "Email" }), email);
  return dialog;
}

const meta: Meta = {
  title: "Records/Contact create/New contact",
};
export default meta;

type Story = StoryObj;

export const Empty: Story = {
  render: form(),
  play: async (context: Canvas) => {
    // state: the form opens only on a press of New contact
    await openWith(userEvent.setup(), context);
  },
};

export const Typing: Story = {
  render: form(),
  play: async (context: Canvas) => {
    // state: the head fills only from what the reader types
    const dialog = await typeIdentity(userEvent.setup(), context);
    await expect(
      dialog.getByText("VP Finance · Brandt Automotive GmbH"),
    ).toBeVisible();
  },
};

export const TypingDark: Story = { ...Typing, globals: { theme: "dark" } };

export const TypingPhone: Story = {
  ...Typing,
  parameters: { layout: "fullscreen" },
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

export const LongNamePhone: Story = {
  render: form(),
  play: async (context: Canvas) => {
    // browser: layout, a long name wraps inside the drawer
    const user = userEvent.setup();
    const dialog = await openWith(user, context);
    await user.type(
      await dialog.findByLabelText("Full name *"),
      "Maximiliane Theodora von Hohenzollern-Sigmaringen-Wartenberg-Rothenfels",
    );
    const head = document.querySelector(".newcontact-identity");
    const drawer = head?.closest("[role=dialog]");
    if (!head || !drawer) throw new Error("the form has no head");
    await expect(head.scrollWidth).toBeLessThanOrEqual(head.clientWidth);
    await expect(head.getBoundingClientRect().right).toBeLessThanOrEqual(
      drawer.getBoundingClientRect().right,
    );
  },
  parameters: { layout: "fullscreen" },
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

export const ChannelGroupRefused: Story = {
  render: form(),
  play: async (context: Canvas) => {
    // state: the group's rule is said only once Create contact is pressed
    const user = userEvent.setup();
    const dialog = await openWith(user, context);
    await user.type(await dialog.findByLabelText("Full name *"), "Dana Buyer");
    await user.click(
      dialog.getByRole("button", { name: englishCopy["create.saveContact"] }),
    );
    await dialog.findByText(englishCopy["create.contactChannelRequired"]);
  },
};

export const ChannelGroupRefusedDark: Story = {
  ...ChannelGroupRefused,
  globals: { theme: "dark" },
};

export const EmptyRefused: Story = {
  render: form(),
  play: async (context: Canvas) => {
    // state: both refusals are said only once Create contact is pressed
    const user = userEvent.setup();
    const dialog = await openWith(user, context);
    await user.click(
      dialog.getByRole("button", { name: englishCopy["create.saveContact"] }),
    );
    await dialog.findByText(englishCopy["create.contactChannelRequired"]);
  },
};

export const MoreDetailsWithTwoEmails: Story = {
  render: form(),
  play: async (context: Canvas) => {
    // state: More details opens, and its rows are added, only on a press
    const user = userEvent.setup();
    const dialog = await typeReachable(user, context, "dana@brandt.example");
    await user.click(dialog.getByText(englishCopy["create.moreDetails"]));
    const add = dialog.getByRole("button", { name: "Add email" });
    await user.click(add);
    await user.click(add);
    const rows = dialog.getAllByLabelText("Email *");
    await user.type(rows[0] ?? add, "dana.private@example.test");
    await user.type(rows[1] ?? add, "dana@buyer.example");
  },
};

export const PrefilledFromWorkEmail: Story = {
  render: form(),
  play: async (context: Canvas) => {
    // state: the company is prefilled only after a work email is typed
    const dialog = await typeReachable(
      userEvent.setup(),
      context,
      "dana.buyer@nordlicht-logistik.de",
    );
    await dialog.findByText(englishCopy["create.companyPrefilled"]);
  },
};

export const LongCompanyNamePhone: Story = {
  ...PrefilledFromWorkEmail,
  render: form({
    holder:
      "Nordlicht Logistik und Lagerhaltung Gesellschaft mit beschränkter Haftung",
  }),
  parameters: { layout: "fullscreen" },
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

export const DuplicateOnEmail: Story = {
  render: form({
    writes: {
      "POST /contacts/quick-capture": () =>
        jsonResponse(
          {
            title: "Conflict",
            status: 409,
            code: "duplicate_email",
            detail: "email already in use",
            details: { existing_id: CAROL_ID },
          },
          409,
        ),
      [`GET /contacts/${CAROL_ID}`]: () =>
        jsonResponse({ id: CAROL_ID, full_name: "Carol Demo", version: 1 }),
    },
  }),
  play: async (context: Canvas) => {
    // state: the server's refusal arrives only after a save
    const user = userEvent.setup();
    const dialog = await typeReachable(user, context, "carol@demo.test");
    await user.click(
      dialog.getByRole("button", { name: englishCopy["create.saveContact"] }),
    );
    await dialog.findByRole("link", { name: "Open Carol Demo" });
  },
};

export const ServerFailure: Story = {
  render: form({
    writes: {
      "POST /contacts/quick-capture": () =>
        jsonResponse({ title: "Internal", status: 500 }, 500),
    },
  }),
  play: async (context: Canvas) => {
    // state: the failure arrives only after a save
    const user = userEvent.setup();
    const dialog = await typeReachable(user, context, "dana@brandt.example");
    await user.click(
      dialog.getByRole("button", { name: englishCopy["create.saveContact"] }),
    );
    await dialog.findByText(englishCopy["create.failedKept"]);
  },
};

export const KeySpentByAnEarlierPress: Story = {
  render: form({
    writes: {
      "POST /contacts/quick-capture": () =>
        jsonResponse(
          {
            title: "Conflict",
            status: 409,
            code: "idempotency_key_conflict",
            detail:
              "this idempotency key was already used with a different request",
          },
          409,
        ),
    },
  }),
  play: async (context: Canvas) => {
    // state: the refusal arrives only after a save
    const user = userEvent.setup();
    const dialog = await typeReachable(user, context, "dana@brandt.example");
    await user.click(
      dialog.getByRole("button", { name: englishCopy["create.saveContact"] }),
    );
    await dialog.findByText(englishCopy["contact.savedBefore.body"]);
  },
};

export const SavingContact: Story = {
  render: form({ writes: neverAnswers }),
  play: async (context: Canvas) => {
    // state: a save is out only after Create contact is pressed
    const user = userEvent.setup();
    const dialog = await typeReachable(user, context, "dana@brandt.example");
    const pressed = dialog.getByRole("button", {
      name: englishCopy["create.saveContact"],
    });
    await user.click(pressed);
    // The busy words describe the pressed verb; its name stays.
    await waitFor(() => expect(pressed).toHaveAttribute("aria-busy", "true"));
    await expect(pressed).toHaveAccessibleDescription(
      expect.stringContaining(englishCopy["create.saving"]),
    );
  },
};

export const SavingAnother: Story = {
  render: form({ writes: neverAnswers }),
  play: async (context: Canvas) => {
    // state: a save is out only after Create and add another is pressed
    const user = userEvent.setup();
    const dialog = await typeReachable(user, context, "dana@brandt.example");
    const pressed = dialog.getByRole("button", {
      name: englishCopy["create.saveAnother"],
    });
    await user.click(pressed);
    // The busy words describe the pressed verb; its name stays.
    await waitFor(() => expect(pressed).toHaveAttribute("aria-busy", "true"));
    await expect(pressed).toHaveAccessibleDescription(
      expect.stringContaining(englishCopy["create.saving"]),
    );
  },
};

// On a company's page the company is already chosen: the title names it and
// the box is left out.
export const OnCompanyPage: Story = {
  render: form({ company: NORDLICHT }),
  play: async (context: Canvas) => {
    // state: the form opens only on a press of its verb
    const user = userEvent.setup();
    const dialog = await openWith(user, context);
    await user.type(await dialog.findByLabelText("Full name *"), "Dana Buyer");
  },
};

// The Contacts list's own create: its address opens it, and its button names `C`.
export const OpenedByItsAddress: Story = {
  render: form({ listCreate: { open: true } }),
};
