// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";

import { cleanup, render as rtlRender, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { type ReactNode, useState } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { LocaleProvider, translate } from "../../i18n";
import type { CompanyDraft } from "./onboarding";
import {
  changeDraftField,
  EMPTY_DRAFT,
  MAX_SELECTED_FACTS,
} from "./onboarding";
import { CompanyStep } from "./onboarding-company-form";
import { draftWithLegalEntity } from "./onboarding-conversation/company-proposal";

type CompanySiteRead = components["schemas"]["CompanySiteRead"];

// Evidence-or-omit on the classic form: a grounded field shows the page's own
// words when the read captured them, and NOTHING when it did not. A chip drawn
// around an empty quote is the one failure this rule exists to prevent — it
// looks exactly like proof, and there is none behind it.

function render(ui: ReactNode) {
  return rtlRender(<LocaleProvider initial="en">{ui}</LocaleProvider>);
}

function groundedDraft(snippet: string | undefined): CompanyDraft {
  return {
    values: { ...EMPTY_DRAFT.values, legal_name: "Gradion Co., Ltd." },
    grounded: {
      legal_name: {
        field: "legal_name",
        value: "Gradion Co., Ltd.",
        evidence_snippet: snippet,
        source_kind: "url",
        source_url: "https://gradion.test/impressum",
      },
    },
    edited: new Set(),
  };
}

function siteRead(pagesRead: number): CompanySiteRead {
  return {
    id: "11111111-1111-4111-8111-111111111111",
    target_kind: "onboarding",
    root_url: "https://gradion.test",
    status: "ready",
    status_code: null,
    status_detail: null,
    next_attempt_at: null,
    pages_read: pagesRead,
    pages: [],
    profile_fields: [],
    facts: [],
    comparisons: [],
    contacts: [],
    warnings: [],
    draft_version: 1,
    proposal_hash: "hash",
    created_at: "2026-07-01T09:00:00Z",
    updated_at: "2026-07-01T09:05:00Z",
  };
}

function renderForm(
  snippet: string | undefined,
  read: CompanySiteRead | null = null,
) {
  render(
    <CompanyStep
      draft={groundedDraft(snippet)}
      setField={vi.fn()}
      onPickEntity={vi.fn()}
      read={read}
      missingRequired={[]}
      selectedFactKeys={[]}
      setSelectedFactKeys={vi.fn()}
      onFieldBlur={vi.fn()}
    />,
  );
}

// The grounding label is asserted through its catalog key, not the sentence
// the en catalog happens to hold today: the wording belongs to the catalog,
// and what these tests are about is that the label renders at all.
const groundingLabel = translate("en", "ob.readFromSite");

afterEach(cleanup);

describe("a grounded field's evidence chip", () => {
  it("shows the page's own words when the read captured them", () => {
    renderForm("Gradion Co., Ltd. · HRB 12345 B");

    expect(
      screen.getByText(/Gradion Co\., Ltd\. · HRB 12345 B/),
    ).toBeInTheDocument();
    expect(document.querySelectorAll(".evidence-chip")).toHaveLength(1);
  });

  it("draws no chip at all when the read captured no quote", () => {
    renderForm(undefined);

    expect(document.querySelectorAll(".evidence-chip")).toHaveLength(0);
    // The grounding itself is still real and still says so: only the quote it
    // does not have is withheld.
    expect(screen.getByText(groundingLabel)).toBeInTheDocument();
  });

  it("treats a quote of nothing but whitespace as no quote", () => {
    renderForm("   ");

    expect(document.querySelectorAll(".evidence-chip")).toHaveLength(0);
    expect(screen.getByText(groundingLabel)).toBeInTheDocument();
  });
});

describe("the origin line", () => {
  const tail = "Edit any value; unedited values keep their evidence.";
  it.each([
    [1, `Based on 1 public page. ${tail}`],
    [14, `Based on 14 public pages. ${tail}`],
  ])("counts the pages the read was grounded in (%i)", (pages, sentence) => {
    renderForm("Gradion Co., Ltd.", siteRead(pages));
    expect(screen.getByText(sentence, { exact: true })).toBeInTheDocument();
  });
});

type CompanySiteReadFact = components["schemas"]["CompanySiteReadFact"];
type CompanySiteReadLegalEntity =
  components["schemas"]["CompanySiteReadLegalEntity"];

/** The form with its two pickers wired the way the review act wires them. */
function LiveForm({
  read,
  initialDraft = EMPTY_DRAFT,
  initialKeys = [],
  onKeys = () => {},
}: Readonly<{
  read: CompanySiteRead;
  initialDraft?: CompanyDraft;
  initialKeys?: readonly string[];
  onKeys?: (keys: string[]) => void;
}>) {
  const [draft, setDraft] = useState(initialDraft);
  const [keys, setKeys] = useState([...initialKeys]);
  return (
    <CompanyStep
      draft={draft}
      setField={(field, value) =>
        setDraft(changeDraftField(draft, field, value))
      }
      onPickEntity={(entity) => setDraft(draftWithLegalEntity(draft, entity))}
      read={read}
      missingRequired={[]}
      selectedFactKeys={keys}
      setSelectedFactKeys={(next) => {
        setKeys(next);
        onKeys(next);
      }}
      onFieldBlur={vi.fn()}
    />
  );
}

function fact(
  field: CompanySiteReadFact["field"],
  key: string,
  value: string,
): CompanySiteReadFact {
  return {
    category: "offering",
    field,
    value_key: key,
    value,
    evidence_snippet: `The page says: ${value}.`,
    evidence_url: "https://gradion.test/about",
    confidence: 0.9,
  };
}

describe("the fact picker", () => {
  // The list opens from its summary; `hidden` reads it shut, so each test is
  // about the plates alone.
  const plate = (name: RegExp) =>
    screen.getByRole("checkbox", { name, hidden: true });

  it("reads the kind, the fact and its evidence as one answer in one group", () => {
    render(
      <LiveForm
        read={{
          ...siteRead(1),
          facts: [fact("service", "retrofit", "Line retrofits")],
        }}
      />,
    );

    const box = plate(/service.*Line retrofits.*The page says: Line retrofits/);
    expect(box).not.toBeChecked();
    expect(
      screen.getByRole("group", {
        name: translate("en", "ob.factsTitle"),
        hidden: true,
      }),
    ).toContainElement(box);
  });

  it("appends a pick and keeps the keys this read does not hold", async () => {
    const user = userEvent.setup();
    const onKeys = vi.fn();
    render(
      <LiveForm
        read={{
          ...siteRead(1),
          facts: [
            fact("service", "retrofit", "Line retrofits"),
            fact("product", "robot", "Weld robots"),
          ],
        }}
        initialKeys={["from-an-earlier-read", "robot"]}
        onKeys={onKeys}
      />,
    );

    await user.click(plate(/Line retrofits/));
    expect(onKeys).toHaveBeenLastCalledWith([
      "from-an-earlier-read",
      "robot",
      "retrofit",
    ]);

    await user.click(plate(/Weld robots/));
    expect(onKeys).toHaveBeenLastCalledWith([
      "from-an-earlier-read",
      "retrofit",
    ]);
  });

  it("refuses the unpicked facts at the cap, says why, and frees them again", async () => {
    const user = userEvent.setup();
    const facts = Array.from({ length: MAX_SELECTED_FACTS + 1 }, (_, index) =>
      fact("named_customer", `plant-${index}`, `Plant no. ${index};`),
    );
    const capNotice = translate("en", "ob.facts.capReached", {
      max: String(MAX_SELECTED_FACTS),
    });
    render(
      <LiveForm
        read={{ ...siteRead(1), facts }}
        initialKeys={facts
          .slice(0, MAX_SELECTED_FACTS)
          .map((one) => one.value_key)}
      />,
    );

    const unpicked = plate(new RegExp(`Plant no\\. ${MAX_SELECTED_FACTS};`));
    const picked = plate(/Plant no\. 0;/);
    expect(unpicked).toBeDisabled();
    expect(picked).toBeEnabled();
    expect(screen.getByText(capNotice)).toBeInTheDocument();

    await user.click(picked);
    expect(unpicked).toBeEnabled();
    expect(screen.queryByText(capNotice)).not.toBeInTheDocument();
  });
});

describe("the legal entity picker", () => {
  const STUTTGART: CompanySiteReadLegalEntity = {
    name: "Brandt GmbH",
    registered_address: "Werkstraße 14, Stuttgart",
    register_number: "HRB 21 447",
    vat_number: "DE 811 204 337",
    source_url: "https://brandt.test/impressum",
  };
  const HAMBURG: CompanySiteReadLegalEntity = {
    name: "Brandt GmbH",
    registered_address: "Hafenkai 3, Hamburg",
    register_number: "HRB 98 120",
    source_url: "https://brandt.test/hamburg/impressum",
  };
  const BREMEN: CompanySiteReadLegalEntity = {
    ...HAMBURG,
    registered_address: "Am Wall 1, Bremen",
  };
  const picker = (...entities: CompanySiteReadLegalEntity[]) =>
    render(<LiveForm read={{ ...siteRead(1), legal_entities: entities }} />);

  it("asks one question with nothing picked, and explains it on each answer", () => {
    picker(STUTTGART, HAMBURG);

    const question = screen.getByRole("group", {
      name: translate("en", "ob.legalTitle"),
    });
    const radios = screen.getAllByRole("radio");
    expect(radios).toHaveLength(2);
    for (const radio of radios) {
      expect(question).toContainElement(radio);
      expect(radio).not.toBeChecked();
      expect(radio).toHaveAccessibleDescription(translate("en", "ob.legalSub"));
    }
    expect(
      screen.getByRole("radio", {
        name: /Brandt GmbH.*Werkstraße 14, Stuttgart.*HRB 21 447.*DE 811 204 337/,
      }),
    ).toBeInTheDocument();
  });

  it.each([
    ["the first of a shared name", "Werkstraße 14, Stuttgart"],
    ["a second page's", "Hafenkai 3, Hamburg"],
    ["the same page's other address", "Am Wall 1, Bremen"],
  ])("picks %s entity and no other", async (_, address) => {
    const user = userEvent.setup();
    picker(STUTTGART, HAMBURG, BREMEN);

    const wanted = screen.getByRole("radio", { name: new RegExp(address) });
    await user.click(wanted);

    expect(wanted).toBeChecked();
    expect(
      screen.getByLabelText(translate("en", "ob.field.registered_address"), {
        exact: false,
      }),
    ).toHaveValue(address);
  });

  it("shows a resumed pick on its own plate, not on one sharing its name", () => {
    render(
      <LiveForm
        read={{ ...siteRead(1), legal_entities: [STUTTGART, HAMBURG] }}
        initialDraft={draftWithLegalEntity(EMPTY_DRAFT, STUTTGART)}
      />,
    );

    expect(screen.getByRole("radio", { name: /Werkstraße 14/ })).toBeChecked();
    expect(screen.getByRole("radio", { name: /Hafenkai 3/ })).not.toBeChecked();
  });

  const plateOf = (printed: RegExp) =>
    screen.getByRole("radio", { name: printed });

  it("keeps the pick on its plate while the reader corrects the address", async () => {
    const user = userEvent.setup();
    picker({ ...HAMBURG, register_number: "HRB 1" }, BREMEN);
    await user.click(plateOf(/Am Wall 1/));

    await user.type(
      screen.getByLabelText(translate("en", "ob.field.registered_address"), {
        exact: false,
      }),
      "a",
    );

    expect(plateOf(/Am Wall 1/)).toBeChecked();
    expect(plateOf(/Hafenkai 3/)).not.toBeChecked();
  });

  it("picks an entity that prints no address, first or after one that does", async () => {
    const user = userEvent.setup();
    picker(HAMBURG, {
      ...HAMBURG,
      registered_address: undefined,
      register_number: "HRB 3",
    });

    await user.click(plateOf(/HRB 3/));
    expect(plateOf(/HRB 3/)).toBeChecked();

    await user.click(plateOf(/Hafenkai 3/));
    await user.click(plateOf(/HRB 3/));
    expect(plateOf(/HRB 3/)).toBeChecked();
  });

  it("tells two entities without an address apart by their register numbers", async () => {
    const user = userEvent.setup();
    const bare = { ...HAMBURG, registered_address: undefined };
    picker(
      { ...bare, register_number: "HRB 1" },
      { ...bare, register_number: "HRB 2" },
    );

    await user.click(plateOf(/HRB 2/));
    expect(plateOf(/HRB 2/)).toBeChecked();
  });

  it("asks nothing when the notice names one entity", () => {
    picker(STUTTGART);
    expect(screen.queryAllByRole("radio")).toHaveLength(0);
  });
});
