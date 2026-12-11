/** @vitest-environment happy-dom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import type { components } from "../api/schema";
import { formatDate } from "../format/format";
import { browserZone } from "../format/timezone";
import { LocaleProvider } from "../i18n";
import { en } from "../i18n/en";
import { useCan } from "../lib/capability";
import { useLicensePosture } from "../lib/license-posture";
import { useMe } from "../lib/session";
import { type GrantSpec, meFixture } from "../testing/mefixture";
import { LicenseBanner } from "./licensebanner";

type LicenseState = components["schemas"]["LicenseEntitlement"]["state"];

const LICENSE_READER: GrantSpec = { license: ["read"] };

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

function mount(
  allow: GrantSpec,
  state: LicenseState,
  lock: Readonly<Record<string, unknown>> = {},
) {
  const fetchMock = vi.fn(async (input: RequestInfo | URL) => {
    const path = new URL(
      input instanceof Request ? input.url : String(input),
      "https://test",
    ).pathname;
    const body = path.endsWith("/me")
      ? { ...meFixture({ allow }), ...lock }
      : {
          state,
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
      <LocaleProvider initial="en">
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

it("tells a seat that may check the licence to set the new key, and a reader alone to ask", async () => {
  mount(
    { license: ["read"], installation_settings: ["update"] },
    "valid",
    READ_ONLY,
  );
  await screen.findByText(en["license.readOnly.title"]);
  expect(document.querySelector(".appbanner")?.textContent).toContain(
    en["license.readOnly.admin"].replace("{tab}", en["settings.tab.seats"]),
  );
  cleanup();
  mount(LICENSE_READER, "valid", READ_ONLY);
  await screen.findByText(en["license.readOnly.title"]);
  expect(document.querySelector(".appbanner")?.textContent).toContain(
    en["license.readOnly.member"],
  );
});

it("tells a seat that may update settings but not read the licence to ask", async () => {
  mount({ installation_settings: ["update"] }, "valid", READ_ONLY);
  await screen.findByText(en["license.readOnly.title"]);
  const banner = document.querySelector(".appbanner")?.textContent;
  expect(banner).toContain(en["license.readOnly.member"]);
  expect(screen.queryByRole("link")).toBeNull();
});

it("offers no way to dismiss a refused licence", async () => {
  mount(LICENSE_READER, "rejected");
  await screen.findByText(en["shell.license.refused"]);
  expect(screen.queryByRole("button")).toBeNull();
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

const READ_ONLY = {
  license_lapsed: true,
  license_read_only_until: "2026-12-20T09:00:00Z",
};

it("tells every seat the installation is read-only and the day it locks", async () => {
  mount({}, "valid", READ_ONLY);
  expect(await screen.findByText(en["license.readOnly.title"])).toBeTruthy();
  const banner = document.querySelector(".appbanner")?.textContent ?? "";
  expect(banner).toContain(
    formatDate(READ_ONLY.license_read_only_until, "en", browserZone()),
  );
  expect(banner).toContain(en["license.readOnly.member"]);
  expect(screen.queryByRole("link")).toBeNull();
  expect(screen.queryByRole("button")).toBeNull();
});

it("sends a license reader to the seats settings to renew", async () => {
  mount(LICENSE_READER, "valid", READ_ONLY);
  await screen.findByText(en["license.readOnly.title"]);
  const link = screen.getByRole("link", {
    name: `Open ${en["settings.tab.seats"]}`,
  });
  expect(link.getAttribute("href")).toBe("/#/settings/seats");
});
