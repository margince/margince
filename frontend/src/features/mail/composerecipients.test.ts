/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import type { components } from "../../api/schema";
import { UTC_ZONE } from "../../format/timezone";
import { view } from "../../testing/contactpage.testkit";
import { recipientSuggestions } from "./composerecipients";

type Contact = components["schemas"]["Contact"];
type User = components["schemas"]["User"];

function aroundContact(
  overrides: Partial<Contact> & Pick<Contact, "id">,
): Contact {
  return {
    full_name: "Cole League",
    source: "manual",
    captured_by: "human:u-1",
    created_at: "2026-08-15T09:00:00Z",
    updated_at: "2026-08-15T09:00:00Z",
    ...overrides,
  };
}

function member(overrides: Partial<User>): User {
  return {
    id: "u-1",
    email: "sofia@gradion.test",
    display_name: "Sofia Keller",
    timezone: UTC_ZONE,
    status: "active",
    is_agent: false,
    ...overrides,
  };
}

describe("recipientSuggestions", () => {
  it("offers workspace members apart from the record's own contacts", () => {
    const offered = recipientSuggestions({
      contact: view,
      colleagues: [member({})],
    });
    expect(offered.contacts.map((row) => row.value)).toEqual([
      "dana@brandt.example",
    ]);
    expect(offered.colleagues.map((row) => row.label)).toEqual([
      "Sofia Keller",
    ]);
  });

  it("never offers the sender", () => {
    const offered = recipientSuggestions({
      colleagues: [
        member({}),
        member({ id: "u-2", email: "tom@gradion.test" }),
      ],
      senderAddress: "sofia@gradion.test",
    });
    expect(offered.colleagues.map((row) => row.value)).toEqual([
      "tom@gradion.test",
    ]);
  });

  it("never offers the sender's own address, even on a contact", () => {
    const offered = recipientSuggestions({
      contact: view,
      colleagues: [member({ email: "DANA@brandt.example" })],
      senderAddress: "Dana@Brandt.example",
    });
    expect(offered.contacts).toEqual([]);
    expect(offered.colleagues).toEqual([]);
  });

  it("knows the sender without the roster, which can fail or come back partial", () => {
    const offered = recipientSuggestions({
      contact: view,
      senderAddress: "dana@brandt.example",
    });
    expect(offered.contacts).toEqual([]);
  });

  it("offers the contacts around the contact after the contact itself", () => {
    const offered = recipientSuggestions({
      contact: view,
      related: [
        aroundContact({
          id: "p-2",
          title: "Head of IT",
          primary_email: "cole@nordwand.example",
          employer: { company_id: "co-1", company_name: "Nordwand" },
        }),
        aroundContact({
          id: "p-3",
          full_name: "No Address",
          primary_email: null,
        }),
      ],
      colleagues: [member({})],
    });
    expect(offered.contacts.map((row) => row.value)).toEqual([
      "dana@brandt.example",
      "cole@nordwand.example",
    ]);
    expect(offered.contacts[1]?.card?.about).toBe("Head of IT · Nordwand");
  });

  it("leaves out agents and members who cannot read mail", () => {
    const offered = recipientSuggestions({
      colleagues: [
        member({ id: "a", email: "bot@gradion.test", is_agent: true }),
        member({ id: "s", email: "gone@gradion.test", status: "suspended" }),
        member({ id: "d", email: "left@gradion.test", status: "deactivated" }),
        member({ id: "i", email: "new@gradion.test", status: "invited" }),
      ],
    });
    expect(offered.colleagues.map((row) => row.value)).toEqual([
      "new@gradion.test",
    ]);
  });

  it("skips teams, which have no address", () => {
    const offered = recipientSuggestions({
      colleagues: [{ id: "t-1", name: "Sales" }, member({})],
    });
    expect(offered.colleagues.map((row) => row.value)).toEqual([
      "sofia@gradion.test",
    ]);
  });

  it("offers an address once when two members share it in any case", () => {
    const offered = recipientSuggestions({
      colleagues: [
        member({}),
        member({ id: "u-2", email: "Sofia@Gradion.test" }),
      ],
    });
    expect(offered.colleagues).toHaveLength(1);
  });

  it("leaves out an archived address of the record's contact", () => {
    const [live] = view.contact.emails ?? [];
    const offered = recipientSuggestions({
      contact: {
        ...view,
        contact: {
          ...view.contact,
          emails: [
            live,
            {
              ...live,
              id: "pe-2",
              email: "old@brandt.example",
              is_primary: false,
              archived_at: "2026-08-01T09:00:00Z",
            },
          ],
        },
      },
    });
    expect(offered.contacts.map((row) => row.value)).toEqual([
      "dana@brandt.example",
    ]);
  });
});
