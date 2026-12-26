<!-- prose:plain -->
<!-- describes: frontend/src/features/deals/offers.tsx frontend/src/features/deals/offers.lines.tsx frontend/src/features/deals/offers.linetable.tsx frontend/src/features/deals/offertemplates.tsx frontend/src/features/deals/products.tsx backend/internal/modules/deals/offer_lifecycle.go backend/internal/modules/deals/offer_totals.go backend/internal/modules/deals/offer_linesnapshot.go backend/internal/modules/deals/offer_recurring.go backend/internal/modules/deals/offer_issuer.go backend/internal/modules/deals/offer_pdfissuer.go backend/internal/modules/deals/producttranslation.go backend/internal/modules/deals/taxrate.go backend/internal/modules/deals/offer_linetax.go frontend/src/features/settings/taxrates.tsx frontend/src/features/deals/deal360/deallines.tsx frontend/src/features/deals/offers.fromdeal.tsx frontend/src/features/deals/offers.summary.tsx backend/internal/modules/deals/deallines.go backend/internal/modules/deals/deallinefigures.go backend/internal/modules/deals/offerfromdeal.go backend/internal/modules/deals/proposalstage.go backend/internal/compose/proposalstage/proposalstage.go backend/internal/compose/dealstatus/adviceevidence.go frontend/src/components/filerowverbs.tsx -->
# Offers and the rate card

An **offer** in Margince is the document with prices that you give a buyer. It belongs to a deal. Once it has been sent, you do not edit it; you make a new version of it instead.

An offer starts in the deal's currency, and while it is a draft you can change it. The currency belongs to the offer; changing the deal's currency later does not change it.

### How do I price a deal from its products?
To price a deal from its products in Margince, open the deal and click **Price from products** on the **Products** card of its **Overview** tab.
1. Pick a product under **Add a product**, or type a **Custom item** and click **Add item**. Each product in the list shows its SKU and rate card price. A picked product starts at that price when the price is in the deal's currency.
2. Fill **Quantity** and **Selling price** on each line, and say whether it is paid once or repeats. Set **Tax %** and **Discount %** where the line needs them. A product line with no tax rate takes the product's own. A custom item with no tax rate carries no tax.
3. Click **Save products**.

The deal's value is then the net of its lines, without tax: 100 pieces at €2 make a deal worth €200. A line that repeats counts once for each period agreed. Once a deal has lines, **Edit products** on the same card changes them.

If the deal held a value somebody typed, the editor says: "Saving replaces the typed value of …". The old value stays in the deal's history and is not added to the lines.

While a line has no quantity or price, the card says "Pricing incomplete", with the part that has a price so far. The deal then has no value, not zero, and cannot be won until every line is complete.
A deal priced from its products refuses a typed value and a hand-set product list. Change its lines instead.
Also called: line items on a deal, deal products, quote lines before the quote.

### How do I bill a one-time deal line after work starts?
On the deal's **Products** tab, set a one-time line's **Billed in month**. Month 1 is the work start month; an empty value also means month 1. Use month 4 or month 7 for later payment stages. The field belongs only to one-time deal lines. It does not change a line's contract value.

### How do I set which products a deal sells?
To set a deal's products by hand in Margince, open the deal and choose **Set products** on the **Products** card of its **Overview** tab. Pick each one under **Add a product**, give its amount, and choose **Save products**. Product reports count the deal under the products listed there. When an accepted offer set them, saving replaces the offer's list. Saving an empty list takes the offer's products again.
Also called: deal products for reporting, product split, which product a deal is for.

### How do I create an offer for a customer?
To create an offer in Margince, open the deal and click **New offer** in the **Offers** panel on its **Overview** tab.
1. Open **Deals** in the sidebar and open the deal.
2. Click **New offer**. Margince creates a draft offer in the deal's currency and opens it.
3. Click **Edit header** to set **Valid until**, **Template**, **Buyer company**, **Intro text** and **Terms text**. **Valid until** takes today or a later day.
4. Add lines under **Line items** (see the next question).

If the deal has no currency yet, the button is turned off and says: "Set the deal value first. An offer uses the deal’s currency."
In every state, the top of the offer shows its deal, buyer company and version. It also shows **Valid until**, language, template, intro text and terms text.

To drop a draft made by mistake, click **Discard draft** and confirm. The draft is archived and leaves the deal's **Offers** panel. Opened by its link, an archived offer reads **Archived** and cannot be changed.
Also called: quote, quotation, proposal, estimate.

### How do I make an offer from the deal's products?
On a deal priced from its products, **New offer** copies the deal's lines into a new draft. You do not type them again. Each product takes its name in the offer's language. The offer says "Made from the deal's products", and its lines change only through the deal.

When the deal changes later, the offer says "The deal changed since this offer was created". A draft then shows **Refresh from deal**, which takes the deal's lines again and keeps the header. A sent offer stays as it was: use **Regenerate revision** for the new terms.

**Accept** on such an offer records the buyer's answer and leaves the deal's value to its lines.
The deal's value has no tax. The offer works out its tax on the day you send it, so the two can show a different gross.

### How do I add a product or a line to an offer?
To add a line to an offer in Margince, open the draft offer and fill the **Add line** row in the **Line items** panel.
1. Choose **Pick product** to copy a product from your rate card, or type the line yourself. Each product in the list shows its SKU and its rate card price.
2. Fill **Description**, **Unit**, **Quantity** and **Unit price**; set **Discount %** and **Tax %** on the added line.
3. For a line that repeats, set **Billing** to **Recurring**, a **Billing period**, and **Periods** agreed.
4. Click **Add line**. To take a line out again, choose **Remove line** on its row.

A line needs a **Unit price** or a picked product; a picked product with no price typed takes its rate card price. Type an amount as 1234.50 or 1234,50, never as 1,234.50. An amount the field cannot use stays in the field with the reason under it.

Each added line keeps its **Billing**, **Billing period** and **Periods** in its row, and you can change them there while the offer is a draft. A line made **Recurring** saves once it has a **Billing period**. A change the offer refuses stays in its field, and the reason shows under that line until a change to the line saves.
You can add or remove lines only while the offer is a draft. After that, and on an offer made from the deal's products, **Line items** lists the lines without controls.
Also called: line item, position, add an item to a quote.

### How does a proposal I emailed show on the Offers card?
A proposal your side sent by email shows on the **Offers** card of the deal's **Overview** tab, beside the offers made in Margince. It shows as a row that opens the file. The file is not an offer: it has no price, and it does not move the deal's stage.

A file is listed when the email is filed on the deal, your side sent it, and one of these holds:
- Someone marked the file **Proposal/Offer**.
- The file still has the mark **Email attachment** and is a PDF or an office document. Its name also says proposal, offer or quote: `Proposal.pdf`, `Angebot_v2.pdf` or `Báo giá.pdf`. An image such as `Proposal.png` is not listed this way.

A mark you set always wins. A file you marked **Proposal/Offer** is listed whatever its name and file type. A file you marked **Other** or as a contract is not listed, whatever its name. Without your mark, a name that says only contract or agreement keeps the file off the card. So does a name that also says invoice, receipt or newsletter: `Invoice_offer.pdf` stays off until you mark it. Those files stay under **Documents**.

The card lists the 25 newest of these files. An older one stays under **Documents**.

To list a file with another name, open **Documents** on the deal. If you may edit emails and change the deal, open the **⋯** menu on the file, choose **Change category** and pick **Proposal/Offer**. To take a wrongly listed file off, pick **Other**. The **Offers** card updates when you save.

If you may not edit emails, the menu has no **Change category**. If you may not change the deal, the file has no menu at all. Ask a colleague who may do both. A file in an email you may not open does not show.
Also called: quote I sent by email, proposal PDF on the deal, why is my proposal missing from the offers.

### How do I send a quote to a customer?
To send an offer in Margince, open the draft offer and click **Send**, then confirm "Mark this offer as sent?". Sending marks the offer as sent and locks this version for good. To change it later, click **Regenerate revision** for a new draft.

**Send does not email anything.** Nothing leaves Margince when you click it; it records that this version is the one you are sending. To get the offer to the buyer, click **Render PDF** and open it with **View PDF**. Then send that file yourself: added to an email, or uploaded to the deal and added to its [Deal Room](deal-rooms.md). You cannot send an offer with no lines.

You cannot send an offer, or make its PDF, if its buyer is a company you cannot open. Ask the company's owner to share it with you, or ask an administrator for company read access.

Send removes a PDF made from the draft, so make it again after sending; the new file shows what was sent.
Also called: email the proposal, issue the quote.

### How do I print or download an offer?
To print an offer or save it as a file, open the offer and choose **Render PDF**, then **View PDF** once it shows. Print or download the PDF from your browser; Margince has no print button of its own. The PDF holds the offer's valid-until day, intro text, lines, totals and terms text, plus the template's header and footer.

Each line on the PDF shows its quantity and unit, unit price and discount, then its own net, tax rate with tax, and total. Amounts use the number format of the offer's language. A line never splits across two pages, and each page is numbered.

The **View PDF** button does not show when the offer's buyer is a company you cannot open, because the stored PDF may print its name. This is true even for a PDF you made yourself. Changing a draft's buyer removes its PDF; make it again for the new buyer.

Also called: print a quote, offer PDF, download the proposal, export an offer.

### What happens after I send an offer?
After an offer is sent, Margince waits for you to record the buyer's answer; the buyer cannot accept or reject it inside Margince. A sent offer shows three buttons:
- **Accept**: "Mark this offer as accepted?" The deal value and currency are updated to match this offer.
- **Reject**: "Mark this offer as rejected?", with a **Reason (optional)** you may fill or leave empty.
- **Regenerate revision**: starts the next version as a new draft, for an answer to the buyer or a change.
An accepted or rejected offer has no more buttons. **Render PDF** stays there in every state. **View PDF** shows once a PDF has been made, unless the offer's buyer is a company you cannot open.
Also called: the customer said yes, quote declined, revise the quote.

## What an offer holds

An offer holds a header (buyer company, template, valid-until date, intro text, terms text) and a list of lines.

Each line holds a position, a description, a unit, a quantity, a unit price, a discount %, a tax rate, and its own total. A line may be picked from a product, or typed from nothing.

You can edit the header and the lines **only while it is a draft**. After that the offer is a record of what you sent.

To change the order of the lines, drag a line by its handle, or select the handle and press the up or down arrow. The other lines move to make room, and the lines are numbered from 1 again.

## How the money is worked out

Margince works out offer totals in whole units of the currency's smallest unit (such as the cent). The only rounding is the one on each line, below.

For each line, in this order:

1. **Net** = quantity × unit price, with the discount taken off.
2. **Tax** = net × the tax rate.
3. **Line total** = net + tax.

Each line is **rounded first**, then the lines are added up. So the offer's totals always match the lines a buyer can read off the page, to the currency's smallest unit.

The offer's **Net**, **Tax** and **Gross** are those totals.

### Recurring lines

A recurring offer line names how often it repeats: monthly, every three months, every six months, or yearly. It also names how many periods the buyer agrees to. A line can also be paid only once.

Two more numbers then show:

- **Annual recurring**: what the recurring lines come to in one year. It is worked out from
  **net**, not gross.
- **Committed net**: lines paid once in full, plus each recurring line times
  the periods agreed.

A line with no billing type counts in **neither** number. The two numbers show only when something repeats; an offer with nothing that repeats shows neither, instead of two zeros.

A line with no price is marked "unpriced, excluded from total". It is not counted as free.

## Send, accept, reject and revise

**Send** fixes the exchange rate and the tax rates on the offer. It also records who the buyer and the seller were in law at that time. It sends nothing to the buyer.

**Accept** sets the deal's amount and currency to the offer's net total, the figure without tax, because a deal's value never includes tax. A deal that lives on its lines keeps the value of its lines. It needs permission to change both the offer and the deal.

**Reject** takes a reason you may leave empty. The reason is kept in the audit log, not on the offer.

**Regenerate revision** creates the next version as a new **draft**. It copies the header and every line word for word, and marks the old version as replaced. The **template** is not carried over, so pick it again before you make the PDF. Prices are not updated from today's rate card: a price that changed last week does not change the offer you already sent. A line with a **Tax category** takes today's rate in the new version; a typed rate stays as it was.

Where AI drafting is set up, it may also add lines to the new draft from what the deal has on record. When it adds none, or the AI cannot answer, the draft is still made, and Margince says "Copied without AI changes."

You can make an offer **PDF** at any point, draft included. Where your Margince has no file storage set up, it says "PDF export is not set up".

The PDF prints the offer's own **Intro text** above the lines and its **Terms text** under the totals. It leaves either part out when it is empty. The terms always come from the offer, never from the template.

The PDF prints text in Latin letters, Vietnamese included, and in Greek and Cyrillic letters. It cannot print Chinese, Japanese, Korean, Arabic or Hebrew, nor picture characters. **Render PDF** then makes no file and names the characters it cannot print, so change them and make the PDF again.

Every offer PDF prints who issues it. That is the name, address, VAT ID, register entry, **Bank details** and logo of the company on the offer's **Issued by** line. A new offer is issued by the company its writer works for, set on the **Legal entities** card. While the offer is a draft you can choose another under **Edit**; once sent, it stays. The send keeps what it printed, so a later change to that company does not change a sent offer. If your template's footer already lists your address or account, the PDF prints them twice until you take them out of the footer.

Each offer has a **Language**. A new offer takes the language of the company that issues it, and else the language of its template. A line you add from the rate card takes the product's name in that language when the product has one, and else its own name. To give a product a name in another language, open the menu on its row and choose **Translations**. A line keeps the name it was added with, so a later change to the product leaves it as it is.

The fixed words the PDF prints, such as its headings, follow the template's own language. An offer with no template prints with the default template of its language. With no default for that language, the PDF has no header or footer. Its headings are then German for a German offer and English for any other.

## When a proposal goes out

When a proposal goes out on an open deal, Margince asks the deal's owner **Move to {stage}?** It moves nothing by itself. The question shows on the deal page and on Home. It names the stages the move skips. It also names the offer or the mail that raised it.

Two things raise it:
- You mark an offer as sent in Margince. The offer's status says you sent it. Margince does not check that the customer received it.
- Our side sends the customer a mail with a file attached that says it is the proposal. The file name can say so in English, German or Vietnamese, or the mail can say so in its own words. Mail only its participants may read raises nothing.

Margince finds the stage in two ways. A stage whose name holds a word for a proposal, a quote or an offer is the proposal stage. It is not, if its name also says the offer was accepted or signed. Or a stage can list a step such as "Proposal sent". The proposal then leaves that stage, so the question names the stage after it. A pipeline with neither gets no question, and there is no setting for it.

**Move to {stage}** moves the deal like any other stage move, and **Undo** on the note moves it back. **Not now** closes the question. Margince then does not ask again for the same offer or mail, but a later offer or mail can ask again.

A question nobody answers closes after 14 days. It closes at once when the deal moves to or past that stage, or is closed or archived.

A deal gets no question in four cases. It is on legal hold. It is closed. It is already at or past the stage. It has no owner.

The switches for stage moves Margince makes do not hide it, because it moves nothing.

## What an offer refuses

- **An empty offer cannot be sent.** "the offer has no line items to send".
- **A repeating line must name its periods.** "line 3 repeats, so the offer
  has to say how many periods the buyer commits to". It is checked on send and
  names the line by its position on the page.
- **Another currency needs its own price.** For a product priced in another
  currency, enter the price yourself. You cannot mix currencies inside one
  offer.
- **A number too large to store is refused**, not rounded.
- **No exchange rate for the day stops sending.** Margince never uses
  a rate of 1 in its place.
- **A missing tax rate stops sending.** It also stops adding the line.
  Margince never guesses a rate: an Admin or Ops records it on the **Tax
  rates** card first.

The billing type has its own refusals, and each one states the rule. One says "a one-off price has no billing interval, because there is nothing to repeat". Another says "a commitment covers at least one period".

## What an agent may do with offers

An agent can draft offers: create an offer, list and read offers, edit one, add and remove lines, and archive one.

An agent **may not send, accept, reject, regenerate or render** an offer. Only a human can do these. An agent cannot ask for approval to do them either, because what you promise a buyer is a human's choice.

## The rate card

The rate card in Margince is the **Products** list at **Settings → Products and offers**. Offer lines copy their prices from it. If you search for "rate card" in the command palette, it opens the same page; there is no rate-card screen of its own.

### How do I add a product or change the rate card?
To add a product to the rate card in Margince, open **Settings → Products and offers** and click **New product**.
1. Open the account menu at the top right and choose **Settings**, then **Products and offers**.
2. Click **New product**.
3. Fill **Name**, **Unit price** and **Currency** (all required). If you like, also fill **SKU**, **Description**, **Unit**, **Default tax rate %**, **Billing** and **Billing period**.

To change a price, use **Edit product** in its row's **…** menu; **Archive product** there stops using one. An archived product has no **…** menu: it cannot be changed, and it cannot be brought back. Sorting by **Unit price** groups the products by currency, then by price. Without the right role the list reads "Read-only. Your role cannot change products."
Also called: price list, price book, catalogue, SKU.

**Unit** is a list: **Piece**, **Hour**, **Day**, **Month** or **Flat fee**. It is **Piece** if you change nothing. Each one shows in the reader's language. The same list sets the unit of an offer line.

For any other unit, pick **Other** and type it in **Other unit**. Margince shows it as you typed it. A unit typed before the list existed, such as "Tag" or "hours", shows as the choice it names.

**Billing period** shows only once **Billing** is **Recurring**, and then you must pick one.

A product holds a name, a SKU if you want one, a description, a unit, a unit price and currency, and a default tax rate. A default tax rate left empty is 0%. It also holds its billing type: one-time or recurring, and for recurring, the period.

You can leave product billing **unspecified**, which is not the same as one-time. Margince does not guess the type, so the product says "Not specified".

**Kind** says what a product is: **Software**, **Implementation** or **Other**. The commercial mix on Analytics groups won value by it. You can leave it empty, and the mix then shows the product's value as **Unclassified product**.

### How do I keep tax rates?
<!-- opens: settings/company -->
An Admin or Ops keeps the **Tax rates** card under **Settings → Company profile**. Choose **Record a rate**, then fill **Country**, **Category** (**Standard** or **Reduced**), **Rate** and **From**. A rate is never changed or removed: to change one, record a new rate from a later day. A **From** day before the first rate of that **Country** adds to its history.

**Tax category** on a product says which rate it takes: **Standard**, **Reduced** or **Exempt**. The first rate you record for a category of your own **Country** sorts the products for you. Each product whose **Default tax rate %** is that rate gets that category. A product with any other rate, 0% included, stays **Not classified** until you choose. The **Tax category** filter on the products list shows those.

### Which tax rate does an offer line take?

A line from a product with a **Tax category** takes the rate of that category from the **Tax rates** card. It is the rate for the **Country** of the company that issues the offer, or your own **Country** when that company names none. The line shows its category under the rate.

A line the AI drafts from a product with a category does the same. A draft takes today's rate. **Send** takes the rate again for the day you send, so a new rate from that day applies. After the send the line does not change. Moving a draft to another company under **Edit** takes that company's rates.

A line from a product with no category takes its **Default tax rate %**. A rate you type on a line is kept as you typed it, also when you send, and the line no longer shows a category.

### Snapshots, and why a line does not move

An offer line **copies from the product once**, when you add it: the description, unit, price and tax rate. Editing the product later never changes an offer. Archiving one says so: "Archive this product? Existing offer lines keep their snapshot."

## Offer templates

An offer template is a PDF layout with your brand, in German or English. Each language has at most one default: "Branded PDF layouts for offers in German and English."

### How do I create an offer template?
To create an offer template in Margince, open **Settings → Products and offers** and click **New template** in the **Offer templates** panel.
1. Fill **Name** and choose the **Language** (German or English).
2. Set **Default for this language** to Yes or No.
3. If you like, fill **Header text** and **Footer text**. The PDF prints the header above the buyer and the footer at the end.
Then pick the template on an offer with **Edit header** → **Template**.
Also called: quote template, proposal layout, letterhead.

**Limits of offer templates.** An offer whose template no longer exists prints with the default template of its language, as an offer with no template does. A new offer does not pick the default itself, so **Edit header** shows no template; the PDF still uses the default. An archived template still works for its offers. Logos are not fetched, so put your letterhead in **Header text**.

An offer template has no terms field: terms belong to each offer, set under **Edit header** → **Terms text**.
