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
  prefill,
} from "./onboarding";
import { CompanyStep } from "./onboarding-company-form";
import {
  draftWithLegalEntity,
  draftWithSoleLegalEntity,
} from "./onboarding-conversation/company-proposal";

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
  open = true,
}: Readonly<{
  read: CompanySiteRead;
  /** Shut, the form is unmounted and the draft lives on, as in the review. */
  open?: boolean;
  initialDraft?: CompanyDraft;
  initialKeys?: readonly string[];
  onKeys?: (keys: string[]) => void;
}>) {
  const [draft, setDraft] = useState(initialDraft);
  const [keys, setKeys] = useState([...initialKeys]);
  if (!open) {
    return null;
  }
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

  const NAME = "Hafen GmbH";
  const PAGE = "https://hafen.test/impressum";
  const NUMBER_ONLY = {
    name: NAME,
    source_url: PAGE,
    register_number: "HRB 1",
  };
  const ADDRESS_ONLY = {
    name: NAME,
    source_url: PAGE,
    registered_address: "Am Wall 1",
  };
  const VAT_ONLY = { name: NAME, source_url: PAGE, vat_number: "DE 4" };
  const ALL_DETAILS = {
    name: NAME,
    source_url: PAGE,
    registered_address: "Hafenkai 3",
    register_number: "HRB 2",
    vat_number: "DE 5",
  };
  const SHARED = [NUMBER_ONLY, ADDRESS_ONLY, VAT_ONLY, ALL_DETAILS];
  const plateAt = (at: number) => {
    const plate = screen.getAllByRole("radio")[at];
    if (plate === undefined) {
      throw new Error(`the picker draws no plate ${at}`);
    }
    return plate;
  };
  const checkedPlates = () =>
    screen
      .getAllByRole("radio")
      .flatMap((radio, at) => (radio.matches(":checked") ? [at] : []));
  const fieldOf = (
    key: "legal_name" | "registered_address" | "register_number",
  ) =>
    screen.getByLabelText(translate("en", `ob.field.${key}`), { exact: false });

  const orders = (left: readonly number[]): number[][] =>
    left.length === 0
      ? [[]]
      : left.flatMap((first) =>
          orders(left.filter((one) => one !== first)).map((rest) => [
            first,
            ...rest,
          ]),
        );

  it.each(orders([0, 1, 2, 3]).map((order) => [order.join(" > "), order]))(
    "shows the last plate pressed at every step of %s",
    async (_, order) => {
      const user = userEvent.setup();
      picker(...SHARED);
      for (const at of order) {
        await user.click(plateAt(at));
        expect(checkedPlates()).toEqual([at]);
      }
    },
  );

  it("keeps the pick while its address and number are edited", async () => {
    const user = userEvent.setup();
    picker(...SHARED);
    await user.click(plateOf(/Am Wall 1/));

    await user.clear(fieldOf("registered_address"));
    await user.type(fieldOf("registered_address"), "Hafenkai 3");
    await user.type(fieldOf("register_number"), "HRB 2");

    expect(checkedPlates()).toEqual([1]);
  });

  it("drops the pick with its name, and gives the same plate back with it", async () => {
    const user = userEvent.setup();
    picker(...SHARED);
    await user.click(plateOf(/Am Wall 1/));

    await user.type(fieldOf("legal_name"), "x");
    expect(checkedPlates()).toEqual([]);

    await user.type(fieldOf("legal_name"), "{Backspace}");
    expect(checkedPlates()).toEqual([1]);
  });

  it("keeps the pick when a later read adds an entity before it", async () => {
    const user = userEvent.setup();
    const readOf = (...entities: CompanySiteReadLegalEntity[]) => ({
      ...siteRead(1),
      legal_entities: entities.map((entity) => ({ ...entity })),
    });
    const { rerender } = render(
      <LiveForm read={readOf(NUMBER_ONLY, ADDRESS_ONLY)} />,
    );
    // Both picks' values are in the draft, so only the memory tells them apart.
    await user.click(plateOf(/HRB 1/));
    await user.click(plateOf(/Am Wall 1/));

    rerender(
      <LocaleProvider initial="en">
        <LiveForm read={readOf(ALL_DETAILS, NUMBER_ONLY, ADDRESS_ONLY)} />
      </LocaleProvider>,
    );

    expect(checkedPlates()).toEqual([2]);
  });

  const reopened = (entities: CompanySiteReadLegalEntity[]) => {
    const form = (open: boolean) => (
      <LocaleProvider initial="en">
        <LiveForm
          read={{ ...siteRead(1), legal_entities: entities }}
          open={open}
        />
      </LocaleProvider>
    );
    const { rerender } = rtlRender(form(true));
    return () => {
      rerender(form(false));
      expect(screen.queryAllByRole("radio")).toHaveLength(0);
      rerender(form(true));
    };
  };

  it("keeps a pick whose address was corrected when the form is reopened", async () => {
    const user = userEvent.setup();
    const reopen = reopened([HAMBURG, BREMEN]);
    await user.click(plateOf(/Am Wall 1/));
    await user.type(fieldOf("registered_address"), "a");
    reopen();
    expect(checkedPlates()).toEqual([1]);
  });

  it("keeps a pick that printed a name alone when the form is reopened", async () => {
    const user = userEvent.setup();
    const reopen = reopened([
      ALL_DETAILS,
      { name: NAME, source_url: PAGE, evidence_snippet: "Hafen GmbH, Bremen" },
    ]);
    await user.click(plateAt(0));
    await user.click(plateAt(1));
    reopen();
    expect(checkedPlates()).toEqual([1]);
  });

  it("forgets the pick when a new read clears the values it wrote", () => {
    const picked = draftWithLegalEntity(EMPTY_DRAFT, ADDRESS_ONLY);
    const name = {
      field: "legal_name",
      value: NAME,
      evidence_snippet: NAME,
      source_kind: "url",
      source_url: PAGE,
      confidence: 0.9,
    } as const;
    render(
      <LiveForm
        read={{ ...siteRead(1), legal_entities: SHARED }}
        initialDraft={prefill(picked, [name])}
      />,
    );
    expect(checkedPlates()).toEqual([]);
  });

  it("does not count a sole entity's automatic fill as a pick", () => {
    const nameAlone = { name: NAME, source_url: PAGE };
    render(
      <LiveForm
        read={{ ...siteRead(1), legal_entities: [ALL_DETAILS, nameAlone] }}
        initialDraft={draftWithSoleLegalEntity(EMPTY_DRAFT, [nameAlone])}
      />,
    );
    expect(checkedPlates()).toEqual([]);
  });

  it("shows only the pressed one of two entities that print the same words", async () => {
    const user = userEvent.setup();
    picker(ADDRESS_ONLY, { ...ADDRESS_ONLY });
    await user.click(plateAt(1));
    expect(checkedPlates()).toEqual([1]);
  });

  it.each([
    ["the one its values match", { register_number: "HRB 2" }, [3]],
    [
      "none where two match",
      { register_number: "HRB 1", registered_address: "Am Wall 1" },
      [],
    ],
    ["none where nothing matches", { register_number: "HRB 9" }, []],
    [
      "none that contradicts another value",
      { register_number: "HRB 2", register_vat: "DE 9" },
      [],
    ],
    ["none for the name alone", {}, []],
  ])(
    "resumes a draft on %s, and a press still takes",
    async (_, held, plates) => {
      const user = userEvent.setup();
      render(
        <LiveForm
          read={{ ...siteRead(1), legal_entities: SHARED }}
          initialDraft={{
            ...EMPTY_DRAFT,
            values: { ...EMPTY_DRAFT.values, legal_name: NAME, ...held },
          }}
        />,
      );
      expect(checkedPlates()).toEqual(plates);

      await user.click(plateOf(/DE 4/));
      expect(checkedPlates()).toEqual([2]);
    },
  );

  it("reads a doubled space in a printed name as one", async () => {
    const user = userEvent.setup();
    const doubled = { ...ADDRESS_ONLY, name: "Hafen  GmbH" };
    render(
      <LiveForm
        read={{ ...siteRead(1), legal_entities: [HAMBURG, doubled] }}
        initialDraft={{
          ...EMPTY_DRAFT,
          values: { ...EMPTY_DRAFT.values, legal_name: NAME },
        }}
      />,
    );
    expect(checkedPlates()).toEqual([1]);

    await user.click(plateOf(/Hafenkai 3/));
    await user.click(plateOf(/Am Wall 1/));
    expect(checkedPlates()).toEqual([1]);
  });

  it("asks nothing when the notice names one entity", () => {
    picker(STUTTGART);
    expect(screen.queryAllByRole("radio")).toHaveLength(0);
  });
});
