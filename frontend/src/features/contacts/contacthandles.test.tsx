/** @vitest-environment happy-dom */
import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import "@testing-library/jest-dom/vitest";
import { afterEach, describe, expect, it } from "vitest";
import type { components } from "../../api/schema";
import { RecordDetails } from "../../design-system/recorddetails";
import { en } from "../../i18n/en";
import { view } from "../../testing/contactpage.testkit";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { useContactAboutSections } from "./contactdetails";

type Email = components["schemas"]["ContactEmail"];
type Phone = components["schemas"]["ContactPhone"];

afterEach(cleanup);

const stamp = { source: "manual", captured_by: "human:u-1" };
const email = (
  id: string,
  address: string,
  position: number,
  extra: Partial<Email> = {},
): Email => ({
  ...stamp,
  id,
  email: address,
  email_type: "work",
  is_primary: position === 0,
  position,
  ...extra,
});
const phone = (
  id: string,
  number: string,
  position: number,
  extra: Partial<Phone> = {},
): Phone => ({
  ...stamp,
  id,
  phone: number,
  phone_type: "work",
  is_primary: position === 0,
  position,
  ...extra,
});

function About({ page }: Readonly<{ page: typeof view }>) {
  return <RecordDetails sections={useContactAboutSections(page).sections} />;
}

function show(emails: Email[], phones: Phone[] = []) {
  installFetchStub({
    "GET /me": meRoute({ contact: ["read"] }, { seat: "full" }),
  });
  render(
    <StoryProviders>
      <About
        page={{
          ...view,
          contact: {
            ...view.contact,
            emails,
            phones,
            primary_email: emails[0]?.email ?? null,
          },
        }}
      />
    </StoryProviders>,
  );
}

const addresses = () =>
  screen.queryAllByRole("link", { name: /@brandt\.example$/ });

// The address lines in order, by accessible name: an address drawn in two
// halves reads whole.
function expectAddresses(want: readonly string[]) {
  const lines = addresses();
  expect(lines).toHaveLength(want.length);
  for (const [i, name] of want.entries()) {
    expect(lines[i]).toHaveAccessibleName(name);
  }
}

describe("a contact's addresses and numbers in the Reach group", () => {
  it("lists every live address with its kind", async () => {
    show([
      email("pe-1", "dana@brandt.example", 0),
      email("pe-2", "home@brandt.example", 1, { email_type: "personal" }),
    ]);
    await screen.findByText("home@brandt.example");
    expectAddresses(["dana@brandt.example", "home@brandt.example"]);
    expect(screen.getByText(en["field.emailPersonal"])).toBeInTheDocument();
  });

  it("never offers an archived address", async () => {
    show([
      email("pe-1", "dana@brandt.example", 0),
      email("pe-2", "old@brandt.example", 1, {
        archived_at: "2026-01-01T00:00:00Z",
      }),
    ]);
    await screen.findByText("dana@brandt.example");
    expect(screen.queryByText("old@brandt.example")).toBeNull();
  });

  it("folds four addresses to two until the reader opens them", async () => {
    const user = userEvent.setup();
    show(
      ["a", "b", "c", "d"].map((name, index) =>
        email(`pe-${name}`, `${name}@brandt.example`, index),
      ),
    );
    await screen.findByText("a@brandt.example");
    expectAddresses(["a@brandt.example", "b@brandt.example"]);
    await user.click(screen.getByRole("button", { name: "+2 more" }));
    expect(addresses()).toHaveLength(4);
    await user.click(
      screen.getByRole("button", { name: en["contact.handles.fewer"] }),
    );
    expect(addresses()).toHaveLength(2);
  });

  it("puts the primary number first, each with its kind", async () => {
    show(
      [email("pe-1", "dana@brandt.example", 0)],
      [
        phone("pp-1", "+493012345678", 0, { is_primary: false }),
        phone("pp-2", "+491701234567", 1, {
          is_primary: true,
          phone_type: "mobile",
        }),
      ],
    );
    await screen.findByText("+49 170 123 4567");
    const numbers = screen
      .getAllByRole("link", { name: /^\+49/ })
      .map((line) => line.textContent?.replaceAll("\u00a0", " "));
    expect(numbers).toEqual(["+49 170 123 4567", "+49 301 234 5678"]);
    expect(
      screen
        .getByText(en["field.phoneMobile"])
        .closest(".recorddetails-reachmeta"),
    ).not.toBeNull();
  });

  it("draws each address and number as a row of its own, named for a screen reader", async () => {
    show(
      [email("pe-1", "dana@brandt.example", 0)],
      [phone("pp-1", "+493012345678", 0)],
    );
    const address = await screen.findByRole("link", {
      name: "dana@brandt.example",
    });
    const row = address.closest(".recorddetails-reachrow");
    expect(row).not.toBeNull();
    expect(row).not.toContainElement(
      screen.getByRole("link", { name: "+49\u00a0301\u00a0234\u00a05678" }),
    );
    expect(screen.getByText(`${en["create.email"]}:`)).toHaveClass("sr-only");
    expect(
      screen.getByRole("heading", { name: en["record.reach.label"] }),
    ).toBeInTheDocument();
  });

  it("draws no row for a kind the contact lacks", async () => {
    show([], [phone("pp-1", "+493012345678", 0)]);
    await screen.findByRole("link", {
      name: "+49\u00a0301\u00a0234\u00a05678",
    });
    expect(screen.queryByText(`${en["create.email"]}:`)).toBeNull();
  });
});

describe("a contact's chat channels in the Reach group", () => {
  type Identity = NonNullable<
    components["schemas"]["Contact"]["channel_identities"]
  >[number];

  function showChats(identities: Identity[]) {
    installFetchStub({
      "GET /me": meRoute({ contact: ["read"] }, { seat: "full" }),
    });
    render(
      <StoryProviders>
        <About
          page={{
            ...view,
            contact: {
              ...view.contact,
              emails: [],
              phones: [phone("pp-1", "+84906520611", 0)],
              channel_identities: identities,
            },
          }}
        />
      </StoryProviders>,
    );
  }

  it("writes a WhatsApp number as the phone number it is", async () => {
    showChats([{ provider: "whatsapp", customer_id: "84906520611" }]);
    await screen.findByRole("link", { name: "+84\u00a0906\u00a0520\u00a0611" });
    expect(screen.getAllByText("+84 906 520 611")).toHaveLength(2);
    expect(screen.queryByText("84906520611")).toBeNull();
  });

  it("never offers a business-scoped id as a way to reach the contact", async () => {
    showChats([
      { provider: "whatsapp", customer_id: "84906520611" },
      {
        provider: "whatsapp",
        customer_id: "VN.1473427314327882",
        account_scope: "90071450001",
      },
      {
        provider: "zalo_oa",
        customer_id: "8807311",
        account_scope: "4318826401",
      },
    ]);
    await screen.findByRole("link", { name: "+84\u00a0906\u00a0520\u00a0611" });
    expect(screen.queryByText("VN.1473427314327882")).toBeNull();
    expect(screen.queryByText("8807311")).toBeNull();
    expect(screen.getAllByText("+84 906 520 611")).toHaveLength(2);
  });

  it("keeps a customer known only by username under that username", async () => {
    showChats([
      {
        provider: "whatsapp",
        customer_id: "VN.1473427314327882",
        account_scope: "90071450001",
        username: "demo_buyer",
      },
    ]);
    expect(await screen.findByText("@demo_buyer")).toBeInTheDocument();
  });
});
