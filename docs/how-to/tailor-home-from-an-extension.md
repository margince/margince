# Tailor Home from an extension

Use this page to give one client a different starting page without a change to the core. A unit can hide, move or add a section of Home, or replace the whole screen. It assumes the unit already has a frontend package, as in [add-an-extension.md](add-an-extension.md). For why Home is open to a unit and where it stops, read [Why a unit may tailor Home](../explanation/extension-home-tailoring.md).

## What a unit may declare

The core describes the front page of Home as an ordered list of named sections. It draws each one and reads its data. `extension.HomeSections()` lists them in the core's order:

| Section | What the core draws |
|---|---|
| `HomeSectionMeetings` | The week strip with today's meetings |
| `HomeSectionWin` | The win of the day |
| `HomeSectionWorkQueue` | The work queue, with the next thing to do |
| `HomeSectionPipeline` | The pipeline summary |
| `HomeSectionLeads` | The leads |
| `HomeSectionOtherWork` | Other work that is due |

A unit declares one `extension.Home` on the `Extension`, and a unit has at most one. It holds `Changes`, or one `Replace`, never both.

| Part | What the unit decides | What the core decides |
|---|---|---|
| Hide | A core section to leave out, and why | That the section still answers for itself everywhere else |
| Move | A core section, and the section it follows (none puts it first), and why | Nothing else on the page moves |
| Add | A named export of the unit's frontend package, the RBAC object that gates it, the section it follows, and why | The loading state and the failure card, the same as for a core section |
| Replace | A named export for the whole screen, the RBAC object that gates it, and why | Falling back to the core's Home |
| Reason | One printable sentence for each change | Showing it on the Extensions and access screen |

The core refuses anything outside this table at `make gen` and again when the server starts.

## Steps

1. **Pick what to change.** Hide, move or add for a tailored front page. Replace only when the client wants a different screen altogether.
2. **Pick the RBAC object** for an added section or a replacement. Use one of the unit's own objects, named `<namespace>_<object>`, that at least one of the unit's operations gates on.
3. **Export the component.** In the unit's frontend package, add a named export for each section or replacement, beside the default export:

   ```tsx
   export function QuoteList() {
     return <OpenQuotes />;
   }
   ```

4. **Declare it in Go.** A tailored front page:

   ```go
   Home: &extension.Home{
   	Changes: []extension.HomeChange{
   		{Action: extension.HomeHide, Section: extension.HomeSectionLeads, Reason: "This team sells to accounts only"},
   		{Action: extension.HomeMove, Section: extension.HomeSectionOtherWork, After: extension.HomeSectionMeetings, Reason: "Other work comes before the pipeline"},
   		{Action: extension.HomeAdd, After: extension.HomeSectionWorkQueue, Export: "QuoteList", Object: "ext_quotes_quote", Reason: "Open quotes belong on the first page"},
   	},
   },
   ```

   A whole replacement:

   ```go
   Home: &extension.Home{
   	Replace: &extension.HomeReplacement{Export: "QuotesHome", Object: "ext_quotes_quote", Reason: "The team starts from its open quotes"},
   },
   ```

5. **Build.** `make gen` checks the declaration, records it in the unit's `manifest.generated.json`, and writes `extensions.gen.ts` and `extscreens.gen.ts`, which are generated and never edited by hand.
6. **Look at it.** Start the app with `make dev` and sign in as a role that has `read` on the object. Then sign in as a role without it: the added section is gone, and a replacement gives way to the core's Home.

## How the layout resolves

- An empty `After` puts the section first.
- Changes apply in the order the units are listed, and in declaration order inside a unit.
- A section added after the same anchor by two units stays in that order.
- A hidden section is still a place to anchor to, so an added section keeps its position.
- Only the front page of Home has sections. The Deals, Leads and Meetings pages of Home stay the core's.
- A clear day shows the core's clear-day card in place of the sections, whatever a unit changes. A swap that the reader may open is not affected.

## Who sees what

A change moves and hides what the core already draws, so it cannot show a reader more than their role may read. A core section the reader may not see still answers for itself, wherever it sits. An added section or a replacement shows only to a reader with `read` on its object. Everyone else gets no added section and no swap, and still sees the hide and move changes, with no error. A unit that is turned off leaves the registry, and only its own changes go. Home returns to the core layout once no other unit changes it, with no change to any data.

The Extensions and access screen lists each change on the unit's card, under "Changes Home", with its reason. The reasons are also in the unit's `manifest.generated.json`, which an installation reviews with the rest of the unit's declaration.

## What the build refuses

| Mistake | Where it fails |
|---|---|
| A section the core does not draw, an action that is not hide, move or add | `Home.Validate` |
| A change with no reason, or a hide that names a place to go | `Home.Validate` |
| The same section changed twice by one unit, or the same export added twice | `Home.Validate` |
| `Changes` beside `Replace` in one unit | `Home.Validate` |
| An object that is not the unit's own, or that no operation gates on | `Home.Validate` and `make gen` |
| An export that is not a component name | `Home.Validate` and `make gen` |
| An export missing from the frontend package | `make fe-typecheck-composed`, which `make check-fe` runs |
| A unit that declares a section or replacement and ships no frontend package | `make gen` |
| A second unit that replaces Home | `make gen` and the server start, through `extension.CheckHomes` |
| A core section that two units both hide or move | `make gen` and the server start, through `extension.CheckHomes` |
