<!-- prose:plain -->
<!-- describes: frontend/src/components/websiteinquiryexisting.tsx frontend/src/components/websiteinquirydialog.tsx frontend/src/components/websiteinquiryfields.tsx frontend/src/features/settings/webforms.tsx frontend/src/features/settings/webformdrawer.tsx frontend/src/features/settings/webformsetup.tsx frontend/src/features/settings/webformsnippet.ts backend/internal/modules/webforms backend/internal/compose/webformlead backend/internal/compose/webforms.go -->
# Connecting your website

A website form sends each question from your website to Margince as a new lead. Each form
has its own address. A page you write yourself, a site builder, a form tool or your
website's server can all send to it. Admin and Ops set
forms up in **Settings → Website forms**.

### How do I put a contact form on my website?
<!-- opens: settings/web-forms -->
To put a contact form on your website, open **Settings → Website forms** and choose **New website form**.
1. Under **Where is your form?**, keep **Your website**.
2. Type a **Name**, such as Contact page. Each lead's note shows it.
3. Under **Websites**, type each address the form is on, such as `https://www.example.com`, one per line. A page address such as `https://www.example.com/contact` counts as its whole website, and the field says so.
4. Choose **Create form**. The **Connect** dialog lists the steps, each with what to copy.
5. Choose **Copy code** and paste the code into your page where the form goes. In a site builder, set the form to send to the **Form address** instead.
Style the form as you like, but keep each field's `name`. A post from a website not on the list is refused.

To check that the code works, send one test message from your page. Once Margince accepts it, the form's row shows the date under **Last post**. Until then it shows **None yet**.
Also called: contact form, request form, lead form, web form, embed a form.

### How do I make a form's leads ask about one product?
<!-- opens: settings/web-forms -->
To tie a form to one product, open the form under **Settings → Website forms** and pick a **Product**. Every new lead the form captures asks about that product, and a lead that already exists keeps its own. **Capture leads with no product** clears it.
Also called: form product, product on a web form, lead source product.

### Can I keep the form I already have?
Yes. Point the form at the **Form address** with `method="post"`, and give its fields the names Margince reads:

| Field name | What it holds |
|---|---|
| `email` | The prospect's email address. Margince needs it. |
| `full_name`, or `first_name` and `last_name` | The prospect's name |
| `phone`, `company`, `title` | Phone number, company and job title |
| `message` | What the prospect wrote |
| `consent` | The consent tick box |
| `cf_` and a custom field's key, such as `cf_budget` | That lead custom field. **Show setup** in the form's **⋯** menu lists the names. A value the field cannot take goes in the note. |

Margince also reads common names such as `name`, `your-email` or `Firma`. Every other field is kept in the lead's note, so nothing the prospect wrote is lost. Fields named `utm_source` and the other `utm_` names show where the prospect came from. Copy the hidden fields that start with `_mrg_` from the **Code to paste** as well: they stop most spam.
Also called: field names, map fields, custom fields, my own form, Contact Form 7.

### What happens when someone sends the form?
Margince adds a lead with the prospect's name, email, phone and company, and the source **Website**. Its **Added via** field names the form, such as Web form “Contact page”. Everything the prospect wrote goes into a note on the lead's timeline.

Open the note to see each field under its own label. The page it came from is a link, and the consent is a badge with its policy version. Margince stores that page, and the page before it, only as a web address. It drops the text after `?` except the `utm_` names, the text after `#`, and any name and password in the address. Text that is not a web address is not stored.

If a lead or contact already has that email address, Margince adds the note to it and makes no new lead. With the form code we give you, a double click adds one note. If the address was erased on request, Margince keeps nothing, and the prospect sees the same message as any other.

A line outside the quote was written by Margince, so a prospect cannot type one.

The prospect then sees the form's **Success message**, or goes to the **Thank-you page** if you set one.
Also called: where do my website leads go, new lead from website, duplicate lead.

### Who handles questions from a form?
Choose **Inquiry handling** in the form's **⋯** menu. Choose one colleague, share work between selected colleagues, or ask someone to check each question first. Pick a colleague to check questions that need review, a task title, a deadline and its time zone.

Choose **Review handling** to check the plan. **Authorized by** names the colleague whose rights let the rule act. The colleague who checks questions and the selected colleagues get the work. Saving this plan replaces the old lead handling for this form.

While the plan is off, **Save paused** keeps it off and stops automatic tasks for new posts. Choose **Turn on this handling** to create tasks for future accepted posts. Turning it on leaves past questions as they are. While it is on, **Save** keeps it on and **Pause this handling** turns it off.

An existing owner keeps the lead or contact. A new or unowned lead follows the plan. The colleague who checks questions gets a task when the plan leaves the lead unassigned. A new post gets its own task. A retry with the same key keeps the old task. The deadline ends on the chosen local day, in the chosen time zone.

**Request type field (optional)** can name a lead picklist sent by your website form. A value outside that list stays in the note. Leave this choice as **Not specified** if the form has no request type.

For a form with no handling plan, **Owner of new leads** still sets who gets new leads. Its value stops deciding who gets new work once you save a handling plan.

To work on past questions, save the plan first. Open **Inquiry handling**, then **Handle existing inquiries**. Each post shows who sent it, their email and the first line of what they wrote. Choose up to 50 posts and **Review selected inquiries**. Check who gets the task and when it is due. **Create the reviewed tasks** acts only on posts shown as ready.

A post that changed, or that you can no longer read, needs a new review. The result names each task made. This leaves a paused plan off and does not change future work.

Also called: assign website leads, lead owner, route form leads, handle questions.

### Can a few colleagues hand out new website leads?
Yes. Edit the form and choose **Add colleagues** under **Owner of new leads**. Search for each one, tick them and choose **Done**. They need no team in common.

A form with one colleague gives them each new lead right away. With two or more, up to 20, a new lead arrives with no owner. Every one of them gets a notice under **New website leads**, by email unless they choose another way. Their role must let them edit leads and read activities. It holds what the form sent: name, email, company, phone and message. A long message is cut in the notice under the bell; the lead has all of it.

The mail and the notice under the bell offer two choices. **Open lead** shows the lead. **Assign to a colleague** opens the list of colleagues on its page. A link in the mail assigns nothing by itself.

The lead also shows on the **Home** of each of them and in their **Worklist** right away, with the same two choices. On the lead, **Keep it myself** makes it yours. The page of a contact with no owner has the same button, unless your role may change such a contact without it. Then set its owner as on any other contact.

The colleague who gets the lead is told at once, by the same kind of notice. The others see who has it: their notice changes to "{name} has this lead now", and the lead leaves their **Home** and **Worklist**. Somebody who may no longer open the lead reads only who has it. If two of you assign it at the same moment, the first one counts, and the second is told who has it.

When the lead or contact already has an owner, that owner keeps it, and only the owner gets the notice. A lead nobody takes stays under **Unassigned** on **Leads**. Lead routing leaves these leads to your colleagues.

You cannot add a colleague whose role may not edit leads. One who leaves later, or loses that right, gets no more leads and reads as **(left)** or **(may not edit leads)** on the form. The others carry on. When nobody is left who can take leads, lead routing assigns new ones, and without a rule they arrive unassigned.

If you go from several colleagues to one, the leads that still wait stay on that colleague's **Home** and in their **Worklist**. A saved handling plan comes before the colleagues on the form.

A form that was saved with a team keeps it until you pick colleagues instead. Teams can no longer be added there. A team that a form uses cannot be archived until then.
Also called: notify the sales team, share out website leads, assign a website lead, shared lead queue.

### How do I connect WordPress?
To connect a WordPress site, add a **Custom HTML** block to the page and paste the **Code to paste** into it. Choose **Your website** and list the site's address under **Websites**.

To keep the form an extension already shows, give its fields the names in the table above. Then set the form to post to the **Form address**. An extension that can only send its own kind of message cannot reach Margince this way. Use the **Custom HTML** block for that form instead.
Also called: WordPress extension, page builder, HTML block.

### How do I connect a Webflow form?
To connect a Webflow form, choose **Your website** and list the Webflow site's address under **Websites**. Then, in Webflow, open the form's settings. Set **Action** to the **Form address** and **Method** to **POST**, and publish the site. Name the email field `email`.

A webhook made in the settings of Webflow is not signed, so Margince cannot check it. Choose **Webflow webhook** only when someone who writes code makes the webhook with the Webflow API. Create the form first and give its **Form address** to the webhook.

The Webflow API then answers the secret of the webhook once. A webhook an OAuth app makes is signed with the client secret of that app instead. Open the form's row and paste the secret in **Signing secret**. Until then the form takes no posts, and its row says **Waiting for its secret**.
Also called: Webflow form, Webflow action, Webflow webhook.

### How do I connect Typeform or Tally?
To connect Typeform or Tally, choose that tool under **Where is your form?** and choose **Create form**. Margince makes the form's secret and shows it once in the **Connect** dialog.
1. In Typeform, open the form and go to **Connect**, then **Webhooks**. In Tally, open the form and go to **Integrations**, then **Webhooks**.
2. Paste the **Form address** as the address of the webhook.
3. Paste the form secret: in Typeform under **Secret**, in Tally under **Signing secret**. Save the webhook. Typeform makes a new webhook switched off, so switch it on.
4. Send a test answer. It shows up as a new lead under **Leads**. An email Margince already has gets a note on that record instead.

A post whose secret does not match is refused. If the secret is lost, choose **Make a new secret** in the row's **⋯** menu and paste the new one in the tool.
Also called: Typeform webhook, Tally webhook, form builder.

### How do I send leads from my website's server?
To send leads from your own server, choose **Website server** and choose **Create form**. Margince shows the form's secret once. Store it on the server as `MARGINCE_FORM_SECRET`, then use the **Code to paste**. It signs each post, so a copy of an old post is refused. Posts that arrive together wait a few seconds for each other. If the form stays busy longer, the post is refused as busy and nothing is stored, and the **Code to paste** sends it twice more.

This fits a site that handles its forms on the server, such as one built with Payload. **Make a new secret** in the row's **⋯** menu makes a new secret, and the old one stops working at once.

Your AI assistant can also create a form for you. It never sees the form's secret, so the secret stays out of the chat. Choose **Make a new secret** on the new form to see one, then store it on your server.
Also called: server to server, API, signed post, backend form, create a form with an agent.

### How do I connect a Payload site?
To connect a site built with Payload and its form tool, create a form with **Website server** chosen. Then send each new form entry from a hook:

```ts
// payload.config.ts
import { formBuilderPlugin } from "@payloadcms/plugin-form-builder";
import { sendLead } from "./margince"; // the Code to paste, saved as margince.ts

formBuilderPlugin({
  formSubmissionOverrides: {
    hooks: {
      afterChange: [
        async ({ doc, operation }) => {
          if (operation !== "create") return;
          const fields = Object.fromEntries(
            doc.submissionData.map(({ field, value }) => [field, value]),
          );
          await sendLead(fields);
        },
      ],
    },
  },
});
```

Each Payload form field keeps the name you give it. Name them `email`, `full_name`, `company` and `message`, or Margince keeps them in the note.
Also called: Payload, form builder, Payload forms.

### How does Margince keep spam out?
Margince takes a post only from a website on the form's list, or with the form's secret. It also drops a post that fills the hidden `_mrg_hp` field. It drops one sent under three seconds after the page first opened in that browser tab. A post the hidden checks drop still gets the usual answer, so a bot cannot learn which check stopped it.

Too many posts at once are slowed down before they reach your leads. By default one address may send 10 posts a minute to all forms, and 5 to one form. One form takes 30 a minute from everyone. All forms of your Margince together take 120 a minute, and the whole installation 600. A post past a limit is refused with the answer "too many requests" and a time to wait, and nothing is stored. Each further post waits longer.

A post refused for its address is not counted for the wider limits, so one sender cannot hold up anyone else.

After 5 minutes in a row over a limit, every post under that limit is refused for 15 minutes. All forms are refused together only when posts come from at least 10 addresses. A second block soon after lasts twice as long, at most 24 hours. A block always ends on its own. A prospect who sends during a refusal sees an error and can send again after the wait.

While a form refuses posts, its row under **Settings** says so, such as "Throttled since 14:02, too many submissions" or "Blocked until 15:30". When all forms are refused together, every row says "Paused for all forms: too much traffic". Whoever runs your Margince can change the numbers.
Also called: spam, bots, junk leads.

A prospect who sends, goes back and sends again keeps the first time, so the second message lands. That needs a browser that lets the page store it. In a browser that blocks this, a second send within three seconds of going back is still dropped. The code on your page does not update itself. Copy the **Code to paste** again when it changes.

### How do I show a privacy notice under the form?
To show one, edit the form and type it in **Privacy notice**, such as how the details are used. Add your privacy policy's `https` address in **Privacy policy link**. Fill either one, or both.

The **Code to paste** for a browser form then shows the notice under the send button, and a link when you added one. A form you keep, or one a builder or your server sends, needs its own notice on your page. For what the notice says, such as the legal basis, see [What should my privacy notice say about the form?](#what-should-my-privacy-notice-say-about-the-form).
Also called: privacy notice, privacy link, data use notice.

### How do I ask for consent?
To ask for consent, edit the form and tick **Require consent before a submission is taken**. Type the text beside the tick box in **Consent wording**, and the version of your privacy policy if you have one. A post without the box ticked is refused. The note on each lead keeps the wording and the version, above the quote, as a record of what the prospect agreed to. A record made now also names the form, and the page it was sent from when the form sends one.

If the box is not required and the prospect leaves it empty, the note shows the consent as **Not agreed**. Consent to be contacted about a question is not consent to newsletters, so Margince does not add the lead to any mailing list.
Also called: GDPR, privacy tick box, DSGVO, opt-in.

### What should my privacy notice say about the form?
When you run Margince yourself, you decide what happens to what the form asks for, so your own privacy notice must name the form. Put these in it:
- **What the form asks for:** the fields on your form, such as name, email, phone, company and message. Also the page it was sent from, and the page before it when there is one.
- **Why:** to answer the prospect's question.
- **On what basis:** the steps the prospect asked for before a contract, where the form's details are needed for them (GDPR `Article 6(1)(b)`). Or a `legitimate interest` of yours in the contact (`Article 6(1)(f)`): name it, and why it comes before the prospect's own. Ask for consent only for something more, such as newsletters.
- **Where it goes:** to your Margince. A Typeform or Tally form, or a Webflow form sent through the **Webflow webhook**, passes through that service first. A Webflow form whose **Action** is the **Form address** goes straight to your Margince. If your Margince sends lead details to an AI model or a data provider, name that too.
- **How long it is kept:** as long as your rules say. See [How do I change how long Margince keeps data?](retention-exports-and-deletion.md#how-do-i-change-how-long-margince-keeps-data)
- **Where to read more:** a link to your privacy policy, close to the form.
Also called: privacy notice, privacy policy, GDPR notice.

### How do I stop a form?
To stop a form for a while, choose **Pause form** in the row's **⋯** menu. A paused form refuses posts until you choose **Resume form**.

To stop it for good, choose **Archive**. An archived form's address stops working, and a new form gets a new address. Archiving also turns off the form's handling plan, which stays in **Settings** → **Automations** with its run history. To archive a form with a handling plan, you also need the right to change automations.
Also called: turn off form, disable form, delete form.

### Can the owner get a notice for each post?

Turn on **Tell the owner about each new post** beside **Owner of new leads**. This starts off. The owner chooses **Email**, **In the app**, **Email, once a working day** or **Off** under **New website leads** in their notification settings. A handling plan tells the owner it assigns. An existing lead or contact keeps its own owner. An unassigned record waits for an owner.

Inactive owners raise no notice.

An existing contact still gets its usual task for the post. This switch adds a notice; it creates no second task. Without a handling plan, the notice goes to the owner the record has when the post lands. If lead routing assigns a lead with no owner later, it sends the notice for the post that created that lead. If a colleague gives the lead to someone else within 14 days of the post, the new owner is told too. Later owner changes send no notice.
