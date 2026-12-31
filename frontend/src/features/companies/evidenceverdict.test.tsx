/** @vitest-environment happy-dom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  cleanup,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { LocaleProvider } from "../../i18n";
import { en } from "../../i18n/en";
import { readFact } from "../../testing/company.fixtures";
import {
  EvidenceVerdict,
  factClaim,
  profileFieldClaim,
  profileFieldsKey,
} from "./evidenceverdict";

// ADR-0085 gave a human two verbs over a machine's claim, and for a while
// nothing in the product could call either. These pin that the buttons reach
// the right endpoint with the right body — a confirm that quietly PATCHed, or a
// correction addressed by the wrong key, looks identical on screen.

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const COMPANY = "o-1";

// The version is what both verbs pin. A fixture without it models a row the
// server does not produce, and every read that offers a verdict now returns
// one — so a test that omitted it would prove the buttons work against a
// record shaped unlike the real one.
const field: components["schemas"]["CompanyProfileField"] = {
  field: "industry",
  value: "Fahrzeugbau",
  source: "site_read",
  captured_by: "agent:deepread",
  updated_at: "2026-08-01T09:00:00Z",
  version: 3,
};

// A different number from the profile field's, so a verb reaching for the wrong
// row's version fails here rather than passing on a coincidence.
const fact = readFact({
  category: "company",
  field: "phone",
  value: "+49 30 1234",
  value_key: "",
  version: 7,
});

// The calls the component made, so a test can assert the METHOD and the PATH
// rather than that something happened.
function recordCalls() {
  const calls: {
    method: string;
    path: string;
    body?: unknown;
    ifMatch: string | null;
  }[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (request: Request) => {
      // The viewer read the correct verb consults is not a verdict call.
      if (new URL(request.url).pathname.endsWith("/me")) {
        return new Response("{}", {
          status: 200,
          headers: { "content-type": "application/json" },
        });
      }
      calls.push({
        method: request.method,
        path: new URL(request.url).pathname,
        body: request.body ? await request.clone().json() : undefined,
        // Both verbs overwrite a row somebody else may have moved, so the
        // precondition is part of what each call IS — asserted here rather than
        // left to a reviewer to notice missing.
        ifMatch: request.headers.get("If-Match"),
      });
      return new Response("{}", {
        status: 200,
        headers: { "content-type": "application/json" },
      });
    }),
  );
  return calls;
}

// A server that refuses, answering the RFC-7807 body the contract declares.
function refuseWith(status: number, problem: Record<string, unknown>) {
  vi.stubGlobal(
    "fetch",
    vi.fn(
      async () =>
        new Response(JSON.stringify(problem), {
          status,
          headers: { "content-type": "application/problem+json" },
        }),
    ),
  );
}

function wrap(ui: ReactNode, roles?: string[]) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  });
  if (roles) {
    client.setQueryData(["me"], { roles });
  }
  return render(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">{ui}</LocaleProvider>
    </QueryClientProvider>,
  );
}

describe("a human's verdict on a machine's claim", () => {
  it("confirms a profile field without changing its value", async () => {
    const user = userEvent.setup();
    const calls = recordCalls();
    wrap(
      <EvidenceVerdict
        companyId={COMPANY}
        anchor={false}
        claim={profileFieldClaim(COMPANY, field)}
        canEdit
      />,
    );

    await user.click(screen.getByRole("button", { name: "Confirm" }));

    // POST to the confirm sub-path, with no body: a confirmation that carried a
    // value would be a correction wearing the wrong verb.
    await waitFor(() => expect(calls.length).toBe(1));
    expect(calls[0].method).toBe("POST");
    expect(calls[0].path).toBe(
      "/v1/companies/o-1/profile-fields/industry/confirm",
    );
    expect(calls[0].body).toBeUndefined();
    // A confirmation is a contact agreeing with a value they READ. Unpinned, it
    // stamps their name on whatever the row says by the time it lands — which
    // may be a correction they never saw.
    expect(calls[0].ifMatch).toBe("3");
  });

  it("corrects a profile field by sending the new value", async () => {
    const user = userEvent.setup();
    const calls = recordCalls();
    wrap(
      <EvidenceVerdict
        companyId={COMPANY}
        anchor={false}
        claim={profileFieldClaim(COMPANY, field)}
        canEdit
      />,
    );

    await user.click(screen.getByRole("button", { name: "Correct" }));
    const input = screen.getByRole("textbox", { name: /^Corrected value/ });
    await user.clear(input);
    await user.type(input, "Automotive");
    await user.click(screen.getByRole("button", { name: "Save" }));

    await waitFor(() => expect(calls.length).toBe(1));
    expect(calls[0].method).toBe("PATCH");
    expect(calls[0].path).toBe("/v1/companies/o-1/profile-fields/industry");
    expect(calls[0].body).toEqual({ value: "Automotive" });
    expect(calls[0].ifMatch).toBe("3");
  });

  it("says the corrected value is required when emptied, and sends nothing", async () => {
    const user = userEvent.setup();
    const calls = recordCalls();
    wrap(
      <EvidenceVerdict
        companyId={COMPANY}
        anchor={false}
        claim={profileFieldClaim(COMPANY, field)}
        canEdit
      />,
    );

    await user.click(screen.getByRole("button", { name: "Correct" }));
    const input = screen.getByRole("textbox", { name: /^Corrected value/ });
    await user.clear(input);
    await user.click(screen.getByRole("button", { name: "Save" }));

    expect(screen.getByText("Corrected value is required.")).toBeTruthy();
    expect(document.activeElement).toBe(input);
    expect(input.getAttribute("aria-invalid")).toBe("true");
    expect(calls).toHaveLength(0);
  });

  it("addresses a single-value fact by its bare-colon key", async () => {
    const user = userEvent.setup();
    const calls = recordCalls();
    wrap(
      <EvidenceVerdict
        companyId={COMPANY}
        anchor={false}
        claim={factClaim(COMPANY, fact)}
        canEdit
      />,
    );

    await user.click(screen.getByRole("button", { name: "Confirm" }));

    // `phone:` — the field, the separator, and an empty value_key. A key that
    // lost either half addresses a different row or none at all, and the server
    // answers 404 or 422 for what looks to the user like a working button.
    await waitFor(() => expect(calls.length).toBe(1));
    expect(calls[0].path).toBe("/v1/companies/o-1/facts/phone%3A/confirm");
  });

  // The three verbs on a fact row have to agree about whether a precondition
  // matters. Removal has always pinned; a confirm and a correction that did not
  // meant two readers ruling on one claim overwrote each other with no conflict
  // and no trace — the failure the version column exists to prevent.
  it("confirms a fact against the row it agrees with", async () => {
    const user = userEvent.setup();
    const calls = recordCalls();
    wrap(
      <EvidenceVerdict
        companyId={COMPANY}
        anchor={false}
        claim={factClaim(COMPANY, fact)}
        canEdit
      />,
    );

    await user.click(screen.getByRole("button", { name: "Confirm" }));

    await waitFor(() => expect(calls.length).toBe(1));
    expect(calls[0].ifMatch).toBe("7");
  });

  it("corrects a fact against the row it replaces", async () => {
    const user = userEvent.setup();
    const calls = recordCalls();
    wrap(
      <EvidenceVerdict
        companyId={COMPANY}
        anchor={false}
        claim={factClaim(COMPANY, fact)}
        canEdit
      />,
    );

    await user.click(screen.getByRole("button", { name: "Correct" }));
    const input = screen.getByRole("textbox", { name: /^Corrected value/ });
    await user.clear(input);
    await user.type(input, "+49 30 9999");
    await user.click(screen.getByRole("button", { name: "Save" }));

    await waitFor(() => expect(calls.length).toBe(1));
    expect(calls[0].method).toBe("PATCH");
    expect(calls[0].path).toBe("/v1/companies/o-1/facts/phone%3A");
    expect(calls[0].body).toEqual({ value: "+49 30 9999" });
    expect(calls[0].ifMatch).toBe("7");
  });

  // A guard, not a state a reader reaches: every read feeding this surface
  // selects `version`. If one ever stops, holding no version is holding no
  // claim about what the write overwrites, so the press sends nothing rather
  // than landing an unpinned write on an edit it never saw.
  it("sends no verdict on a fact that came back without a version", async () => {
    const user = userEvent.setup();
    const calls = recordCalls();
    wrap(
      <EvidenceVerdict
        companyId={COMPANY}
        anchor={false}
        claim={factClaim(COMPANY, { ...fact, version: undefined })}
        canEdit
      />,
    );

    await user.click(screen.getByRole("button", { name: "Confirm" }));

    await waitFor(() =>
      expect(screen.getByRole("alert").textContent).toBe(
        en["common.errorNoCause"],
      ),
    );
    expect(calls).toEqual([]);
  });

  // What the precondition buys, and the words it buys it in. The server states
  // this refusal as the bare sentinel below — `apperrors.ErrVersionSkew` is
  // spelled onto the wire verbatim — so a screen that passes the server's
  // detail through tells the loser of the race "version skew" and nothing more:
  // two words naming a concept no reader has met, and no way to act on it.
  it("tells the reader the row moved under them", async () => {
    const user = userEvent.setup();
    refuseWith(409, {
      type: "https://errors.gradion.com/version_skew",
      title: "Conflict",
      status: 409,
      code: "version_skew",
      detail: "version skew",
    });
    wrap(
      <EvidenceVerdict
        companyId={COMPANY}
        anchor={false}
        claim={factClaim(COMPANY, fact)}
        canEdit
      />,
    );

    await user.click(screen.getByRole("button", { name: "Confirm" }));

    await waitFor(() =>
      expect(screen.getByRole("alert").textContent).toBe(
        en["common.versionSkew"],
      ),
    );
  });

  // A refusal the server states only as a code carries no sentence for a
  // reader, and the raw Error message is the DEVELOPER's placeholder. The
  // catalog is where a reader's words live, so the translator has to reach the
  // refusal — the same path every other screen's error region takes.
  it("answers a refusal stated only as a code with catalog copy", async () => {
    const user = userEvent.setup();
    refuseWith(403, {
      type: "https://errors.gradion.com/permission_denied",
      title: "Forbidden",
      status: 403,
      code: "permission_denied",
    });
    wrap(
      <EvidenceVerdict
        companyId={COMPANY}
        anchor={false}
        claim={factClaim(COMPANY, fact)}
        canEdit
      />,
    );

    await user.click(screen.getByRole("button", { name: "Confirm" }));

    await waitFor(() => expect(screen.getByRole("alert")).toBeTruthy());
    expect(screen.getByRole("alert").textContent).toBe(
      en["common.permissionDenied"],
    );
  });

  it("shows a refused correction as the field's own error, keeping the draft", async () => {
    const user = userEvent.setup();
    refuseWith(409, {
      type: "https://errors.gradion.com/version_skew",
      title: "Conflict",
      status: 409,
      code: "version_skew",
      detail: "version skew",
    });
    wrap(
      <EvidenceVerdict
        companyId={COMPANY}
        anchor={false}
        claim={profileFieldClaim(COMPANY, field)}
        canEdit
      />,
    );

    await user.click(screen.getByRole("button", { name: "Correct" }));
    const input = screen.getByRole("textbox", { name: /^Corrected value/ });
    await user.clear(input);
    await user.type(input, "Automotive");
    await user.click(screen.getByRole("button", { name: "Save" }));

    const refusal = await screen.findByRole("alert");
    expect(refusal.tagName).toBe("P");
    expect(refusal.className).toBe("field-error");
    expect(refusal.parentElement?.contains(input)).toBe(true);
    expect(input.getAttribute("aria-invalid")).toBe("true");
    expect(input.getAttribute("aria-describedby")).toContain(refusal.id);
    expect(screen.getByDisplayValue("Automotive")).toBe(input);
  });

  it("does not carry an abandoned correction's refusal into the next one", async () => {
    const user = userEvent.setup();
    refuseWith(409, {
      type: "https://errors.gradion.com/version_skew",
      title: "Conflict",
      status: 409,
      code: "version_skew",
      detail: "version skew",
    });
    wrap(
      <EvidenceVerdict
        companyId={COMPANY}
        anchor={false}
        claim={profileFieldClaim(COMPANY, field)}
        canEdit
      />,
    );

    await user.click(screen.getByRole("button", { name: "Correct" }));
    await user.type(
      screen.getByRole("textbox", { name: /^Corrected value/ }),
      "x",
    );
    await user.click(screen.getByRole("button", { name: "Save" }));
    await screen.findByRole("alert");
    await user.click(screen.getByRole("button", { name: "Cancel" }));
    expect(screen.queryByRole("alert")).toBeNull();

    await user.click(screen.getByRole("button", { name: "Correct" }));
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("offers no verdict to a reader who cannot update the company", () => {
    wrap(
      <EvidenceVerdict
        companyId={COMPANY}
        anchor={false}
        claim={profileFieldClaim(COMPANY, field)}
        canEdit={false}
      />,
    );
    expect(screen.queryByRole("button", { name: "Confirm" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Correct" })).toBeNull();
  });

  it("says who stood behind a value rather than offering to confirm it again", () => {
    wrap(
      <EvidenceVerdict
        companyId={COMPANY}
        anchor={false}
        claim={profileFieldClaim(COMPANY, {
          ...field,
          source: "human",
          verified_at: "2026-08-02T09:00:00Z",
        })}
        canEdit
      />,
    );
    // A value a contact already stood behind is not a claim awaiting a verdict.
    expect(screen.queryByRole("button", { name: "Confirm" })).toBeNull();
    expect(screen.getByText(/Confirmed by a person/)).toBeTruthy();
  });

  it("says an agent set a value, and does not offer to confirm it again", () => {
    wrap(
      <EvidenceVerdict
        companyId={COMPANY}
        anchor={false}
        claim={profileFieldClaim(COMPANY, { ...field, source: "agent" })}
        canEdit
      />,
    );
    // An agent's correction is protected from the automatic refresh the way a
    // contact's is, so the reader is told why the value stopped moving. It is
    // attributed to the agent rather than to the human who granted the
    // passport, who never saw this value.
    expect(screen.getByText(/Set by an agent/)).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Confirm" })).toBeNull();
    expect(screen.queryByText(/Confirmed by a person/)).toBeNull();
  });
});

describe("the correction opens in a dialog", () => {
  it("names the field, shows the words it was read from, and closes once stored", async () => {
    const user = userEvent.setup();
    recordCalls();
    wrap(
      <EvidenceVerdict
        companyId={COMPANY}
        anchor={false}
        claim={profileFieldClaim(COMPANY, {
          ...field,
          evidence_snippet: "Wir bauen Fahrzeuge.",
        })}
        canEdit
      />,
    );

    await user.click(screen.getByRole("button", { name: "Correct" }));
    const dialog = screen.getByRole("dialog", {
      name: en["co.facts.correctTitle"].replace(
        "{kind}",
        en["co.profileField.industry"],
      ),
    });
    expect(within(dialog).getByText("Wir bauen Fahrzeuge.")).toBeTruthy();
    const input = within(dialog).getByRole("textbox");
    await user.clear(input);
    await user.type(input, "Automotive");
    await user.click(within(dialog).getByRole("button", { name: "Save" }));

    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  });
});

describe("a verdict while the claim behind it moves on", () => {
  const verdictOn = (claim: typeof field) => (
    <EvidenceVerdict
      companyId={COMPANY}
      anchor={false}
      claim={profileFieldClaim(COMPANY, claim)}
      canEdit
    />
  );

  function mountMoving(claim: typeof field) {
    const client = new QueryClient();
    const tree = (shown: typeof field) => (
      <QueryClientProvider client={client}>
        <LocaleProvider initial="en">{verdictOn(shown)}</LocaleProvider>
      </QueryClientProvider>
    );
    const view = render(tree(claim));
    return (next: typeof field) => view.rerender(tree(next));
  }

  it("saves a correction against the version it was opened on", async () => {
    const user = userEvent.setup();
    const calls = recordCalls();
    const move = mountMoving(field);
    await user.click(
      screen.getByRole("button", { name: en["evidence.correct"] }),
    );
    move({ ...field, value: "Automotive", version: 4 });
    await user.type(screen.getByRole("textbox"), " und Teile");
    await user.click(screen.getByRole("button", { name: en["record.save"] }));

    await waitFor(() => expect(calls.length).toBe(1));
    expect(calls[0].ifMatch).toBe("3");
    expect(calls[0].body).toEqual({ value: "Fahrzeugbau und Teile" });
  });

  it("keeps focus on the verdict once a confirm has taken its verbs away", async () => {
    const user = userEvent.setup();
    recordCalls();
    const move = mountMoving(field);
    await user.click(
      screen.getByRole("button", { name: en["evidence.confirm"] }),
    );
    move({ ...field, source: "human", verified_at: "2026-08-02T09:00:00Z" });
    const standing = await screen.findByText(
      new RegExp(en["evidence.confirmedAt"].replace("{when}", "")),
    );
    await waitFor(() =>
      expect(document.activeElement).toBe(standing.parentElement),
    );
  });

  it.each(["evidence.confirm", "evidence.correct"] as const)(
    "reads the claim again after a refused %s",
    async (verb) => {
      const user = userEvent.setup();
      refuseWith(409, { title: "Conflict", status: 409, code: "version_skew" });
      const client = new QueryClient();
      const key = profileFieldsKey(COMPANY);
      client.setQueryData(key, [field]);
      render(
        <QueryClientProvider client={client}>
          <LocaleProvider initial="en">{verdictOn(field)}</LocaleProvider>
        </QueryClientProvider>,
      );
      await user.click(screen.getByRole("button", { name: en[verb] }));
      if (verb === "evidence.correct") {
        await user.type(screen.getByRole("textbox"), " und Teile");
        await user.click(
          screen.getByRole("button", { name: en["record.save"] }),
        );
      }
      await waitFor(() =>
        expect(client.getQueryState(key)?.isInvalidated).toBe(true),
      );
    },
  );

  it("puts a refusal on a line of its own, outside the verbs", async () => {
    const user = userEvent.setup();
    refuseWith(409, {
      title: "Conflict",
      status: 409,
      code: "version_skew",
    });
    mountMoving(field);
    const confirm = screen.getByRole("button", {
      name: en["evidence.confirm"],
    });
    await user.click(confirm);
    const alert = await screen.findByRole("alert");
    expect(confirm.parentElement?.contains(alert)).toBe(false);
  });
});

describe("who may correct the installation's own name", () => {
  const name = { ...field, field: "display_name" as const };

  // The seat's roles come from the cached session read the rest of the app
  // shares, so seeding it states who is looking without a request.
  function asRoles(roles: string[]) {
    seatRoles = roles;
  }
  let seatRoles: string[] = [];

  it("offers a writer who is not an administrator Confirm but not Correct", async () => {
    asRoles(["rep"]);
    wrap(
      <EvidenceVerdict
        companyId={COMPANY}
        anchor
        claim={profileFieldClaim(COMPANY, name)}
        canEdit
      />,
      seatRoles,
    );
    expect(screen.getByRole("button", { name: "Confirm" })).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Correct" })).toBeNull();
  });

  it("offers an administrator both verbs", async () => {
    asRoles(["admin"]);
    wrap(
      <EvidenceVerdict
        companyId={COMPANY}
        anchor
        claim={profileFieldClaim(COMPANY, name)}
        canEdit
      />,
      seatRoles,
    );
    expect(await screen.findByRole("button", { name: "Correct" })).toBeTruthy();
  });

  it("leaves Correct on a non-anchor company's name to any writer", () => {
    asRoles(["rep"]);
    wrap(
      <EvidenceVerdict
        companyId={COMPANY}
        anchor={false}
        claim={profileFieldClaim(COMPANY, name)}
        canEdit
      />,
      seatRoles,
    );
    expect(screen.getByRole("button", { name: "Correct" })).toBeTruthy();
  });
});
