import type { Decorator, Preview } from "@storybook/react-vite";
import { loadLocale } from "../src/i18n/catalogs";
import { LOCALES } from "../src/i18n/locale";
// app.css loads Tailwind + the Ledger-Green tokens + base element styles, so
// every story renders on the real design-system surface with each var
// resolved. No `backgrounds` palette is configured: the addon needs literal
// colours, which ds-purity bans — the theme switch below is a decorator.
import "../src/app.css";
// Structural chrome (.wrap/.list-toolbar) and composed surfaces
// (.card/.firmo/.meterbar/…) live in these two sheets. The app loads them
// through the modules that use them, such as app/shell.tsx and
// design-system/timeline.tsx, and most stories never reach those. Importing
// them here keeps story renders matching production chrome.
import "../src/app/shell.css";
// The strip's own sheet, for the same reason and with the same failure mode: a
// story that builds a `.topbar` by class — the account block's frames do — drew
// no grid, no height, no ground and no rule until this was here, and the trail
// sat at the window's edge instead of the column's.
import "../src/app/topbar.css";
import "../src/design-system/composed.css";
// atoms.css for the same reason, and it bites hardest: `.card`, `.btn` and the
// rest are reached BY CLASS from components that import nothing from atoms.tsx
// — the module whose side-effect import loads this sheet. In the app it is
// always present; in a story whose module graph stops short of atoms.tsx it is
// not. Loading it here closes that for the catalog rather than one story at a
// time.
import "../src/design-system/atoms.css";
// The app loads the icons' motion once a page is idle; here it is always on.
import "../src/design-system/icons/motion";
// settings.css for the third time in this list and the same reason: the
// settings row language reaches `.settings-panel-commit` BY CLASS from the card
// files, none of which imports the sheet — `settings.tsx` does, and a story that
// renders one card on its own never reaches it. Unloaded, that commit band had
// no interval above it, so every settings-card story understated exactly the
// spacing those stories exist to check.
import "../src/features/settings/settings.css";
import { configure } from "storybook/test";
import { setEdgeLightShown } from "../src/app/agent-edge-preference";
import { settleFirstScreen } from "../src/lib/journeymarks";
import { startPointerTarget } from "../src/lib/pointertarget";
import { setSingleKeyShortcutsOn } from "../src/lib/shortcuts";
import { loadStoryFonts } from "../src/testing/storyfonts";

// Theme decorator — sets data-theme on <html>, the same mechanism the shell
// uses (src/app/shell.tsx), so a story previews in light and dark.
const withTheme: Decorator = (Story, context) => {
  document.documentElement.dataset.theme =
    (context.globals.theme as string) ?? "light";
  return <Story />;
};

// Storybook's own `layout` parameter says how a story wants to be framed, and
// two of its three values mean "not like this": `fullscreen` asks for the raw
// viewport, `centered` asks Storybook to centre the story itself. A frame that
// ignores the parameter does not just add margin — it silently repeals it. The
// shell's sidebar measures its foot against the viewport, so 2rem of frame
// clipped it on the very story written to catch that; and a 390px phone
// viewport carrying a 2rem frame on each side is a 342px phone, which is not
// a phone any reader has.
const FRAMED_BY_STORYBOOK = new Set(["fullscreen", "centered"]);

// Surface decorator — frames every story with consistent breathing room so
// the catalog reads as composed, not dumped in the canvas corner. Stories that
// declared their own framing keep it.
const withSurface: Decorator = (Story, context) => {
  if (FRAMED_BY_STORYBOOK.has(context.parameters.layout)) {
    return <Story />;
  }
  return (
    <div style={{ minHeight: "100vh", padding: "2rem" }}>
      <Story />
    </div>
  );
};

// A story renders one surface, and none of them is Home's first paint. The
// frame's URL names no screen, so without this the shell waits out its grace.
settleFirstScreen();
// The scrollbar under the pointer lights as it does in the app (main.tsx).
startPointerTarget();
// A play's `findBy*` waits 1 s by default. A screen loaded behind `lazy()` paints
// its rows a few hundred ms past that once four capture workers share the CPU.
// A query for something that never appears still fails, five seconds later.
configure({ asyncUtilTimeout: 5000 });

const preview: Preview = {
  // Storage outlives a story's page. A story that turns a switch off would leak it.
  beforeEach: () => {
    setSingleKeyShortcutsOn(true);
    setEdgeLightShown(true);
  },
  loaders: [
    async () => {
      await Promise.all([...LOCALES.map(loadLocale), loadStoryFonts()]);
      return {};
    },
  ],
  globalTypes: {
    theme: {
      description: "Ledger-Green theme",
      defaultValue: "light",
      toolbar: {
        title: "Theme",
        icon: "circlehollow",
        items: [
          { value: "light", title: "Light" },
          { value: "dark", title: "Dark" },
        ],
        dynamicTitle: true,
      },
    },
  },
  // The phone width, declared ONCE for the whole catalog rather than copied into
  // every meta that wants it. Named after the rule and not after a device. The
  // shell's bottom bar and the settings section switcher are media queries at
  // `PHONE_MAX_WIDTH` (src/lib/viewport.ts). So 390px is a width inside that
  // rule, not a particular handset. A story opts in with
  // `globals: { viewport: { value: "phone" } }`.
  //
  // The viewport tool ships with Storybook itself, so this adds no addon.
  parameters: {
    // A literal: Storybook reads this block out of the file without running it,
    // and census/rules/sidebar.census.ts holds its order to the README's tables.
    options: {
      storySort: {
        method: "alphabetical",
        order: [
          "Get started",
          "Foundations",
          [
            "Color",
            "Typography",
            "Spacing",
            "Radius",
            "Elevation",
            "Motion",
            "Iconography",
            "Brand",
          ],
          "Components",
          [
            "Forms and input",
            "Images and icons",
            "Labels",
            "Layout and structure",
            "Loading",
            "Messaging",
            "Navigation",
            "Overlays and layering",
            "Status indicators",
            "Text and data display",
            "Primitives",
            "AI and provenance",
          ],
          "Patterns",
          "Shell",
          "Records",
          "Settings",
          "Onboarding",
          "Signed out",
          "MCP Apps",
        ],
      },
    },
    viewport: {
      options: {
        phone: {
          name: "Phone (max 700px)",
          styles: { width: "390px", height: "844px" },
        },
        // The same phone on its side: a window short against its own text,
        // which is a layout of its own wherever height is what runs out.
        phoneOnItsSide: {
          name: "Phone on its side",
          styles: { width: "844px", height: "390px" },
        },
        tablet: {
          name: "Tablet",
          styles: { width: "768px", height: "1024px" },
        },
      },
    },
  },
  decorators: [withSurface, withTheme],
};

export default preview;
