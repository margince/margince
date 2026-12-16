<!-- prose:plain -->
# `DESIGN.md`: the look of Margince

Every new screen is designed against this file. It states the look the product is moving to and the
tokens that carry it. It shows the parts of each kind of page, and the rules that keep the look
from going back. How to build a screen (which primitive, which file, which gate) is in
[`frontend/src/design-system/README.md`](frontend/src/design-system/README.md). This file decides
*how it should look*; the catalog decides *what you build it from*.

Read this before you design anything a user can see, and again when a screen does not match the
others.

## 1. Five things the language refuses

Each rule below stops one of these problems.

- **Everything as a box**. A panel inside a panel, each with its own border, corner and shadow, on a
  ground of almost the same colour as the panels. When every block is a card, every block has the
  same level and the eye has nowhere to land. A page has *sections*, and few of them are cards.
- **The chrome in the colour of the content**. A sidebar, a page and a card in the same white are three
  surfaces that each ask to be first. The frame must step back from what it holds.
- **One typeface at one size for every job**. Titles, labels, values and body text may change only by a few pixels and one weight step.
  Then a record's name and a field label read as the same kind of thing.
- **Numbers set like words**. Money and counts in a proportional face do not line up. A column of
  amounts then turns into a block of text instead of a table you can read down.
- **Colour spent on nothing**. Here the accent is a button and a link, and the rest is grey. A
  product with a strong view about *who did this* (a human or an agent) then shows that view only at
  chip size.

Each one is fixed by order and level, without adding colour.

## What the best products do

The products users name when they say "that looks good" (Linear, Attio, Vercel, Stripe,
Raycast, Notion) disagree on colour and agree on almost everything else. Each way of working below comes
back in every one of them. Each is stated here as the rule this language takes, so you can check a
screen against it. The sources are listed at the end of the section.

1. **Depth comes from a ladder of surfaces**. Linear and Raycast draw no drop shadow at all.

   A pane sits one step off the page, and a pane inside it one step off that pane. Its ground
   comes from how deep it sits, not from what it is, so one card reads the same on every screen.

   Vercel puts the border first. A 1px hairline marks
   every element that does not move, and a real shadow is kept for something above the page. Rule: the page, then one level for each pane inside a pane, is the ladder, and it keeps the parts apart.

   A surface at
   rest adds one tight layer on top (`--shadow-rest`, 1px down and 2px of blur at 5%). That gives it
   a top side, and it still sits on the page. Only a popover, a menu or a drawer casts a shadow a reader
   would call one. Never two shadows on one element.
2. **Cast shadows are tinted and in layers**. In Stripe, shadows are tinted.

   The value is `rgba(50,50,93,.25)`, because its brand is navy, with a second tight layer close
   to the element. A plain black shadow makes a card look pasted on.

   Rule: there are three depth
   tokens, all from one light source above. `--shadow-rest` is one tight layer for a thing with a
   top side. `--shadow-well` is that same layer turned `inset` for a field, which has a floor
   instead. `--shadow-pop` is soft and far, for what sits above the page. All three follow the
   theme: the theme decides the ink, and the shape is fixed.
3. **A top-edge light makes a fill look built**. In Raycast, buttons and keycaps carry
   `inset 0 1px 0 rgba(255,255,255,.1)`.

   The design guides put the same light line, one pixel high, on every "high-end" control. **Rule:** this
   language does not take it. Buttons are flat (section 2, sentence 4), and `--shadow-rest` gives a
   filled control its top side.
4. **Corners inside corners follow one rule**. The most common reason a screen looks "off": the corner of a
   control does not match its card.

   Rule: a pane, a card and a control share one radius, 8px, at every width. `--r-lg`,
   `--r-md` and `--r-control` all read `--r-sm`, and a keycap takes 4. The ladder runs in fours
   (4 / 8 and the pill).
5. **Text is near-black slate**; greys carry the hue. Stripe sets text in deep slate on an
   almost white ground, never plain black.

   The Refactoring UI rule is that a grey far from middle lightness needs colour, or it looks
   flat. Rule: `--textPrimary #182c28` and the whole ladder of ink and ground sit on the teal hue
   at low chroma. So the page does not read as a grey page with a teal accent.
6. **One accent colour, spent almost nowhere**. In Linear, lavender is the brand, the primary
   button and the focus ring, and nothing else.

   The primary action in Raycast is plain white. The accent colour in Vercel is a status colour and a focus
   ring. Rule: the accent is the brand mark, the one primary verb in view and a link. It
   also marks the current row of the sidebar and draws the focus ring. The
   cards on the board, the readings and the rows have no colour.
7. **Type: tight letter space, tabular figures everywhere**. In Linear, the weights run 600 → 400,
   with `-0.6px` on a 28px title.

   Vercel sets large heads at `-0.04em`. Every guide makes `font-variant-numeric: tabular-nums` a
   must for money and tables. Raycast turns on a stylistic set, so its Inter stops looking like
   the Inter in every other app. Rule: headings in the display face at 700 with `-0.025em`, body at 400 and
   500. Every figure is tabular in the body face. The display face is the one place the type has a
   look of its own.
8. **A full screen is a feature**. The whole Attio product is a close grid with strong labels,
   light surfaces and no brand elements that stand out.

   Current design guides ask every element you can see to have a reason to be there. A full screen and a
   clear screen live together through strong views about the workflow. Rule: rows are 44–48px, and a table shows 8
   columns before it scrolls. The record page answers the rep's first five questions above the
   fold. A full screen comes from saying each thing once; the space between rows stays.
9. **The keys are in view**. Linear, Raycast and Attio show a command field with its shortcut.
   They show the key beside every verb in a menu.

   A keycap draws as a small real key (a one-step gradient, a 4px corner). Rule: `⌘K` on the
   command field, `/` on the ask field, and the shortcut on every menu row.
10. **Motion: transform and opacity, four times**. One easing family, and success states and
    figures move.

    Stripe moves a number to its new value, and marks success in a quiet way. Every guide holds hover at
    150–200ms and larger moves at ~300ms, and every guide says layout must never move. Rule: the
    current 90 / 140 / 200 / 360ms set, `--ease-out` everywhere, and `--ease-spring` on release
    only. A reading that changes counts up over `--dur-move`, and a saved row lights
    `--accentWash` once.
11. **Space shows what goes together**. Space inside a group is at most half the space around it.

    The label sits 4–8px from its field, fields sit 12–16px apart, and sections sit 32–48px apart.
    Rule: use the `--space-*` ladder, and put the 2:1 test to any group that looks "too open".
12. **The eye beats the ruler**. Take an icon beside a label, the shape on
    a start button, or the dot on a chip. Each is centred by eye and moved by a pixel.

    Rule: when a row looks off by a pixel, it is. Move it, and say so in a comment.

Sources for this section:

- the write-up on the new Linear UI, and the LogRocket article on "Linear design";
- the notes on the Raycast and Linear design systems in the awesome-design-md repository;
- the articles that take apart Vercel Geist and the Stripe dashboard;
- Refactoring UI, as its readers explain it;
- the styleseed rules on how a screen should look, and the notes by Emil Kowalski on design and code.

## 2. The language in five sentences

1. **A flat ground, and panes by depth**. The page is light teal paper, one flat colour with no
   light painted into it.

   Each zone of a record is one white pane on it, with a hairline edge and an 8px corner. A pane
   inside it sits one level down. Dark is the same room with the lights down.
2. **Everything is a list**. The fields of a record are a list of label and value, in a panel on the
   left that folds.

   What happened is a list. What needs you is a list. Money is a list. Because every list is the
   same list, a rep never learns a second layout.
3. **One display face carries identity**. The record name, the zone title and the agent's verdict are
   set in the display face.

   Everything else, figures included, is one quiet sans with tabular figures.
4. **Buttons are flat, and one is filled**. No gradient, no light line on the edge, no glow.

   A filled accent verb is for the move the page names, and white outlines are for the rest.
   Every button carries the resting layer, `--shadow-rest`.
5. **Colour means something**. The accent is the one filled verb, a link and the current row of
   the sidebar.

   The indigo tint is a row that says an agent wrote it.
   Green, amber and red are a soft tint behind a word. Nothing has colour just to look good.

Gates already hold rules 1 and 5; this file adds 2, 3 and 4.

## 3. Colour

The meaning of each colour stays as it is. `--accent` (deep teal) is the brand and the primary
action. `--ai*` (indigo) says an agent made something. The five state hues report how something
turned out. These names are the ones `tokens.test.ts` pins, together with `--ai`, `--aiLight`, `--aiMed`
and `--aiText`. What changes is the ground, which is one flat light teal, and the surfaces, which
step one level down for each pane inside a pane.

**Five states, and never one more**. A screen may not make up a new one.

- *Information*: the neutral report and the work still running (an `info` mark, the ring of a
  spinner, a row a job is still writing).
- *Success*: a good end to the work.
- *Warning*: a note before the fact, the sentence that stops an error while it can still be
  stopped.
- *Danger*: the serious one, or the one that nobody can take back.
- *Discovery*: what is new to this reader (onboarding, a feature they do not know yet). It is the one
  state that is not a verdict about the record.

Each state has one base, and it is the only value someone picks: `--info` `#0485f7`, `--success`
`#17c964`, `--warning` `#f5a524`, `--danger` `#ff383c`, `--discovery` `#964ac0` in light. In dark,
success steps to `#51d75e`, so it parts from the teal accent. Warning, danger and discovery step to
a lighter tone that the dark ground can carry. Everything else in a
family comes from that base in `tokens.css` and nowhere else:

- the ink (`--<state>Text`): the base moved in OKLCh lightness until it clears 4.5:1 on every ground
  it lands on and on its own tint;
- the solid badge tint (`--<state>Surface`);
- the see-through wash (`--<state>Bg`);
- the hairline (`--<state>Border`).

A filled control stands on the ink. A base is set to be seen at the size of a bar, and no one
ink reads on all five bases. `tokens.test.ts` reads the five states off the sheet, measures every pair
in both themes, and fails when a state is missing from one of them.

**The neutral ink is two tokens**. `--textPrimary` is the ink that carries (names, headings, body),
at `#182c28` in light and `#e1e8e6` in dark. `--textSecondary` is the one that supports, at
`#55645f` in light and `#adb9b6` in dark, and a placeholder is the first thing
that uses it. They take the place of the four steps `--ink` / `--ink2` / `--ink3` / `--ink4`,
which answer "how quiet is this?" four ways. `tokens.test.ts` measures every pair the product draws
against every ground it lands on.

The tables below are the design target, and they name some steps the tree does not carry yet:
`--ink4`, `--aiBg`, `--aiLine`, `--ok`, `--bad`. Read a name that does not appear in `frontend/src`
as a value still to come. Today the shipped name of the agent tint is `--aiLight`, its edge is
`--aiMed`, and the state hues are the five named above.

### Light (the default)

| Token | Value | Role |
|---|---|---|
| `--bgPage` | `#eff6f3` | The paper the page is read on: one flat colour, with no light painted into it. |
| `--pane` / `--paneEdge` | `#fcfffe` / `#d8e2de` | A zone on the page, the details panel, a control at rest. Above the phone layout the sidebar and the top bar paint nothing and show this page ground; the content card is `--pageCard`, the first ladder rung, solid. At phone width the top bar is the pane with `blur(20px)` behind it. |
| `--ladder1` … `--ladder4` | [`tokens.css`](frontend/src/design-system/tokens.css) | The ground of a pane by depth: on the page, in a pane, two deep, then three deep or more. `surfaces.css` paints them. |
| `--ladder1Edge` … `--ladder4Edge` | [`tokens.css`](frontend/src/design-system/tokens.css) | The hairline of a pane and of its head, by the same depth. A pane reads its own as `--groundEdge`. |
| `--bgHover` / `--bgStrip` | `#d7ede5` / `#e3f1ec` | A pointer resting on a row; a toolbar or footer band on the ground. |
| `--bgChip` | `rgba(16,23,20,.03)` | The shipped name of the `--bg3` pill and keycap fill: the fill under a badge, a keycap, a segmented strip, the floor of a meter. It is see-through, so a chip reads one step deeper than any ground it lands on, an inset plate included. |
| `--line` / `--line2` | `rgba(16,26,21,.08)` / `.16` | The hairline between rows; the outline of a control, the axis of the spine. |
| `--textPrimary` / `--textSecondary` | `#182c28` / `#55645f` | Names, values and body / labels, meta, dates and placeholders. |
| `--accent` / `--accentText` / `--accentLight` | `#045647` / `#045647` / `#d7ede5` | The one filled verb; a link; the accent's tint, behind the current `Checklist` step and in the focus glow. |
| `--accentBrand` | `#045647` | The brand mark: the workspace chip, the app icon and the browser's title bar. One value in both themes. |
| `--ai` / `--aiText` / `--aiBg` / `--aiLine` | `#5b61d6` / `#3f45b0` / `rgba(91,97,214,.09)` / `.35` | The agent's filled verb; its label; the tinted row; the dashed edge of a staged row. |
| `--info` / `--success` / `--warning` / `--danger` / `--discovery` | `#0485f7` / `#17c964` / `#f5a524` / `#ff383c` / `#964ac0` | The five states, as a soft badge (the `Surface` of the tone behind a word, in its `Text` ink, with an edge in its `Border`), or as a solid one for a count and the one state that must not be missed. |

### Dark

The ground is `--bgPage #111816`, the darkest rung. Every other ground lifts above it, and only
`--ladder4` lifts past the hover step. A pane on the page (level 1) is
a solid `#1d2422` with a `#2f3835` edge. The ink is `#e1e8e6`, and `#adb9b6` for text that supports.

A pane in a pane lifts one step toward the light per level, up to `--ladder4` at level 4. That is
as light as a state chip's ground can go and still clear AA.

The accent goes up to `#48a58f` with dark ink (`#062d26`) on it, its text to `#6dc8b1`, and the
indigo text to `#a7adfe`. The chip turns around instead of copying the light theme: `--bgChip` becomes
`rgba(239,247,244,.09)`, because a chip on a dark ground can step only one way. The theme switch in three states moves between
them: `:root`, then `prefers-color-scheme` inside `:not([data-theme="light"])`,
then `[data-theme="dark"]`.

### How colour is spent

- **The ground is the page**. The sidebar and the top bar show `--bgPage` around the white page card (`--pageCard`). Panels in the card are the same white and separate by a hairline. The
  sidebar is never a green column, and there is no coloured bar on any screen.
- **At most one filled control in view**, in the accent: the move the page names. Every other button is
  a pane with an outline.
- **The indigo tint marks the agent's work**. The agent's read is a row on `--aiBg`. A staged change is a row
  with a dashed `--aiLine` edge until a human accepts it. Nothing else is indigo.
- **States are soft badges first**. A column of states is a column of soft badges, one weight down
  the page. The solid fill is for a count and the one state a reader must not miss.
- **A chip with no picture shows a tone**. Most records never get a logo or a picture. So the
  initials sit on one of the solid tones, keyed on the record's id. A chip's tone is the one colour
  that names a record and not a state, and it makes the record easy to find again. It is never indigo or
  danger red, and it never says the kind. A logo takes the place of the tone in full: it waits on
  the neutral card ground.
- **A chip's outline says its kind**. A contact, a lead and a colleague are round. A company, a
  partner included, is a square whose corner is a fourth of its side, as the rail's workspace mark
  is, at every size. A deal is a plus of four round arms, and a project has six sides, round
  corners and a point at the top. A logo or a picture takes its kind's outline. A reader
  still tells records apart by the names beside the chips, so the outline is never the only sign.

## 4. Type

Four families, which is the limit `check-font-lock.sh` holds. The third is for code alone. A mono
face made an amount or a date look like machine text. In a full row, it pulled the eye too much. `tabular-nums` gives a column the lined-up figures that mono was once used for.

The fourth is Fraunces. It sets the sentences Margince wrote on Home and in the Worklist (decision D5 of #14855). That is the greeting, a row's sentence, "Done for you" and a draft. Names, numbers, labels, buttons and the buyer's own words stay in the sans face. A reader sees at once which words are Margince's and which are the buyer's.

Fraunces is a variable face, and the product draws it at weight 400 only. The browser fits its letters to the type size (`font-optical-sizing: auto`). So a headline gets fine hairlines and a row's sentence gets fuller ones. Its `SOFT` and `WONK` axes stay at 0, the defaults of the shipped file, so the corners stay square and the letters stand straight. It has the Latin and Vietnamese letters, so it covers English, German and Vietnamese. It does not switch for Vietnamese the way the heading face does.

A rule reads it through `--fontFamilySerif` or the role tokens `--fontVoiceGreeting`, `--fontVoiceLead` and `--fontVoice`. `check-font-lock.sh` refuses the family named anywhere else. The product serves the face from its own origin and never loads a font from a third-party host.

The head of Home reads like the head of a paper's front page. Its type and spacing are in "The front page is one sheet" (section 7).

**Size answers the context; level answers the structure**. The size of a heading says what it
leads into, and where. Brand and sales pages sit at the top of the ladder. The title of a product
page comes below that, and the title of a component at the bottom. 

Which of `<h1>`–`<h6>` it is written as says where
it sits in the page. A user of a screen reader moves through the page that way: one `<h1>`, then
down, with no level skipped. Size may not decide level, and level may not decide size.

Body text has three levels on the same base. Each one carries the paragraph space that separates two
blocks of its own text. 

Weight is meaning. Outfit and Geist ship three weights, so a fourth would
be one the browser made up. Weight 400 is for prose. Weight 500 is for text beside a line icon, and
for most text inside a component. Weight 700 is for a heading, or for emphasis the text needs.

Everything is rem on the 1rem = 16px of the browser, so when a reader makes that larger, the product
grows with them. The three weights are named tokens (`--fontWeightRegular` / `Medium` / `Bold`) that
the size tokens read. All of the type (size, line height, weight, letter space) is declared in
`tokens.css` and in no other file. `frontend/census/rules/type-source.census.ts` fails a sheet or a `style`
value in code that spells any of the four by value.

**Almost none of it is in use yet**. `body` in `app.css` reads `--fontBody`, and that is all of it.
There is no `h1`–`h6` mapping and no class hook. The `.t-*` names in `base.css` are role hooks with
no rules on them. 

The tokens and the rules for using them live in
[`frontend/src/design-system/README.md`](frontend/src/design-system/README.md), which is what a
builder reads. So every size, weight, letter space and neutral ink in other parts of this file is a
target for that new build. The shipped sheet may not match it.

| Role | Family | Where |
|---|---|---|
| Heading | **Outfit** | Every heading, and the one line that names a record: its name, the Brief welcome line, the title of a zone, the agent's verdict word, the word of a reading and its figure. |
| Display figure | **Outfit**, tabular | The one figure a report view leads with, such as Sales won, at `--fontDisplayFigure`. It sits beside the line of how it was reached. It stays smaller than the greeting, so the readings and the first action fit the first screen. |
| Body and UI | **Geist** | Everything else, prose included. |
| Figures | **Geist**, tabular (`.t-num`) | Every amount, count, share in %, length of time and date in a row or a cell. An id is plain body type. |
| Margince's sentences | **Fraunces**, weight 400 | Sentences Margince wrote: the Home greeting, a row's sentence, "Done for you" lines and drafts. Never a name, a number, a label, a button or the buyer's words. |
| Code | **Geist** `Mono` | `<pre>`, `<code>` and `<samp>` through one rule in `base.css`, and the `.code-block` surface; nothing else. A `<kbd>` is body type. |

## 5. Space, shape, depth

- **4px base**, the current `--space-*` ladder, spent freely. The page gutter is 32px, and panes sit
  24px apart. A pane has 20px above and below its content and 26px at its sides. A zone title has
  12px under it.
- **Rows have room**. A list row has 13px above and below its content (about 48px tall with two
  lines). A table row is 44px, a sidebar row 38px, and a control 32px (28px in a row). The field
  rows in the details panel are 32px. The test for "gedrungen": if a reader could take two rows
  for one, the row is too short.
- **Type at rest is 13.5px on 1.55**, so a row's second line does not touch its first. Prose is 14px
  on 1.65 at 72 letters to a line.
- **A role with a class uses the class**: `.t-caption`, `.t-sub`, `.t-label`, `.t-eyebrow`, `.t-h3`
  and the rest, all in `base.css`. What each one draws is the new build in section 4, one role at a
  time.
- **Corners by role**:
  - 8px for a pane, the details panel, a reading card and a modal (`--r-lg`);
  - 8px for a board card and the agent's row (`--r-md`);
  - 8px for a control (`--r-control`);
  - 8px for a chip (`--r-sm`), and 4px for a keycap;
  - full for a pill and a monogram.
- **Depth is light first, shadow second**. A pane stands on the flat ground with a hairline edge;
  that is its height. On top of it, the shadow turns on what the thing is:
  - A surface (a pane, a card, a reading, a board card) and a control with a fill have a top side.
    They take `--shadow-rest`, one tight 1px/2px 5% layer. A ghost button casts one, because the
    pane is its fill. An icon button with nothing around it has no fill and casts nothing, and a text control casts
    nothing too.
  - A field is a place to put something, so it has a floor and takes `--shadow-well`, the same layer
    turned inside. That covers a text box, a textarea, a field shell, and anything that draws as a field,
    such as the search in the top bar. A reader reads the shape.
  - The `Select` button that opens the list breaks this rule. It holds a closed face instead of a place to type, so it
    is shaped like a verb and takes the resting layer.
  - A control closes the gap on hover, on press and on focus. A verb presses into the page, and a
    field's floor comes up to meet the pointer.
  - A popover, menu or drawer takes `--shadow-pop` instead.

  Nothing at rest glows, and nothing stacks a shadow under a shadow.
- A pane in a pane is one level down. A zone is a pane on the page, and a card in it sits on the
  next level's ground. Level 4 holds for anything deeper. `surfaces.css` gives each level its ground,
  so no component picks one. A dialog, popover, menu or side sheet keeps its own surface, and a card
  in it starts again at level 2.

### More, and less

One layout holds a record with nothing on file and a record with 40 deals. A pane is there only
when it has something to say. An empty zone is one line in its place with its verb ("No deals yet.
New deal"), and a withheld zone is its sentence. The order of zones never changes with content.

A thin company leads with the deep-read card where the 360 would be. A thin contact shows its readings
as "Not shown" without a tone, and says it has captured nothing. A full record has a limit, and never
grows past it:

- three rows and "N more" into the tab;
- five readings and no more;
- three claims in the 360 sentence;
- six stops on the spine, five in the folded thread;
- the lead row plus three in What needs you;
- `at least N` on a page that stopped short.

### Screen sizes

One ladder for every screen, on the product's current breakpoints:

- At 1400px the figures drop a size, and five readings stay in one row.
- Under 1200px the readings wrap and the two columns stack, and the tab strip scrolls in its own box.
  When the record row is under 900px wide, the details panel takes the full width above the sheet.
- Under 720px the head stacks (mark and name, facts, then primary + more), and readings go two per
  row. The spine and the map scroll from side to side in their own boxes.
- At 390px the phone bar holds, and so does the rule that a page never scrolls to the side.

Fixed widths are only for the details panel and the map; everything else is `fr`, `minmax(0, …)`
and `min-width: 0`. A page never scrolls to the side; the thing that is too wide scrolls inside itself.

## 6. The shell

```
┌────────┬───────────────────────────────────────────────────────────────┐
│ sidebar│ [ Search or run a command  ⌘K ]                             me │
│ (pane  ├───────────────────────────────────────────────────────────────┤
│  over  │ mark  NAME (display)  badges                  verbs, right     │
│  the   │       facts line                                               │
│ ground)│ tabs ──────────────────────────────────────────── [Details] │
│ Home   │ ┌ THE 360 ─────────────────────────────┐ ┌ details (300) ────┐│
│ RECORDS│ │ ● {name} · 360                        ││ │ Ask               ││
│ …      │ │ VERDICT  because · sources (hover)    ││ │ Details           ││
│ WORK   │ │ readings ┊ readings ┊ readings        ││ │ Contacts / Seats    ││
│ …      │ │ spine · · · gap · today · ahead       ││ │ Tags / Room / Docs││
│ ● agent│ │ the thread, newest first              ││ └───────────────────┘│
│        │ └───────────────────────────────────────┘│                      │
│        │ ┌ What needs you ┐ ┌ Commercial ┐ ┌ About ┐                     │
└────────┴───────────────────────────────────────────────────────────────┘
```

- **The sidebar is light, never green**. On a wide window (over `700px`) it paints nothing and shows `--bgPage`, as the top bar does. It has no edge, no shadow and no corner.
  The page is a rounded card against it (see Top bar). It is the same open and
  folded, and in dark it is the same ground with the lights down. A row, the fold row and the workspace head take the neutral `--railHover` tint under the pointer.
- **No dark ground**: no screen or mock paints the sidebar dark green or in the accent. The dark green
  `--bgInkField` is only for what passes over the page, such as a tooltip. The only accent in the
  column is the current row and the workspace mark of a company that has no logo of its own.
- **Its parts**: 256px open, 56px folded, and open is the default (the reader's last choice is kept).
  At the top is the workspace head: the company's mark in a 32px square and its name. The head has the
  top bar's height, so the mark and the bar's controls share one centre line. No card
  frames it; under the pointer it takes the rows' tint.
- **Its rows**: they come the rows, 32px each with an 18px icon. Their order is the
  one `frontend/src/app/nav.ts` holds, under the group labels Records, Work and Insights.
- **Its states**: the group labels are quiet sentence case. The current row is an accent tint with
  accent text, in medium weight.
- **The agent row**: it is pinned to the foot, with no chevron. Its orb sits on the icons' axis, and
  its line and the month's cost sit on the labels' edge. Under the pointer it takes the rows' tint.
- **The fold control**: it sits under the agent row. It is a row with the label **Collapse sidebar**
  while open, and an icon with a tooltip while folded. `⌘B` does the same, and a phone has neither.
- **Folding**: the column, the icons and the labels move as one. A label keeps one line and is cut at
  the edge, with its full text in the row's tooltip. A group label is hidden and takes no height
  while folded. On a window from `701px` to `1024px` with no stored choice, the sidebar starts folded.
  A stored choice wins both ways.
- The sidebar has no badges. The approval and task lists are lanes of the Worklist, which reports
  its counts on the page. Settings is not a row; it opens from the account menu.
- While a settings route is open, the sidebar shows the settings second level: Overview, then the
  subject groups. It has its own width and its own head. It is the same column showing a
  different list. The level names itself with the heading over its first group, and the way out of
  it reads "Back to app". The agent's orb stays at the foot.
- **Top bar**: 50px. On a wide window it paints nothing, with no hairline and no blur.
  The page below it is a card on `--pageCard`, with a `--groundEdge` hairline and `--r-lg` corners. The card
  touches the sidebar and the bar, and leaves `--space-2` free on the right and at the foot.
- **Top bar on a phone**: the page scrolls under the bar. The bar is see-through and blurred, with a hairline.
- **Top bar parts**: a row with no breadcrumb. A record page's Back control comes first, then the command
  field (`⌘K`), then the actions and the reader's monogram, pushed to the right. The bar's side padding is half the page gutter. The field's own padding is the full gutter, so its icon lines up with the page content. It is the app's one bar, and
  every screen has it, settings included. Nothing of a record sits in it: the record's head and details are in
  the page.
- **Record head**: a profile panel at the top of the details column. It holds a 72px mark, the name
  in the display face, one line of facts and the pills. Under a hairline the verbs follow as a row
  of round icon buttons. The verbs are the record type's base actions,
  never the task of the day:
  - a company: Write email · Log activity · Add task · more;
  - a contact: Write email · Call · Add task · more;
  - a deal: Write email · Log activity · Edit deal · more;
  - a lead: Qualify · Write email · Edit · Disqualify · more;
  - a project: Log activity · Edit project · more.

  **None of them is filled**. The head's verbs all have outlines, so the page has one filled verb.
  That verb is the move the call names ("Confirm the rate", "Reply on her thread"), inside What
  needs you, where its reason sits beside it. A lead is the one case apart: its Qualify is filled,
  because to qualify is the whole job of the record. The **more** button (a 36px circle with an
  outline and the three dots) holds Archive, Share, Merge and the rest.
- **Details panel**: a 340px card on the left, under the record head, always open. It stays in view
  while the sheet on the right scrolls. It holds Ask, and the fields as label and value rows. A
  value a machine read has the evidence underline, and an empty one has a lighter "Add …". It also
  holds the short lists that tell what the record is (contacts, seats, tags, the Deal Room, documents).
  The current product keeps its context column there, so a rep's hand does not move.

## 7. How the tool feels, and how a page is built

**The feel**. Calm, lit, and easy to read from far away. A rep opens an account, and in one screen
knows where it stands, what they owe, and what happened. The agent writes in one place on the page,
and says what it rests on. Every figure is in the same face and lines up.

Outside the Focus card's state light nothing glows, and the one
shadow anything rests on is too light to see as a shadow. It should feel like one folder open on a table in good
light; a dashboard is the wrong model.

**Five rules of structure**. Each one stops a shape a record page takes on as it grows. One such
shape is a fact with more than one home. A second is verdicts stacked above the list they should
lead:

1. **Every fact has one home**. If a deal appears in the readings, it does not also appear in the
   rail.

   If contacts are in the context column, they are not also a section in the work column.
2. **The zones are numbered in reading order**. A record page is five zones with a heading each.

   The number is the order a rep reads an account in, and a colleague can then say "look at 3".
3. **One list of what needs you**. The agent's read of the record is the lead row of that list, with
   no separate card above it.

   The agent's finds, the moves made by hand, the late tasks and the next meeting are rows below it, in
   order of need. A rep has one place to look and one place to clear.
4. **One timeline**. The spine (the axis that draws the gap to its width) heads the list of what
   happened, as one component.
5. **Context column: who and what is this**. Ask at the top, then the contacts, the fields, the
   tags.

   State and work stay in the work column, where the reading order is.

### Glance, then depth

The overview with the most room is the one that shows less. A record's overview has two depths, and
the one with less depth is the default.

**The glance** is the whole first screen. It keeps the open feel of the version with less on it. It
takes the product's own features back in small form: each one there, and none at full depth.

- The name at 32px in the display face sits beside a 56px mark. Both are centred on one axis, so a
  facts line that wraps never breaks the head. Then the facts with the live dot
  (`In conversation · Hamburg · Freight forwarding · 240 employees · Owner`), and three verbs. No
  badges past the standing, and no second line.
- **A quiet tab row** heads the record's column. It has no pane: one hairline runs across the
  column on the panes' edges, with a 2px accent line on it under the current tab. On a long tab the
  row stays at the top of the work column. So every tab page (History, Contacts, Deals, Tasks, Finance, Documents,
  Profile, Partner) is one click away. The links inside the panes ("All deals", "Full history")
  open the same tabs.
- **Five readings as cards with room**: 138px tall, with an upper-case label. Each has one figure at
  26px in the display face with tabular figures (22px under 1400px). One line of basis sits at the foot, with
  empty space between the cards.
  - **Every reading carries its evidence**: an "evidence" chip at the right of the label opens a
    popover on hover or focus. It shows what the figure rests on: the rows it adds up, the date it
    was read, and the account it is from.
  - **Every reading is a door**: the card opens the tab page that holds its rows. Open pipeline →
    Deals, Invoiced → Finance, Conversation and Last touch → History, Next → Tasks. The evidence
    chip does not.
  - Beside the 340px details card, a record page shows them with `StatStrip density="plate"`: 16px
    figures at medium weight.
- **The 360 as the first pane**, full width, on the same hairline as every other pane. It carries the
  record's name and "· 360" as the pane title, and the agent's word at 34px. Beside the word is one
  sentence whose claims are sources you can hover. The chip sits in the line on the agent's tint, and
  hover opens what it rests on. Then come the three rated measures and the spine.
- The thread is folded: "Read the thread · 5" opens the five latest messages inside the pane, and
  "Full history" is the History tab.
- **Left column**: What needs you, one list. Your move leads it as the agent's row: a title in the
  display face, one sentence, its sources, and the filled verb that does it. What the agent suggests
  is the second row of the same list. Then come the tasks, with the call as the task of getting ready
  for it. Below it, Deals, with three rows.
- **Right column**:
  - Ask as a pane of **prepared questions**: four the record can answer today (`What changed since I last looked?`,
    `Why is Rostock stalled?`). Each one is a row of full width on `--bg3` that turns
    indigo on hover. No free-text field until the answers are good enough to need one.
  - About: the lead sentence, one paragraph, its sources, and "Profile" for the rest.
  - Contacts as chips with a "+N".
- **The details panel is always open**, on the left under the record head, with the fields, the
  contacts and the tags. The sheet sits on the right.
- No zone numbers. Commercial and the rest of About are the deep overview, one click away, with the
  same panes.

**One home per fact, one word per screen**. The glance says each thing once. The readings carry the
figures, the 360 sentence carries the because, the spine carries the time, and the needs list
carries the verbs. "Your move" is a reading, a spine stop and the lead row's eyebrow. It is never a
second verdict word.

The 360 owns the only word in the display face on the screen, and that word is about
the record ("Good", "Live", "Promise overdue"). The needs list's lead is a sentence about you. The
way in sits on the facts line, because that is the first thing a rep needs before a call.

**The same depth on every record**. Contact, deal and lead follow the company glance line for line;
what changes is the content of each slot.

| Slot | Company | Contact | Deal | Lead |
|---|---|---|---|---|
| Live dot | In conversation | Your move (warning) | Your move (warning) | In motion |
| Facts | city · industry · size · owner · way in | title · employer · email · phone · way in | account · value · stage · close · owner · partner | title · company · email · source · owner |
| Verbs (base, never the task) | Write email · Log activity · Add task · more | Write email · Call · Add task · more | Write email · Log activity · Edit deal · more | Qualify · Write email · Edit · Disqualify · more |
| Readings | Open pipeline · Invoiced · Conversation · Last touch · Next | Whose move · Open promises · Deals she decides · Next meeting · She answers in | The money · The close · Stage · The contacts · Momentum | Company · Score · First response · Next · Your move |
| 360 word | Good | Promise overdue | Live | In motion |
| In the 360 | the spine | the spine | the stage stepper, then the spine | the ladder, then the spine |
| Needs-list lead | Your move | The move the call names | Margince suggests, then the staged change | Ready to qualify (no agent tint: a lead carries nothing the agent suggests) |
| Second left pane | Deals | The deal she decides, with the room | The buying committee, with the cover gap | The score as factors |
| Right column | Ask (prepared questions) · About · Contacts | Ask · Understanding her · Around her | Ask · What this deal is · Offers · Deal Room | Ask · If she is qualified · What she asked for |
| Tabs | Overview · History · Contacts · Deals · Tasks · Finance · Documents · Profile · Partner | Overview · History · Network · Deals · Meetings · Data & tools · Documents | Overview · History · Documents | Overview · History |

The test: a rep back from 7 days away reads the glance in ten seconds. They know where the account
stands, what happened last, what they owe, and what the agent suggests. Anything they do not need in that
time goes to the depth.

### The order of the zones

1. **Who**. Identity, the standing badges, one line of facts, the verbs.
2. **The 360**, built as the Focus card. One element, and the one place the page may look like a feature.

   It shows where the record stands and what happened, together. It opens with the indigo tile and
   "{name} · 360". The tile is the claim of who wrote it, so no sentence beside it says so again. Then,
   in order:
   - the verdict word in the display face, with its because-sentence and its sources;
   - the readings as cells;
   - the stage stepper or the ladder, where the record has one;
   - the spine and the thread, newest first;
   - a foot that says who wrote it.

   Its ground is the page's own pane in either theme. The state is light on it, never paint: a 2px
   top edge in the state's hue that rounds both corners and fades down the sides. A glow from that
   edge fades the same way, gone a third of the way down and a little stronger in dark. A good or
   won record lights in the brand accent, so the card never shows two greens. A record that needs
   action is amber, and risk and lost are red. A closed or archived record, or one with no rating,
   has no light and no edge.

   The status word keeps its own state ink, and the signal the status rests on is the one tile
   tinted in the state's hue (`--focusCauseTint`). The quote rule under the step takes a little of
   that hue.

   On its timeline the conversation is a wave behind the chips, in the accent: theirs filled above
   the axis, ours an outline below. Each mark adds one soft rise, so a week with many marks stands
   tall and a silence stays flat. The spine is ink, and Today is a ringed point. The wave draws in
   once when the page arrives, and not under reduced motion.

   Only the part that went wrong takes a state colour. An amber or red hairline marks the day the
   silence started, with its length in words beside it on a short tick. An overdue part runs red
   from its due day, its hairline and words drawn the same way. You can hover every claim on the
   timeline: a source chip opens the quote it rests on, and where the quote is from.
3. **What needs you**. One list. The move the call names is its lead row.

   The agent's finds, staged approvals, the reply that is owed, late and due tasks, and the next
   meeting are the rows under it.
4. **The money or the score**. Commercial on a company and a deal; the score on a lead.
5. **The slow-changing rest**. About on a company, understanding on a contact, and what the deal is
   and the buying committee on a deal.

The details panel is the same on every record: Ask at the top, then the panes that answer "who and
what is this".

**Tab pages**. Every tab in the strip opens a real page, in the same panes. On a company:

- History: the filter strip, then the **rail timeline** below.
- Contacts: the cover band, **the committee map**, and the list of contacts as a table with list, board and map
  cuts.
- Deals: the commercial band, and the deals table with won and lost.
- Tasks: tick, put off, open.
- Finance: five readings with their evidence, then three charts. **Invoiced by month** is bars, and the
  **overdue share** is a meter with its key. `Payment behaviour` is a line of days late per closed
  invoice, oldest first. Then come the recent invoices table and the line that names the
  provider and the last sync. Each reason finance cannot be read shows as a row, never as a zero.
- Documents: contracts, then files with category and origin.
- Profile: the details form, what they do, the facts Margince read with confirm and fix, linked
  records, data and tools.
- Partner: the partner program and its deals.

On a contact:

- History;
- Network (the best route, the ways in, **the relationship map**, what changed);
- Deals (the seats she holds);
- Meetings (next, with brief and room; past);
- Data & tools (the provider data at one point in time, and what Margince read);
- Documents.

On a deal: Documents and History. On a lead: History.

### The deep overview, record by record

Each numbered list below is a deep overview: everything a record can say, in order. The glance
draws its panes from them, and the tab pages carry the rest, one more click in.

### The company record

1. **Who**. Mark, name, lifecycle and relationship badges, and one line of facts.

   The facts are site · industry · size · owner · way in. Then one quiet line (last contact ·
   date added · captured by), and the verbs: Write email, Log activity, Add task, more.
2. **Where this account stands**. Health carries the call: the standing word, whose move it is, and
   the three rated measures behind its **Breakdown**.

   Beside it sit Open pipeline, Invoiced and Conversation, each a door into its tab. The glance
   draws five readings (see the table above), with the call of Health in the 360. `Not shown` and
   `Not assessed` stay apart.
3. **What happened**. The spine, then the recent rows. "N new since your last visit" sits in the zone
   head.
4. **What needs you**. The moment as the lead row.

   That row has an indigo ground, the verdict word in the display face, what it rests on, and the
   agent's action in the agent's fill. Then come the agent's finds, the late and due tasks, and the
   next meeting. The foot names what was hidden from the reader.
5. **Commercial**. Contract state, won and lost on one line. Then each open deal with its one short status
   line, then the project it is part of.
6. **About**. The dossier lead and paragraph, its source and how old it is, and the signals.

   Then the fit verdict, with a link to how Margince decided it.

Context column: Ask (with three prepared questions), Contacts (three, with who is in touch from our
side), Details (9 fields, mail capture included), Tags.

### The contact record

1. **Who**. Round monogram, name, the buying-role badge, title and employer.

   Then the glyph line (email, phone, city, LinkedIn, owner). Then the verbs, all with outlines:
   Write email (named for the way to send it when there is only one), Call, Add task, more.
2. **Where you stand with her**. One strip of seven.

   Overall (the pulse verdict, in its colour only when not withheld), Last inbound, Last outbound,
   In · out as counts, `Colleagues`, Next meeting, Consent.
3. **What was said**. `Conversation memory`, with its All / Email / Meetings / Calls / Notes cut.

   Each row shows replied or unanswered, and has a reply verb.
4. **What needs you**. The moment as the lead row, with its actions and how ready they are.

   Then the commitments and open loops as rows, with a read-only tick.
5. **The deal she decides**. Title, amount, stage, close, owner, the buying committee.
6. **Understanding her**. The relationship brief, then Priorities, Objections and Success as three
   rows, then the source and `Correct something`.

Context column: Ask, the waiting email, Details, Who knows her, `Consent & channels`.

### The deal record

1. **Who**. Mark, name, the status badge and the project chip, and the company and partner line.

   Then the three facts (Value, Stage, Owner) and the pulse sentence
   (`It's your move. They wrote last on 1 Sep, 3 days ago.`). Verbs: Write email, Log activity, Edit deal, more (Archive, Share,
   Reopen), all with outlines. The owed reply is the filled verb in What needs you.
2. **Where this deal stands**. The money (with the newest offer and its status).

   The close (days, forecast group, provisional or waiting). The contacts (engaged of total,
   champion named, single-threaded). The momentum (days since the last contact, stalled). Under them
   sits the stage stepper. Done stages are tinted, the current one is filled, and terminal stages
   come last. Beside it stands the rule that a terminal stage asks first.
3. **What happened**. The spine (meetings, calls, offers, the gap, today, the expected close).

   Then the rows, the agent's own stage change included.
4. **What needs you**. The Deal360 brief as the lead row.

   It holds the verdict word (Live / Drifting / Blocked / Cold), and the because-sentence with its
   citations in the line. Then the cover signals as chips, and "What to do next" with its one verb.
   Then `Read the full briefing`, the line that names who wrote it, and the verb to write it again. Then any staged approval (dashed,
   Accept / Dismiss), then the reply that is owed.
5. **Commercial**. The offers table (number, version, status, value, sent), with the FX basis in the
   zone head.

   Then its offer actions. Forecast and wait-until are edited in Details; custom fields have their
   own Details section.
6. **The buying committee**. The map: our circle, their seats, threads only to the engaged, and a
   dashed ghost per cover gap.

   Then the stakeholder table with role, contact, in touch or not, dates and edit. Add stakeholder sits in the
   zone head.

Context column: Ask, then Deal Room (state, invited, signed in, last seen, open). Then Who is on
this deal: seats with Engaged / No two-way contact, and who of ours carries each one. Then Related evidence,
and Documents.

### The lead record

A lead is kept apart from the contact graph by design, and the page says so. The ground carries the
accent tint as its marker, the badge reads "Lead", and the sentence that keeps it apart sits under
the identity. Nothing on a lead is indigo. The tint says "not a contact yet", which is a different
claim from "an agent did this".

1. **Who**. The monogram, name, the Lead badge, and title and company as text (a lead has no company
   record).

   Then email, LinkedIn, source and date, and owner. Verbs: Qualify (filled), Edit, Disqualify, more
   (Share).
2. **Where this lead stands**. Score (with its top two factors), and Status.

   Status shows how it was set: by hand, or on its own from a reply or a meeting. Then First
   response (the SLA verdict and the target), and Source. Under them sits the ladder: New ›
   Contacted › Engaged › Qualified › Disqualified. The terminal two open a dialog.
3. **What happened**. The spine from the web form to the demo on the calendar.

   Then the rows, the status change made on its own included.
4. **What needs you**. "Ready to qualify" is the lead row once the product has its evidence.

   That evidence is a reply or a meeting.

   That row carries the reason behind it, and `Qualify and open deal`. Then the reply that
   is owed, then the tasks.
5. **The score**. Explain this score: each factor with its points, decay and activity count, and the
   line that adds them up.

   Then what you know about this lead (the three questions, how you know, add to the score). Override
   score sits in the zone head.
6. **Details** live in the context column with Owner and the qualify preview.

   The preview shows `Merges into nobody` and the deal it suggests. They live there because a lead has
   few fields, and the page's work is the ladder and the score.

### The shell around every record

The sidebar folds to a 56px icon rail when the reader folds it. Labels come back on hover as
tooltips, and the agent's orb stays at the foot. The details panel sits on the left, under the record
head, and the sheet sits on the right.

### The timeline, as the tool draws it

History is a **rail** of entries. Each entry is a grid of four parts:

- the date in tabular figures, aligned right in a 76px column, with the time under it in `--ink4`;
- a 20px rail column with a mark on it, carrying a 1px `--line2` line that runs the full height,
  so the entries connect;
- the body;
- the verb slot.

The mark says what kind of thing happened. A solid 8px dot is a message, a hollow one a field
change, and an indigo one a change the agent made. A dashed indigo ring is a staged change, and a
24px glyph in a circle is a thread. The body opens with the kind in 10.5px upper case, the direction
words ("they wrote", "we sent", "both sides") and the contacts. Then comes the title at 13.5px 600.

Then comes **the text of the message itself**, cut to three lines. A timeline of subject lines is
a list of things you cannot read. Then a meta line (who wrote the summary, the file sent with it,
Restore).

A thread is one entry: its mark on the rail, and a card on the body side with the count and
the contacts. The messages sit inside it, newest first, each with its avatar, direction and two lines
of text. A hairline under each entry is the only line between them. There are no day headings; the date column
is the axis. The same rail, without the message text, is the folded thread in the 360.

### The spine, as the tool draws it

The spine keeps the product's own shape. Each stop is a column of four rows on one base line. They are the
date at 11.5px in `--ink3`, the **rail**, the title at 13px, and the detail. The rail is a 2px `--accent`
rule with a 9px filled dot at its start. So the rule to the right of a dot is the time that stop
covers.

The gap stop takes 1.5× the width, because on this axis the width is the waiting. Its date row is the
day count at 26px 600 in amber in the display face. It is the one count on the spine outside the body
face, because it is read as a word ("12 days") and set against nothing. Its rule is dashed amber, and
it has no dot, because nothing happened.

**Today is a marker**: a 2px × 15px black bar on the rail, with TODAY in 10.5px upper case and the
date under it. Its column is only as wide as its label. Right of it, the rule turns dotted grey and the
dots turn hollow with an accent ring. These stops have not happened yet.

A solid rule to a date nobody has reached would draw a day that has not come like one that has. An event dated today (the 14:00 call) is
an ahead stop after the marker.

### The relationship map

One drawing primitive, the product's `RelationshipMap`, on three pages, with its own shape:

- three columns of 184 / 200 / 184px with 72px gutters and 16px padding (744px; it scrolls to the side
  instead of getting smaller);
- node heights by kind: a colleague 40, a contact 60, a company 48, a deal 44, a gap 60;
- 8px between nodes, 20px between lanes, and a lane heading in 10.5px upper case.

Each node is a box with round corners on `--pane`, with the name at 13px 600 and a second label. A colleague
sits on `--bgPage`, a company has a 2px `--ink3` edge, and a deal an accent edge.

**A gap is a dashed amber box** naming the missing role, with `Assign` under it. It is the only
place the map draws something missing in a way a reader can count.

Edges are `cubic` curves. A route is a way in, and carries a band (strong: 2.5px accent; developing:
dashed accent; cold: dotted grey). Being part of a company or a deal is a 1px hairline (works there, on this
deal). A relationship nobody has measured is left out; the map never draws it as cold.

Selecting a node lights its strongest route in ink, and fades everything else to 35%. A 280px panel
on the right names the selected node, the best route with its evidence, and the other routes. It also
holds the one write the map offers: record that two contacts know each other, when the graph has seen it.

On the contact's Network tab, the lanes are our team, the target, and their company. On the
company's Contacts tab, they are our side, the account with its deals, and their contacts **by buying
role**. The roles come in the product's order: champion, `economic buyer`, influencer, blocker, user. A gap node marks
a key role nobody holds.

The deal keeps its small committee drawing beside the seat rows, for
looks only. It shows our circle and their seats, with 2px accent threads only to the engaged. The
quiet ones are hollow, and each cover gap is a dashed ghost.

### The Deal Room, two surfaces on one board

The Deal Room is the one thing in the product that someone outside it reaches. So it is two pages
that share one document board and nothing else.

**The side of the seller** is a page inside Margince, under the deal. Its head holds "Back to the deal",
the room's title, and a facts line. The facts are its state and end date, invited and signed in,
when a buyer last looked, and the steward. The verbs are View as buyer · Room access · more. A state band under the
head says the lifecycle in one sentence (`Live. Access ends on 31 Oct.`), with Pause, Set an end date
and Close beside it.

On the left: the title and welcome the buyer reads first (you can edit them). Then comes the
document board in its four groups: Commercial, Legal, Security & Privacy, Delivery & Operations. A thread and a
composer sit under each document, then the threads for the whole room. 

On the right: Room access,
what is shared and what is hidden, and the lifecycle. Room access lists every participant with what
they may do (view or comment), and whether they are invited, in use or revoked. It also shows when
each was last seen, and how many times they saved a file. A row menu sends a new one-time link, changes what they
may do, or revokes.

**The buyer's side is a public page** outside the Margince shell, reached from a one-time
link. It has no rail, no top bar, no seat, no inner price data, and nothing the link did not already
name. It is the one
page a client sees. So it reads like a small site that looks good, not like a form, on the flat
page ground, in a 1040px frame:

- **A hero**. The contact's mark and "Prepared for {company} by {steward}" sit on the left, and the
  live pill with the end date on the right. Then the eyebrow "Deal Room", the room's title at 40px in
  the display face, and the welcome at 16px. Under it, on the agent's tint, sits **"New since your
  last visit"**. That lists the new answers and the new versions of a file, read from the time
  the participant was last seen.
- **The documents as tiles**. Two tiles per row. Each has a page preview on `--bg3` with the file-type
  tile and an "N unanswered" mark. Then the title, group and page count, the thread count as a pill,
  and `Download`. On hover nothing moves; the edge turns accent.
- **Questions on the documents**, answered in place: each thread under its document's tile, with the
  composer for a participant who may comment. Then the thread for the whole room.
- **On the right: the contact** as a card (mark, name, role, `Write to Tim`, and **`Book a call`**
  into the page where a buyer picks a meeting time). Below it, **next steps written by the contact** as a small ladder
  (done, now, ahead), and who is in the room as chips.
- Sign out sits at the foot, with what the reader may do. `Powered by Margince`, fixed at the bottom
  right, is the only product mark.

The page has four states of its own, each with its way back and its contact:

- a link that does not work any more, with the one form (the email that was invited, and
  `Send me a new link`);
- paused;
- ended;
- closed (read-only; the record stands).

A seller who looks at the preview sees the same page with a line at the top, and can never
write.

### The pages that are not records

Every other page is the same shell. It has the top bar, a title in the display face, one facts line,
and verbs with the more button. It has five readings where the page has figures, and panes below. Each has its own content:

- the **Worklist**: one list in order of need, with a kind column (what happened / why now / what is
  at risk / the verb). It has scope and filter pills, the side pane about the selected row, and the
  team board;
- **Reports**: three reports, with "Explain this number" opening the plan and the rows on an indigo
  dashed pane;
- **Analytics Overview**: four readings, not five, and this is the one exception to the count. The
  context bar, the four readings, the sentences under them and the start of the list of what needs
  you all fit at 1366×768. A fifth figure goes below them or into a saved view;
- **Ask Margince**: the ask field, an answer as a pane like the 360 with its citations, the two-tier
  contract, and the passport steps;
- the **Project 360**;
- the **record lists**: the name, the view tabs and a count in secondary ink ("153 contacts · sorted
  by Name") share one row. The one filled verb ends it,
  and every other verb waits behind the more button before it. Under it, one toolbar row: the search,
  Board | Table where a list has both, and View at the row's end. Quick filters, where a list has
  them, sit under the toolbar as pills. Ticked rows put the bulk bar in the toolbar's place, at its
  height, with two or three verbs and the rest behind More;
- **Filters & views**: a library of saved views and lists in two panels, **Mine** and **Shared
  with me**, on one set of columns. Search and record-type pills sit above them. A filter is built
  on its own page, the predicate tree beside the records it finds;
- **Settings**: its second level beside the rail;
- the **Deal Room**: the document board with a thread per document;
- the `⌘K` palette: records, actions, screens, and "Ask Margince: …" always last, over a scrim that
  covers the whole frame;
- the drawer to write a message: the agent's draft with the note that an agent wrote it. You edit
  then confirm, send later, or link it again.

### The front page is one sheet

Home is the front page of a paper: *The Margince Daily*, and *The Margince Weekly* for the week. Each
edition is one sheet on the content card, the first rung of the ladder. Rules and white space part
its sections. A 1px ink rule runs over the nameplate and another under it. A thin rule runs under
each section head, and hairlines in `--groundEdge` run between the columns.

No section is a box. Your day, Day by day in the Weekly and Payments are sections with a head and
a rule like every other. Payments reads as a market table, parted by rules, in tabular figures.

This is a chosen exception to the zone rule. Everywhere else a titled box in a page's column is a
`Panel`. Section 1, "Everything as a box", and the `Card` row of the catalog say so, and
`census/rules/cardzones.census.ts` holds it. A `SheetSection` draws no box and no `Card` title,
so the gate does not read it. Do not put a front-page section back in a `Panel`.

The front page also takes two exceptions from section 10. The nameplate is centred, as a paper's is.
A section head and a story's kicker are set in all small caps, from `--fontSheetKicker` and
`.sheet-caps`.

**Paper.** In light mode the sheet is paper with a tint of the brand's green-grey, so it sits
beside the app's green chrome as one family. `tokens.css` sets these tokens on the scroller only
while Home is in it, so no other screen changes:

- the content card: `oklch(0.958 0.011 112)`;
- headings and text in the brand's ink: `oklch(0.31 0.026 172)`, 11.5:1;
- the secondary ink: `oklch(0.485 0.022 150)`, 5.6:1 on the sheet, 6.0:1 on a control's face and
  5.0:1 on an inset;
- rules and hairlines: the ink at 22% and 12%;
- controls a step lighter than the paper: `oklch(0.986 0.008 112)`;
- the Act now mark: `--actNowMark`, an amber that holds 3:1 on the sheet.

The accent, danger and state inks stay the app's, and dark mode keeps the app's own ground.

**Type.** One scale, and no Outfit on the sheet:

| Role | Type |
|---|---|
| The nameplate | Fraunces 56/64 (32/40 on a phone), `--fontVoiceGreeting` |
| Lead headline | Fraunces 40/44 (28/32 on a phone), `--fontSheetHeadlineLead` |
| Secondary headline | Fraunces 24/28, `--fontSheetHeadline` |
| Brief headline and every deck | Fraunces 18/24, `--fontSheetDeck`; a brief's deck in the secondary ink |
| The lead's readings | Fraunces 18/26 under a drop cap, `--fontSheetBody` |
| The sub-line | Geist 18/26, `--fontHeadlineLead` |
| Controls | Geist 14/20 or the control's own size, as the catalog sets it |
| Everything else under the sub-line: ear, index, byline, dateline, fold lines, section verbs, Payments, Notices, the strip's labels, figure labels, empty lines | Geist 12/16, `--fontBodySmall` |
| A section head and a kicker | Geist 12/16 in all small caps at weight 500, `--fontSheetKicker`; the head in the ink, the kicker in the secondary ink |

Under the sub-line the sheet has one size. Small caps, weight (400 or 500) and ink tell the roles
apart. Headlines and the sub-line set `text-wrap: balance`. Decks and the lead's body wrap with
`text-wrap: pretty`, and the lead's last two words are bound. A headline's dash stays with the word
before it. A figure stays with the word next to it ("Phase 2", "14 Dec", "1 day late"), and the
late part never breaks.

**Print marks.** The sheet prints its marks in Fraunces instead of drawing UI dots and arrows. A
story's state: ■ act now (amber), ◆ review (the accent), * suggested (indigo), □ scheduled and ◇
waiting (the secondary ink). A filled mark needs the reader, and an open one waits.

A verb that leads on closes on ▸ and stands at the story's end edge. Parts of a line are parted by
a middle dot. The lead ends on a tombstone ■.

**Drawn marks.** A link is marked by hand, the sign that is not a colour: a pen in the green ink
draws an underline, a circle or a box round it. Its words and its place pick the shape, so a
re-render never deals a new one, and two neighbours never share one. Only a short link takes a
circle or a box, and it then keeps to one line. A marigold highlighter lies under the one count in
the sub-line the reader acts on first, and the words on it take the ink. The marks draw once, on
first view, in reading order and within 1.5 seconds. Until its mark lands a link keeps a hairline.
Under reduced motion every mark stands drawn at once. A hover deepens the pen and never moves it.

Four inks: the ink, the secondary ink, the danger ink and the accent. The danger ink is for the
late part alone ("1 day late"), never the date before it. The accent is for links.

**Rhythm.**

- 4px within a line group: the line under a deck and the verb under it.
- 8px between the parts of a story and between fold lines.
- 12px under a section head's rule.
- 20px between briefs, with a `--borderSubtle` hairline in the middle.
- 32px between stories and between sections.
- 24px between the blocks of the masthead.

The column gutter is 24px on both sides of the column rule, and the sheet's margin is the same
24px. Every column, the centre too, opens on a small-caps head and its rule at the same height. So
the heads and the first kicker of each column stand on one line across the sheet. The centre's head is "Front
page" on both papers.

- **The masthead**: the ear line, the nameplate as the page's `h1`, the sub-line, then the index line
  and the verbs. The ear line holds the date, the edition and the switch between Daily and Weekly.
  The sub-line is plain prose: the greeting and one sentence, with at most one link. It always
  wraps in full, never cut. The index line is the page's only row of navigation. It names its
  scope ("Your deals:"), so no two totals on the page disagree.
- **The short masthead**: the full masthead is the default. A button beside the switch folds the
  nameplate into a folio line on the ear. It is one choice per reader for both papers, kept in the
  browser. The switch closes the first line of the ear on both papers and in both views. The button
  stands left of it, and the week control of the Weekly left of both (under them on a phone). So
  nothing moves between papers.
- **Edition**: the ear says when the edition was printed and when the page last read what it
  prints ("Edition of 04:08 · updated 14:31"). An edition from an earlier day says that today's is
  not out yet. Under the index one line says what changed since the reader last looked in this
  browser ("Since 09:40: 2 new, 1 changed · Show"), or that nothing did. With no earlier look it
  says what the edition can tell, or that it cannot. On a phone, Add task and Work through stand
  together in the one bar above the navigation.
- **Your day**: the paper's only time axis, an 88px strip under the masthead. It is a full-width
  section with its small-caps head and rule and no frame, as Day by day in the Weekly is. Its key
  is for a screen reader, and its late and any-time counts are words. A day with nothing on
  today's clock draws no strip. Its late and any-time counts then become words in the index line
  ("Today: Any time 10"). A record's history stays in the Worklist drawer.
- **Stories**: the front page holds work only. A lead comes first, then up to three secondary
  stories. Act now leads, then the rest that needs the reader now: Suggested, Review, a decision,
  overdue work. Then comes work only due today, such as a lead's next step, whose kicker says "Due
  today", never "Scheduled". Scheduled and waiting work is briefed at the side. A notice is
  printed only in Notices, with alike ones as one line.
- **Headlines**: a story whose record changed since the last look closes its kicker on a
  small-caps "new" in the ink. The headline is the record's name in Fraunces. It breaks a word only
  at its own hyphen, or anywhere when one word is wider than the column. Every record name is set
  in `<bdi>`, so a right-to-left name keeps its order. The byline, dateline and the late part share
  one line, and the verb sits under it. The lead prints its record's readings as one paragraph of
  prose under a drop cap, each reading a whole sentence.
- **Side sections**: a side section prints its briefs first, then the lines that fold the rest.
  Each such line gives a count and what they wait on ("3 more deals ready to buy · Show"), never a
  cut sentence. Text aligns to the start edge and breaks long words in decks and bodies by the page's
  language.
- **The end and the colophon**: the paper closes across the sheet, under every column and below
  where the column rules end. An end line comes first ("End of today's edition · Work through 37
  ▸"), under a rule as wide as the sheet. Then an imprint gives the time of the edition, who wrote it
  ("Written by Margince by fixed rules") and when its sources were read. Each part that failed adds
  a sentence after a small-caps "Correction". The Weekly closes the same way.
- **Your team**: a seat that may open a team's week reads one brief in the right column. It gives
  the team's last closed week in one sentence and a link to its Weekly. A rep reads none.
- **Columns**: three at 1:2:1 once the sheet is 1100px wide, with no side column under 17rem. From
  700px the centre stands beside one side column, and below that the page is one column. On one
  column the page sets the order of every part. With no side column, the centre keeps a 40rem
  measure.
- **Motion**: the sheet lays out at once, with no rise and no stagger. A finished story folds its
  height away, and what stands under it moves up over `--dur-move`. The button eases the
  nameplate into the folio line with `::view-transition` over `--dur-move`. The sub-line fades out
  and back in at its new measure. A press settles on `--ease-out` and never goes past its place. Nothing
  moves under reduced motion.

## 8. Components, said again in this language

The primitives in the catalog keep their names and `props`; this is how each one looks now.

| Component | Look |
|---|---|
| `Button` primary | `--accent` fill, `--textOnAccentControl` text (off-white `#f4faf7` in light, dark ink `#062d26` in dark), `--r-control` (8px) radius, `--controlHeight` (32px), `--fontWeightMedium`. One per view. |
| `Button` secondary | `--pane` fill, `--line2` outline, `--ink` text, flat. With only an icon, it is the same `--controlHeight` square for the more menu: there is one control size. |
| `Button` ghost | No outline, `--ink2` text; hover `--bg3`. |
| `Button` danger | An outline in `--bad`; fills only inside a `ConfirmModal`. |
| `TextInput` / `Select` | White, `--line2` outline, `--controlHeight`, `--r-control` (8px) radius; focus is a 2px accent ring. Label above at 12px 500; help text below at 12px in `--ink3`. |
| `Badge` | One size (20px: an 18px line inside a 1px edge, 12px 500, full radius), never in upper case. `soft` by default: the tint of the tone behind the word, in the ink of the tone, with a hairline of the same tone as its edge (the record's standing badges beside its name, a status in a row). `primary` is the solid fill with its edge left clear, for a count and the one status that must not be missed. A glyph, when there is one, sits left of the word; the agent's badge always carries the `Sparkles` glyph. |
| `Chip` | A fact a reader can use: a pill on the raised ground with a neutral hairline and a glyph, a link when the fact has a place to go, and a hover that says so. A badge is a tinted status, with an edge in its tone, that nobody presses. |
| `Panel` | Becomes a **zone pane**: the ground and edge of its level (`--pane` and `--paneEdge` on the page) and an 8px corner; inside, a title in the display face with its count and its verb, a hairline, and rows. `PanelPlate` is a row one level down from the pane. |
| `StatCard` | The **reading card**: the ground of its level with its hairline and an 8px corner, 138px tall. The eyebrow is its label, with the basis as words with a dotted underline at the end of the label. The figure is at 26px in the display face, tabular (down to 20px where five share a small row). The basis is at 12.5px at the foot. |
| `FieldGrid` / `FieldRow` | The field row in the details panel: a 96px label with its glyph in `--ink3`, the value in `--ink`, "Add …" in `--ink4` when empty, and the dotted evidence underline when a machine read it. |
| `ListTable` / `DataTable` | 44px rows; hairlines between rows; figures aligned right. Edge to edge inside its zone. A `ListTable` header is 12px 500 in `--textSecondary`, on one line, cut short with "…"; lines between columns show only in **Compact** rows; the name in the identity cell is 500 beside a 24px chip; a ticked row takes an accent tint. |
| `QuickFilters` | Outlined pills under a list's toolbar, one per set of filters. A pressed pill takes the inset ground, the control's line and a leading tick, so the state never rests on colour alone. 44px tall on a touch screen. |
| `RecordTabs` | Quiet: the open tab in `--ink` with a 2px accent underline, a neutral one on hover and never a fill; counts as plain tabular figures at the small body size. The page decides the rule under the strip: a record page draws one hairline across its column. |
| `SegmentedControl` | `--bg3` track, the pressed part white on the resting shadow, 12px. |
| `Modal` | White, `--r-lg` (8px) radius, `--shadow-pop`, a scrim of `rgba(24,24,27,.4)`. Five intents, each one a fixed width, but never wider than the glass: a confirm at 440px, a form at 600px, a drawer at 560px, a reading drawer at 880px, and the lightbox at 1240px. The drawers come in from the right with the same surface. On a phone a confirm stays a card over the scrim, and the rest become a full-screen sheet. On a desktop, a form, or a drawer with no bands whose body is one form stack followed by its action row, scrolls that stack, so the title and the actions stay put. A drawer with bands scrolls its body between its head and foot. |
| `EmptyState` | Aligned left in its own zone, `--ink3`, one sentence and one verb. A record list's empty line is the same: left-aligned at every width, with the verb as a link after the sentence ("No deals yet. New deal"). A list the reader's role cannot read says so in that line, with no tabs, count or pager above it. |
| `Callout` | A card on a soft wash of the tone's colour. The glyph of the tone and the heading sit on one line, with a body below if there is one. The glyph is in the ink of the tone: a filled Material mark, except `ai`, which keeps the lucide `Sparkles`. The heading (bold) and the body are in plain ink. The verbs are aligned right at the end of the heading line, with the dismiss after them. A callout must have a heading; a heading alone is the most common callout. In a narrow card the verbs drop under the words. Six tones: `info`, `success`, `warning`, `danger`, `discovery` (new to this reader; no verdict) and `ai`. Borders inside the card follow the wash. No `className`. |
| `StagingCard` / `DecisionCard` | The agent's row: `--aiBg`, `--r-md` (8px) radius, the indigo mark on its own tile (no label beside it: the tile is the claim), the verdict word at 15px 600 (amber when warning, green when calm), the sentence in `--ink`, `What this rests on · n sources` in `--aiText`, and the agent's verb in `--ai`. A staged change is a row with a dashed `--aiLine` edge, Accept and Dismiss. |
| `Kbd` | 10px legend on a 20px cap, at least 20px wide, with a `--line` outline and a 4px radius. On the search field and the ask field. |
| `Spine` | The product's own spine: per stop a date, a 2px accent rule with a 9px dot at its start, a title, and a detail. The gap stop is at 1.5× width, as a 26px amber day count over a dashed amber rule with no dot. Today is a 2px black bar with TODAY and the date under it, and dotted grey and hollow dots come after it. |
| `RecordTimeline` | The rail: a 76px date column in tabular figures, and a 1px rail of full height with a mark per kind (solid, hollow, indigo, dashed indigo, a glyph in a circle for a thread). Then the kind in upper case, direction words, title, the message text cut to three lines, and a meta line; threads as a card on the rail. |
| `RelationshipMap` | Three lanes at 184/200/184 with 72px gutters; nodes with round corners by kind, and a dashed amber gap node. Route edges have bands, strong / developing / cold, and being part of something is a hairline. A selected node lights its route and fades the rest. A 280px panel holds the best route and the one write. |
| `EvidenceMark` / `Citations` | A **source chip**: `--bg3`, 11.5px, a note glyph and a short label ("email · 1 Sep"). On hover or focus it opens a popover with the quote it rests on, in an indigo block ruled on the left, and the origin line under it. Every claim the agent makes carries them; they are how a reader checks the 360 without leaving it. |
| `Stepper` | Steps as 24px pills on one line, with a `›` between: done on `--accentBg`, the current one filled `--accent`, and the rest with outlines. The rule ("A terminal stage asks first") sits at the right in `--ink4`. |

## 9. Motion

The current times stay: `--dur-tap` 90ms, `--dur-state` 140ms, `--dur-move` 200ms, and
`--dur-enter` 360ms with a 40ms stagger. `--dur-draw` 400ms draws a line across a card, and
`--dur-sheen` 2400ms is the slow light over a card that loads. The curves `--ease-out` and
`--ease-spring` stay too. What this language adds is where motion is *spent*:

- A page's sections come in with the stagger, from a resting state you can see (an 8px move up and a
  fade), never from `opacity: 0`. Home is the exception: its sheet lays out at once ("The front
  page is one sheet").
- A row lights up on hover in `--dur-state`; nothing else on a row moves.
- The agent's card, when it arrives, draws its dashed edge in over `--dur-enter`. That is the one
  show of motion, and it reports a fact: a proposal just landed.
- While it loads, the Focus card holds its place with grey copies of its own blocks under one slow
  light. On a record's first read its edge grows from the centre, and its blocks arrive with the
  stagger. Its timeline draws left to right, with Today last. A fine pointer lights the edge and a
  soft glow in the state's hue, and nothing moves for it.
- A reading whose value changed counts to the new figure over `--dur-move`. A row just saved lights
  `--accentWash` once and fades over `--dur-enter`.
- Only `transform` and `opacity` move, with one case apart: a page column that arrives or leaves
  (the sidebar rail, the record's details pane). It moves on its own grid track, and the gutter beside
  it, over `--dur-move`.
- That move is short, and a reader makes it many times a day. The work column next to it has to change its layout
  as the track goes, instead of a pane moving over it and covering it. Nothing else
  moves its own layout.
- `prefers-reduced-motion` takes every one of these to its end state at once.

## 10. Restraint: what a screen in this language does not do

- Does not pick a pane's ground by hand. How deep the pane sits picks it (section 5).
- Does not cast a shadow of its own, a glow or a gradient. The Focus card's state light (section 7, zone 2) is the one exception. The resting layer is `--shadow-rest`, from the token, and never from a rule that spells
  its own. The only tinted thing inside a pane is the agent's row.
- Does not say a fact twice. One home per fact; the rest are links to it.
- Does not fill a button, a row or a surface with the accent. The one primary verb and the current
  row of the sidebar are the only cases.
- Does not tint anything indigo that a human wrote.
- Does not set a number in the proportional face.
- Does not centre a title, a section or a table. The front page's nameplate is the one centred title.
- Does not use upper case outside an eyebrow, a reading label, the kind in the timeline and the front page's small caps. Does not use
  weight 700 outside a heading and a few cases of emphasis.
- Does not add a fifth typeface. Does not set a label or a buyer's word in Fraunces.
- Does not use an emoji glyph, a gradient hero, or a shadow under a shadow.
- Does not make a component that the catalog already names. Search the tree first.

## 11. Putting it in place

The step-by-step plan, PR by PR, is
[docs/how-to/adopt-the-design.md](docs/how-to/adopt-the-design.md). It names the gates each step
must keep green, and the five record pages zone by zone with every state they carry. It also names
the features a new look must not drop. The order:

1. tokens and type;
2. the small parts (`atoms`);
3. the record primitives and the shell;
4. company as the reference page, with its `e2e` tests written again;
5. contact, deal, lead and project;
6. the tab pages and the maps;
7. the rest, one screen at a time.

## 12. Check list for a new screen

- [ ] The display face on the name, the zone titles, the verdict and a reading's figure; nothing else
      uses it.
- [ ] Every figure is tabular (`t-num`), aligned right in a column; mono only on code.
- [ ] Every zone is one pane with a title, a hairline and rows. The only shadow at rest is
      `--shadow-rest`, and no rule spells one by hand.
- [ ] One control in view with the accent fill.
- [ ] Anything an agent wrote is a row on `--aiLight` carrying the indigo mark. A row that asks for
      something says "Margince suggests", but never over the answer that nothing needs doing. A
      staged change carries a `--aiMed` dashed edge until a human accepts it.
- [ ] A withheld section says "Hidden from you"; an empty one says what to do.
- [ ] Checked in both themes, with the sidebar folded, and under 900px, where the details panel stacks above the sheet.
- [ ] The page carries every section the current screen draws (section 7), or says which it dropped
      and why.
- [ ] Every control is from `frontend/src/design-system/`; the catalog table names anything new.
