/** @vitest-environment happy-dom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import type { components } from "../api/schema";
import { formatDate } from "../format/format";
import { type Locale, LocaleProvider } from "../i18n";
import { de } from "../i18n/de";
import { en } from "../i18n/en";
import { useCan } from "../lib/capability";
import { useLicensePosture } from "../lib/license-posture";
import { useMe } from "../lib/session";
import { type GrantSpec, meFixture } from "../testing/mefixture";
import { LicenseBanner } from "./licensebanner";

type LicenseState = components["schemas"]["LicenseEntitlement"]["state"];
type LicenseHolder = components["schemas"]["LicenseHolder"];

const LICENSE_READER: GrantSpec = { license: ["read"] };

const IN_GRACE: LicenseHolder = {
  id: "lic-1",
  subject: "acme-prod",
  expiry: "2026-07-01T00:00:00Z",
  in_grace: true,
  renewal_due: true,
};

// Rendered beside the banner, off the same hooks, so an absent banner is asserted
// against a render that has provably seen the answer rather than one that ran
// before it: a query at `success` is not yet a component that re-rendered.
function ReadProbe() {
  const me = useMe().data;
  const mayRead = useCan("license", "read");
  const posture = useLicensePosture();
  return (
    <output
      data-testid="probe"
      data-may-read={me === undefined ? "unread" : String(mayRead)}
      data-posture={posture ?? "unread"}
    />
  );
}

// Noon UTC, so the day is the same in every zone a test machine runs in.
const GRACE_UNTIL = "2026-09-29T12:00:00Z";

function mount(
  allow: GrantSpec,
  state: LicenseState,
  license?: LicenseHolder,
  locale: Locale = "en",
) {
  const fetchMock = vi.fn(async (input: RequestInfo | URL) => {
    const path = new URL(
      input instanceof Request ? input.url : String(input),
      "https://test",
    ).pathname;
    const body = path.endsWith("/me")
      ? meFixture({ allow })
      : {
          state,
          license,
          seats_used: 3,
          over_limit: false,
          checked_at: "2026-08-01T09:00:00Z",
        };
    return new Response(JSON.stringify(body), {
      headers: { "Content-Type": "application/json" },
    });
  });
  vi.stubGlobal("fetch", fetchMock);
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  render(
    <QueryClientProvider client={client}>
      <LocaleProvider initial={locale}>
        <LicenseBanner />
        <ReadProbe />
      </LocaleProvider>
    </QueryClientProvider>,
  );
  return { fetchMock, client };
}

const settled = (client: QueryClient, key: string) =>
  client
    .getQueryCache()
    .findAll({ queryKey: [key] })
    .some((query) => query.state.status === "success");

const probe = () => screen.getByTestId("probe");

function askedForLicense(fetchMock: ReturnType<typeof vi.fn>) {
  return fetchMock.mock.calls.some(([input]) =>
    String(input instanceof Request ? input.url : input).includes(
      "/installation/license",
    ),
  );
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

it("names a refused licence and links to the seats settings", async () => {
  mount(LICENSE_READER, "rejected");
  expect(await screen.findByText(en["shell.license.refused"])).toBeTruthy();
  expect(screen.getByText(en["licensebanner.body"])).toBeTruthy();
  const link = screen.getByRole("link", {
    name: `Open ${en["settings.tab.seats"]}`,
  });
  expect(link.getAttribute("href")).toBe("/#/settings/seats");
});

it("offers no way to dismiss a refused licence", async () => {
  mount(LICENSE_READER, "rejected");
  await screen.findByText(en["shell.license.refused"]);
  expect(screen.queryByRole("button")).toBeNull();
});

it("warns that a licence in grace stops at the next start", async () => {
  mount(LICENSE_READER, "valid", IN_GRACE);
  expect(await screen.findByText(en["licensebanner.grace.title"])).toBeTruthy();
  expect(screen.getByText(en["licensebanner.grace.body"])).toBeTruthy();
  const link = screen.getByRole("link", {
    name: `Open ${en["settings.tab.seats"]}`,
  });
  expect(link.getAttribute("href")).toBe("/#/settings/seats");
  expect(screen.queryByRole("button")).toBeNull();
});

it.each<[Locale, Record<string, string>]>([
  ["en", en],
  ["de", de],
])("names the day the grace period ends, in %s", async (locale, catalog) => {
  mount(
    LICENSE_READER,
    "valid",
    { ...IN_GRACE, grace_until: GRACE_UNTIL },
    locale,
  );
  const day = formatDate(GRACE_UNTIL, locale, "UTC");
  const body = catalog["licensebanner.grace.bodyUntil"]?.replace(
    "{graceUntil}",
    day,
  );
  expect(body).toContain(day);
  expect(await screen.findByText(body ?? "")).toBeTruthy();
});

it("renders nothing for a licence in grace without license:read", async () => {
  const { fetchMock, client } = mount({}, "valid", IN_GRACE);
  await waitFor(() => {
    expect(settled(client, "me")).toBe(true);
    expect(probe().getAttribute("data-may-read")).toBe("false");
  });
  expect(askedForLicense(fetchMock)).toBe(false);
  expect(document.querySelector(".appbanner")).toBeNull();
});

it.each<[LicenseState, string]>([
  ["absent", "none"],
  ["valid", "ok"],
])("renders nothing when the licence is %s", async (state, posture) => {
  const { client } = mount(LICENSE_READER, state);
  await waitFor(() => {
    expect(settled(client, "me")).toBe(true);
    expect(settled(client, "installation-license")).toBe(true);
    expect(probe().getAttribute("data-posture")).toBe(posture);
  });
  expect(screen.queryByText(en["shell.license.refused"])).toBeNull();
  expect(document.querySelector(".appbanner")).toBeNull();
});

it("renders nothing and never asks without license:read", async () => {
  const { fetchMock, client } = mount({}, "rejected");
  await waitFor(() => {
    expect(settled(client, "me")).toBe(true);
    expect(probe().getAttribute("data-may-read")).toBe("false");
  });
  expect(askedForLicense(fetchMock)).toBe(false);
  expect(document.querySelector(".appbanner")).toBeNull();
});
