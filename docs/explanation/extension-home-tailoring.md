<!-- describes: backend/pkg/extension/home.go backend/tools/gen-composition/astreader_home.go frontend/src/lib/extensionhome.ts frontend/src/features/brief/home.sections.tsx frontend/src/App.screens.tsx -->
# Why a unit may tailor Home

A unit may hide, move or add a section of Home, or replace the whole screen. This page says why Home is open to a unit and what stops that from costing the product its own starting page. It is for anyone who reviews a unit or changes Home. To declare a change, go to [how-to/tailor-home-from-an-extension.md](../how-to/tailor-home-from-an-extension.md).

## The decision

Every business starts its day from a different page. One team wants its open quotes first, another wants no pipeline at all. Before this, the only way to give one client that page was a change to the core, which every other client then carried.

Home is now an ordered list of named sections. The core draws each section and reads its data. A unit says which sections to hide, where to put them, and which of its own to add. It may also offer one screen in place of the whole of Home.

If a unit hides the pipeline, a task due today can still appear in **Other work**. Home leaves it out there only when a section still on the page already shows it. For example, a task shown in both the pipeline and the work queue stays in **Other work** when a unit hides both sections.

## What keeps the core's Home in charge

| Limit | How it holds |
|---|---|
| The core draws its own sections | A unit names a section from the list in `extension.HomeSections()`. It cannot change what a section reads or computes |
| A change needs a reason | The build refuses a change with no reason. The Extensions and access screen shows each reason beside the unit |
| A reader sees only what the role may read | A change orders and hides what the core draws, and a core section keeps its own access check wherever it sits. An added section or a replacement needs `read` on the unit's RBAC object |
| A refused reader keeps the core's Home | A reader without the object gets no added section and no swap, with no error that names the unit. The hide and move changes still apply |
| One owner for each part | One unit replaces Home at a time, and one unit changes a given core section. A second claim fails `make gen` and the server start |
| An added section is a guest | It sits in the core's loading state and failure card, so a unit that fails stays in its own section |
| Turning the unit off is enough | A unit that is off leaves the registry, and only its own changes go. Home is the core layout again once no other unit changes it. No data changes either way |

## Why a replacement is gated by an object

A replacement draws the whole screen, so the core cannot vouch for what is on it. The unit's own operations answer for the data, and the RBAC object ties the replacement to a grant an admin can see and give. A role without the grant gets the core's Home, so a unit cannot make Home a screen that a reader has no right to use.

## Why one section has one owner

Two units that both move one section would make the page depend on which unit loaded first. Added sections have no such clash, because each is the unit's own, so many units may add to one place and keep the order they were listed in.

## Where the record is

A tailoring is a build-time declaration, like a unit's wording overrides. It is in the unit's source, in its `manifest.generated.json`, and on the Extensions and access screen. The server holds no per-reader layout, so a change to Home has no row to audit. Removing the unit removes the change.
