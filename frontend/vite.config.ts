import { existsSync, readdirSync, realpathSync } from "node:fs";
import { join, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import svgr from "vite-plugin-svgr";
import { defineConfig } from "vitest/config";
import { policyTargets } from "./scripts/browser-targets.ts";
import {
  chunkBudgets,
  entryChunks,
  initialEntries,
  preloadEntries,
} from "./scripts/vite-entry-chunks.ts";
import { iconImports } from "./scripts/vite-icon-imports.ts";
import { buildRevision, serveMcpApps } from "./scripts/vite-inline-views.ts";
import {
  SPA_CORE_PACKAGES,
  thirdPartyNotices,
} from "./scripts/vite-licenses.ts";
import { precompress } from "./scripts/vite-precompress.ts";
import { pwa } from "./scripts/vite-pwa.ts";
import { screenChunks } from "./scripts/vite-screen-chunks.ts";
import { startupStyles } from "./scripts/vite-startup-styles.ts";
import {
  CostSequencer,
  compilerTests,
  shuffledTests,
} from "./scripts/vitest-shards.ts";
import { bookingSlugFromPath } from "./src/lib/bookingaddress.ts";
import { TEST_TIMEOUT_MS } from "./vitest.budget.ts";

// The composition alias — the runtime half of the two-lane type story whose
// compile-time half is tsconfig.app.json / tsconfig.composed.json.
//
// Default (vanilla): the committed empty-tree registry under src/composition,
// so a fresh clone builds and `pnpm dev` runs with no generator having been
// invoked. Composed: MARGINCE_COMPOSITION_FRONTEND names the generated
// directory, exactly as GOWORK names the generated workspace for the Go lane.
const frontendRoot = fileURLToPath(new URL(".", import.meta.url));
// One link per enabled unit's screen, written by gen-composition, wherever the
// unit lives: extensions/, or a module an installation imports. Only the
// composed lane imports a screen. A stale link is skipped, so it cannot break
// the config.
const unitScreensDir = join(
  frontendRoot,
  "..",
  "build",
  "composition-frontend",
  "units",
);
const composedComposition = process.env.MARGINCE_COMPOSITION_FRONTEND;
const unitScreenDirs =
  composedComposition && existsSync(unitScreensDir)
    ? readdirSync(unitScreensDir).flatMap((unit) => {
        const link = join(unitScreensDir, unit);
        return existsSync(link) ? [realpathSync(link)] : [];
      })
    : [];
// fonts.css names each face by its package, and the dev server serves it from
// the pnpm store's real path, outside every folder fs.allow lists below.
const fontsourceDir = join(frontendRoot, "node_modules", "@fontsource");
const fontFileDirs = existsSync(fontsourceDir)
  ? readdirSync(fontsourceDir).map((pkg) =>
      realpathSync(join(fontsourceDir, pkg, "files")),
    )
  : [];
const compositionDir = composedComposition
  ? resolve(composedComposition)
  : join(frontendRoot, "src", "composition");
// Fail LOUDLY when a lane asks for the composed registry and the generation
// step did not run. Falling back to the vanilla stub would build a bundle that
// silently routes no extension at all — the failure would surface as a missing
// screen in a deployed image, long after the build that caused it went green.
for (const artifact of [
  "extensions.gen.ts",
  "extscreens.gen.ts",
  "extlocales.gen.ts",
  "extinstruments.gen.ts",
]) {
  if (composedComposition && !existsSync(join(compositionDir, artifact))) {
    throw new Error(
      `MARGINCE_COMPOSITION_FRONTEND=${composedComposition} holds no ${artifact} — run 'make -C backend composition' before building the composed frontend lane`,
    );
  }
}

// The frontend talks only to the /v1 contract surface (architecture/01:
// frontend depends on the generated contract, never Go internals). In dev,
// Vite proxies /v1 to the local api role; the workspace header comes from
// the app, the session cookie from the browser (localhost is a secure-context,
// so the Secure session cookie survives over plain http — no TLS needed).
// `make dev` (scripts/dev.sh) serves this app on :8080 — the ONE port a human
// opens — and runs the api behind it, passing BACKEND_PORT so the proxy
// follows. With no BACKEND_PORT the proxy falls back to the base api port.
const backendPort = process.env.BACKEND_PORT ?? "18080";
const proxyTarget = `http://localhost:${backendPort}`;

// Hostnames a tunnel (cloudflared, ngrok, a reverse proxy) puts in front of
// this dev server. Vite rejects a request whose Host header it does not
// recognise, so exposing `pnpm dev` publicly needs the tunnel's hostname
// listed. That hostname is minted fresh per tunnel and dies with it, which is
// why it comes from the environment and is never committed:
//
//   VITE_ALLOWED_HOSTS=abc-def.trycloudflare.com pnpm dev
//
// Comma-separated for more than one. Unset (the normal case) leaves the list
// empty, so the dev server keeps refusing every host but localhost.
const allowedHosts = (process.env.VITE_ALLOWED_HOSTS ?? "")
  .split(",")
  .map((host) => host.trim())
  .filter((host) => host.length > 0);

const release = process.env.MARGINCE_RELEASE_VERSION ?? "";
const coreRelease = process.env.MARGINCE_CORE_VERSION ?? "";

const entries = initialEntries(frontendRoot);
const bootstrap = entryChunks("bootstrap", entries.bootstrap, 20);
const startup = entryChunks("startup", entries.startup);
const analyticsPreparation = entryChunks(
  "analytics-preparation",
  entries.analyticsPreparation,
  15,
);
const analytics = entryChunks("analytics", entries.analytics);
// Home is the screen most loads open on, and bootstrap.ts fetches its chunk
// early on Home. Ranked below startup and Analytics, it takes none of their modules.
const home = entryChunks("home", entries.home, 5);
// The drawer opens on demand and uses the full catalog. Keep it outside initialEntries.
const homeDrawer = entryChunks(
  "home-drawer",
  [join(frontendRoot, "src/features/brief/home.drawer.tsx")],
  4,
);

// Classifying the suite reads every test file, so only a test run pays for it.
const sourceScans = process.env.VITEST ? await compilerTests(frontendRoot) : [];
// CI runs the vm pool: a worker keeps its DOM and dependencies and runs each file
// in a fresh context. That cuts the per-file setup and holds several times the
// memory, so a laptop keeps threads. GitHub Actions sets CI=true.
const unitPool = process.env.CI === "true" ? "vmThreads" : "threads";
// census/ is its own lane, `make fe-census`: one parse serves every rule.
const testExclude = ["**/node_modules/**", "e2e/**", "census/**"];
// These need the real Node realm: a Vite build rejects plugins made in a vm
// context, and the font test redefines the document global.
const nodeRealm = [
  "scripts/vite-entry-chunks.test.ts",
  "scripts/vite-icon-imports.test.ts",
  "scripts/vite-precompress.test.ts",
  "scripts/vite-startup-styles.test.ts",
  "src/app/webtier.test.ts",
  "src/design-system/fontsloaded.test.ts",
  "src/lib/voice-corpus-file.test.ts",
];

export default defineConfig({
  build: {
    // The oldest browsers .browserslistrc supports. Without it Vite lowers to
    // its own default, which no Margince decision chose.
    target: policyTargets(),
    // nginx.conf's font-src 'self' refuses a font inlined as a data: URL.
    assetsInlineLimit: (file) =>
      /\.(?:woff2?|ttf|otf)$/.test(file) ? false : undefined,
    rolldownOptions: {
      output: {
        strictExecutionOrder: true,
        codeSplitting: {
          groups: [
            bootstrap.group,
            analyticsPreparation.group,
            startup.group,
            analytics.group,
            home.group,
            homeDrawer.group,
            {
              name: "shared",
              minShareCount: 2,
              entriesAware: true,
              entriesAwareMergeThreshold: 64000,
              includeDependenciesRecursively: false,
            },
          ],
        },
      },
    },
  },
  // serveMcpApps is `apply: "serve"` — a dev-only middleware that adds nothing
  // to the SPA build. It has to live HERE rather than in vite.mcp-apps.config.ts
  // because `make dev` starts this config: without it, a request for a view
  // falls through the SPA fallback below to a dev index.html carrying `src=`
  // module scripts and /@vite/client, which the api's admission check refuses by
  // name — so both views would be permanently unadvertised in every dev stack.
  plugins: [
    preloadEntries([...entries.startup, ...entries.analyticsPreparation]),
    // The faces both sign-in and Home draw. Body and labels are Geist and
    // headings are Outfit. Home's own sentences are Newsreader, and its
    // headline and section titles are Newsreader Bold.
    startupStyles(entries.startup, [
      "geist-latin-400-normal.woff2",
      "geist-latin-500-normal.woff2",
      "outfit-latin-700-normal.woff2",
      "newsreader-latin-400-normal.woff2",
      "newsreader-latin-700-normal.woff2",
    ]),
    bootstrap.plugin,
    analyticsPreparation.plugin,
    startup.plugin,
    analytics.plugin,
    home.plugin,
    homeDrawer.plugin,
    // Home's chunk is what a cold load on Home waits for. Settings' shell is
    // what every settings page waits for; each page's code loads on its own.
    chunkBudgets({ home: 575_000, settings: 51_500 }),
    iconImports(frontendRoot),
    react(),
    tailwindcss(),
    // The Material files say 48px; without dimensions the glyph's `size` prop decides.
    svgr({ svgrOptions: { dimensions: false } }),
    serveMcpApps(),
    thirdPartyNotices({ named: SPA_CORE_PACKAGES }),
    pwa({ release }),
    screenChunks(join(frontendRoot, "src", "App.screencode.ts")),
    precompress(),
  ],
  // The release this bundle was built from, compiled IN.
  //
  // It has to be in the bundle rather than read at run time, because the reader
  // of this value is a browser. The SPA compares its own release against the one
  // the api reports and refuses to render when they differ (src/lib/release.ts).
  // A customer pulls each role image by tag, two tag pulls are two requests, and
  // a publish landing between them serves a web tier and an api from different
  // releases — a set the registry cannot refuse at the pull.
  //
  // A NARROW define rather than `envPrefix: ["MARGINCE_"]`: the prefix form
  // would compile every MARGINCE_* variable in the build environment into the
  // bundle, which is one careless deploy away from shipping a secret to every
  // browser. Empty is the local default, and empty disables the comparison.
  // The revision only labels an unstamped build and never feeds the comparison.
  define: {
    __MARGINCE_RELEASE_VERSION__: JSON.stringify(release),
    __MARGINCE_CORE_VERSION__: JSON.stringify(coreRelease),
    __MARGINCE_BUILD_REVISION__: JSON.stringify(buildRevision()),
  },
  resolve: {
    // An ARRAY rather than a record, because one entry must match a pattern:
    // the unit-package mapping below is a family of names, not one name.
    alias: [
      {
        find: "@composition/extensions",
        replacement: join(compositionDir, "extensions.gen.ts"),
      },
      // The unit SCREENS, selected by the same switch and for the same reason.
      // Both sides are GENERATED now, and the composed one imports each unit's
      // own workspace package: a screen calls routes only a composed
      // installation serves, so the vanilla bundle resolves an empty registry
      // and never pulls a unit into the graph at all.
      {
        find: "@composition/screens",
        replacement: join(compositionDir, "extscreens.gen.ts"),
      },
      // The browser instruments, selected by the same switch: an empty object
      // on a vanilla tree, so nothing starts and no unit enters the graph.
      {
        find: "@composition/instruments",
        replacement: join(compositionDir, "extinstruments.gen.ts"),
      },
      // A unit's own copy, merged into the catalogue. On a vanilla tree it is
      // an empty object, so `useT` resolves exactly the core keys it always did.
      {
        find: "@composition/copy",
        replacement: join(compositionDir, "extlocales.gen.ts"),
      },
      // The host surface, by the three subpaths frontend/package.json's "exports"
      // map publishes. These exist because a unit's frontend/ is no longer a
      // member of the ROOT workspace, so pnpm no longer links
      // extensions/<unit>/frontend/node_modules/@margince/frontend into place.
      // Membership moved to the generated composed workspace
      // (build/composition-frontend/workspace/) — that install resolves a unit's
      // OWN dependencies, and the host it must NOT install, because
      // frontend/node_modules belongs to the root workspace. So the surface is
      // an alias and the unit's dependencies are a membership; each half does
      // the thing the other cannot.
      {
        find: "@margince/frontend/design-system",
        replacement: join(frontendRoot, "src", "surface", "design-system.ts"),
      },
      {
        find: "@margince/frontend/api",
        replacement: join(frontendRoot, "src", "surface", "api.ts"),
      },
      {
        find: "@margince/frontend/app",
        replacement: join(frontendRoot, "src", "surface", "index.ts"),
      },
      // Every enabled unit's screen package, by the name the generated registry
      // imports it under. The compile-time half is tsconfig.composed.json's
      // "@margince-ext/*" mapping.
      //
      // Resolved by NAME rather than installed as a dependency of the SPA: pnpm
      // links a member into its DEPENDENTS' node_modules, so installing it
      // would mean frontend/package.json listing every enabled unit — an
      // upstream-owned file that adding a unit would then have to edit.
      // gen-composition links each enabled unit's screen into unitScreensDir,
      // so the set here is the one the Go side composed.
      {
        find: /^@margince-ext\/(.+)$/,
        replacement: join(unitScreensDir, "$1"),
      },
    ],
    // ONE copy of every package that keeps state the HOST owns: React's hook
    // dispatcher, and react-query's QueryClient context. A second copy is a
    // second, empty one — a unit's hooks throw because the host never
    // dispatched them, or its first useQuery reports no QueryClient on a page
    // that plainly has one.
    //
    // gen-composition refuses these as DIRECT dependencies of a unit; this is
    // the half that holds when one of a unit's own dependencies pulls a second
    // copy in transitively.
    dedupe: [
      "react",
      "react-dom",
      "@tanstack/react-query",
      // The test lane's half of the same argument, and it is load-bearing now
      // that a unit installs its own dev dependencies in the composed
      // workspace: a unit's node_modules holds its own @testing-library and
      // vitest, and two copies of a test renderer mean a unit's render tree is
      // not the one the lane's environment set up.
      "@testing-library/react",
      "@testing-library/user-event",
      "vitest",
    ],
  },
  server: {
    allowedHosts,
    // build/composition/ sits OUTSIDE the Vite root (frontend/), and Vite's
    // dev server refuses to serve a file it cannot prove is inside the
    // workspace. Listing the resolved directory keeps `pnpm dev` working in
    // the composed lane; in the vanilla lane it names src/composition, which
    // was already allowed, so the entry is inert rather than a widening.
    fs: {
      allow: [
        frontendRoot,
        compositionDir,
        // The unit trees. A composed dev server resolves a screen out of
        // extensions/<name>/frontend, which is outside the Vite root, and
        // without this `pnpm dev` serves the registry and then 403s the very
        // module it imports.
        join(frontendRoot, "..", "extensions"),
        // A unit an installation imports sits in build/ or in the
        // installation's own folder, and the link above resolves to there.
        ...unitScreenDirs,
        ...fontFileDirs,
      ],
    },
    // Everything the api owns is reachable through this origin, so
    // `curl localhost:8080/v1/...` and the operational probes keep working
    // against the port a human already has open — the app's port IS the
    // product's port, and the api's own is an implementation detail.
    proxy: {
      "/r/": {
        target: proxyTarget,
        changeOrigin: false,
        secure: false,
        bypass: (request) =>
          request.headers["sec-fetch-dest"] === "document"
            ? "/index.html"
            : undefined,
        rewrite: (path) =>
          path.replace(/^\/r\//, "/v1/public/record-previews/"),
      },
      // A booking page's path, as nginx.conf answers it: every fetch, a
      // browser's navigation included, gets the api's booking card. A path
      // naming a host control or a guest token is a 404, never proxied.
      "/book": {
        target: proxyTarget,
        changeOrigin: false,
        secure: false,
        bypass: (request) => {
          const pathname = (request.url ?? "/").split("?")[0];
          return pathname.startsWith("/book/") &&
            bookingSlugFromPath(pathname) === null
            ? false
            : undefined;
        },
        rewrite: (path) =>
          path.replace(
            /^\/book\/([A-Za-z0-9_-]+)\/?(\?.*)?$/,
            "/v1/public/booking/$1/preview$2",
          ),
      },
      "/v1": { target: proxyTarget, changeOrigin: false, secure: false },
      // The claim surface (ADR-0105). It sits beside the probes rather than
      // under /v1 because it must answer before a company exists, so it
      // needs its own proxy entry — without one the SPA's first-run screen
      // gets the dev server's index.html instead of the api.
      "/setup": { target: proxyTarget, changeOrigin: false, secure: false },
      "/readyz": { target: proxyTarget, changeOrigin: false, secure: false },
      "/healthz": { target: proxyTarget, changeOrigin: false, secure: false },
      "/metrics": { target: proxyTarget, changeOrigin: false, secure: false },
      // The anonymous inbound edge every channel connector publishes. It is
      // mounted beside /v1 rather than under it, because /v1 carries session
      // middleware this edge has none of — and the connector screens hand a
      // member a copy-paste command built from the browser's OWN origin, which
      // is the app's port. Without this line that command 404s on a dev stack
      // while the edge answers correctly one port over, and the reader goes
      // looking for a misconfigured connector, a wrong secret or a disabled
      // extension. A broken example is worse than no example.
      "/webhooks": { target: proxyTarget, changeOrigin: false, secure: false },
      // The MCP connector's three route groups proxy together, never
      // separately: RFC 9728 discovery is a chain rooted at the resource
      // server's 401, so the transport (/mcp), the authorization server
      // (/oauth) and the discovery documents (/.well-known) must all answer
      // on the SAME origin a client typed, or the handshake cannot resolve.
      // Preview serves the compiled /mcp-apps/ documents before the API starts.
      "/mcp": {
        bypass: (request) =>
          request.url?.startsWith("/mcp-apps/") ? request.url : undefined,
        target: proxyTarget,
        changeOrigin: false,
        secure: false,
      },
      "/oauth": { target: proxyTarget, changeOrigin: false, secure: false },
      "/.well-known": {
        target: proxyTarget,
        changeOrigin: false,
        secure: false,
      },
    },
  },
  test: {
    environment: "node",
    // The DESKTOP viewport, stated rather than inherited from happy-dom (1024).
    // A list header folds its verbs into one menu at or under NARROW_MAX_WIDTH
    // (1100, lib/viewport.ts), asked through matchMedia. At 1280 that query
    // answers false, so a suite sees the primary action on the header. A suite
    // testing the folded header sets its own width.
    environmentOptions: { happyDOM: { width: 1280, height: 900 } },
    // Worker threads rather than child processes. Every test file still gets
    // its own module graph and its own test environment. The suite has
    // module-level state that a shared graph breaks (28 failures with
    // `isolate: false`). A
    // thread saves the process spawn and the IPC per file: 123s to 108s on the
    // whole suite, same verdict on every test.
    pool: unitPool,
    // Replaces a vm worker that grows past this; threads ignore it.
    vmMemoryLimit: "1GB",
    // Derived in vitest.budget.ts, which carries the measurement and the
    // arithmetic. The short version: a test of N sequential waits may spend N
    // seconds without a single wait failing, and the longest chain here is six —
    // so a five-second ceiling failed tests whose every assertion passed.
    testTimeout: TEST_TIMEOUT_MS,
    // A hook pays for a screen's chunk, which keeps that cost out of a waiter.
    // The 10s default sits under it: one screen import on a loaded suite ran
    // past it. A hook doing a test's work earns a test's ceiling.
    hookTimeout: TEST_TIMEOUT_MS,
    // Shards by expected cost and runs the costliest files first; see the file.
    sequence: {
      sequencer: CostSequencer,
      ...shuffledTests(process.env.TEST_SHUFFLE_SEED),
    },
    // Installs Web Storage where Node ≥23's global hides the DOM's, among the
    // suite-wide hooks; see the file.
    setupFiles: ["./vitest.setup.ts"],
    // Playwright owns e2e/ — vitest must not collect its specs
    exclude: testExclude,
    // The files that load the TypeScript compiler run unisolated. A worker then
    // loads the compiler and fills the scripts/lib parse caches once, not per
    // file. Every other file keeps its own module graph.
    projects: [
      {
        extends: true,
        test: {
          name: "unit",
          exclude: [...testExclude, ...sourceScans, ...nodeRealm],
        },
      },
      {
        extends: true,
        test: { name: "node-realm", include: nodeRealm, pool: "threads" },
      },
      {
        extends: true,
        test: {
          name: "source-scan",
          include: sourceScans,
          isolate: false,
          // These files share one module graph; they keep their pool.
          pool: "threads",
        },
      },
    ],
    // The lcov report is written for ONE reader, the SonarCloud scanner, and
    // the scanner resolves an `SF:` path against ITS base directory — the repo
    // root. Vitest's root is frontend/, so the default report says
    // `SF:src/App.tsx`, which names no file the scanner can find. Nothing
    // reports the mismatch: the report parses, every record resolves to
    // nothing, and the project carries backend coverage only while every
    // frontend file sits outside the measurement entirely. `projectRoot` is
    // what the lcov reporter writes those paths relative to, so naming the
    // repo root here is what makes the file addressable by the tool that
    // consumes it. frontend/scripts/check-lcov-paths.sh holds the invariant.
    coverage: {
      provider: "v8",
      // Written for the same one reader, and the rule is the same: every record
      // has to name a file the scanner can open as source. The v8 provider
      // reports whatever the run loaded, which is wider than that in two ways.
      //
      // src/assets/** — Vite turns an imported asset into a module, so a .png
      // that a screen imports gets a record of its own (LF:0: there is no line
      // in it to have covered). The scanner opens each SF: path as UTF-8 text to
      // map those lines and warns that the file is not valid UTF-8, which is
      // true and says nothing about the code.
      //
      // scripts/** — build tooling, and sonar-project.properties excludes it
      // from analysis. The scanner cannot resolve a record for a file that is
      // not in the project, so it drops it and reports the count it dropped.
      //
      // Both are noise rather than error, and both are the report claiming to
      // measure something it did not. Vitest's own default here is [], so this
      // list replaces nothing.
      exclude: ["src/assets/**", "scripts/**"],
      reporter: [["lcov", { projectRoot: resolve(frontendRoot, "..") }]],
    },
  },
});
