<!-- prose:plain -->
<!-- describes: frontend/src/features/companies/partners.form.tsx frontend/src/features/companies/partnerdeals.tsx frontend/src/features/companies/partnercommissions.tsx frontend/src/features/companies/commissiondecide.tsx frontend/src/features/deals/dealpartner.tsx backend/internal/modules/commissions -->
# Partner programs

## In short

Some deals come to you because someone else brought them. It may be a company
that told its customers about you, or a consulting company that sells you to
them. It may also be a hosting company whose customers need your software.

A partner program is how you keep track of those partners and what they have
earned. In Margince you can:

- Make a company a partner and record what kind of partner it is.
- Agree a share: 15%, 20% or 25% of the deals they bring you.
- Name on a deal the partner who brought it, and say what they did: brought
  it to you, or helped with one you already had.
- See what a partner has earned. Win a deal they brought and Margince works out
  their share by itself.
- Answer "what have we earned?", the question every partner asks in the end,
  from one screen on their company page.

Partners cannot sign in to see their own numbers; see
[What this cannot do](#what-this-cannot-do).

Margince does not pay anyone. You pay a partner in your finance system.
Margince keeps the record of what was earned, agreed and paid. Marking a line
**Paid** here says your finance system already paid it.

Below, one deal is followed from start to end. For every partner field and
stage, see [Partners and commission](partners.md).

## The one thing to get right

An ordinary deal has one company in it: the one buying.

A partner deal has two:

- the **customer**, who is buying, and
- the **partner**, who brought it to you and gets a share.

They are different companies. If you find yourself putting the same company in
both, stop: that is a company buying for itself, and no one is owed anything.

Margince keeps the two apart. A company's **Deals and projects** tab shows what
*it* is buying. Its **Partner** tab shows what it has *brought you*.

## 1. Make a company a partner

1. Open the company and choose **More actions** → **Set up partner program**.
2. On **Make this a partner**, pick the **Partner kinds** and the **Margin tier**.
3. Choose **Create**.

**Partner kinds**: what sort of partner they are. **Hosting** if they run the
software for their customers, **Consulting** if they help them and bring you
in. **Strategic** is for a broader alliance, and **Referral** for those who
send you customers.

**Margin tier**: their share of the deals they bring:

| | |
|---|---|
| **Intro (15%)** | they only bring in the customer |
| **Active collaboration (20%)** | they work the deal with you |
| **Partner closed (25%)** | they close it on their own |

If the tier is still empty shortly after a win, they earn nothing on that deal.
Deals still name them, but no money is worked out. Margince will not guess a
rate you have not agreed, and nothing warns you either, so set it here. Only
some roles may set it.

The other fields are for running the relationship, not the money.
[The handbook explains each one.](partners.md#what-do-the-partner-fields-mean)

## 2. Say who brought the deal

Open the deal and choose **More actions** → **Edit details**, or do it on
**New deal**, under **More details**.

**Referring partner**: who brought it. Only partners are offered, so you cannot
pick an ordinary customer by mistake.

**Partner attribution**: this field appears once you have picked a partner.
Choose one:

- **Sourced the deal (earns commission)**: they found it.
- **Influenced an existing deal (no commission)**: they helped, and it is
  recorded, but there is no share in it for them.

If you leave **Partner attribution** empty, Margince counts it as sourced, which
is the usual case.

Set **Company** to the customer and **Referring partner** to the partner. The
deal page then shows the partner as **Partner**. On **Deals**, you can also add
a **Referring partner** column to the list under **Columns**.

## 3. Win it

Move the deal to **Won** as you normally would: drag its card into the Won
column.

If there is no signed contract on the deal, Margince asks **"How was it
won?"** (**Verbally, in person or by phone**, **On a purchase order**, and so on). That is a record
question, not a commission one. Any answer lets the win through; **Other** also
asks for **Details**.

The box may also ask for **Work starts on**, **Contract length (months)** and
**Billing**. Fill them in, then press **Confirm**. To fill them in later, press
**Skip for now** instead ([Deal billing](deal-billing.md)). Winning the deal is
what earns the partner their share.

If **Win review** opens next, answer its questions and press **Save review**, or
press **Cancel** to leave it out. It does not change the win or the share. You
can also [write it later](the-pipeline.md#the-outcome-review).

## 4. See what they earned

Back on the partner's company page, the **Partner** tab now has two more parts
under their record.

**Partner deals**: the deals of other companies that came through them, open,
won or lost, with the customer each one was for. The partner's own
**Deals and projects** tab does not show them, because they belong to the
customers.

**Commission**: what they have earned. There is one line per deal, with the
amount, the rate, and the deal value it came from. A €10,000 deal at
**Partner closed (25%)** shows **€2,500.00**.

Both the deal and the customer are links, so you can follow any number back to
the work behind it. The line appears a second or two after the win;
load the page again if it is still empty.

## Reading the commission lines

Every line has a status. A line starts as **Accrued**: earned, not yet agreed.
[The handbook lists every status](partners.md#the-commission-panel).

To change the status of a line:

1. Press **Approve** on an **Accrued** line.
2. Press **Mark as paid** on an **Approved** line, once your finance system has
   paid it.
3. Press **Reverse** on a line that should not stand, and give a
   **Reversal reason**.

Each asks you to confirm first, because pressing the same button again does not
undo it. The reason stays with the line, so you can explain it to the partner
later. If your role cannot decide commission, the column reads
**No permission to decide**.

**Outstanding** sits above the lines: everything accrued or approved, added up
per currency. Two currencies are never added together.

Opening a won deal again does not delete the commission. Margince adds a
**Reversal** line and marks the first one **Reversed**, and both stay on the
page. Win it again and a new line appears. So a deal that was won, opened again
and won again shows three lines, and that is correct.

The rate is fixed when Margince adds the commission line, a second or two after
the win. Move a partner to a different tier and it changes the lines that come
after. It never changes a line that is already there.

## What this cannot do

- **Margince does not move money.** Approving and marking paid are records:
  they say what your finance system has agreed and paid.
- **Partners cannot see any of this.** There is no partner sign-in. When a
  partner asks what they have earned, someone on your side opens their company
  page and tells them.
- **No tier, no commission.** If the partner has no **Margin tier** shortly after
  the win, no line appears, with no warning. If you expected one and see none,
  check the tier on their **Partner** tab.
- **No amount, no commission.** A won deal with no
  **Total we bill over the whole contract** adds no line, with no warning.
- **An AI assistant cannot set the tier.** It can ask to make a company a
  partner; see
  [what an AI assistant may do](partners.md#can-an-ai-assistant-set-up-a-partner).

## Where to next

- [Partners and commission](partners.md): every field, stage and status.
- [The pipeline](the-pipeline.md): how deals move.
