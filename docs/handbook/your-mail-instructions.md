<!-- prose:plain -->
<!-- describes: frontend/src/features/settings/aiinstructions.tsx frontend/src/features/settings/aiinstructions.examples.tsx frontend/src/app/settings/settingspageviews.tsx frontend/src/features/mail/mailattention.tsx backend/internal/modules/activities/mailinstructions.go backend/internal/modules/ai/taskinstruction.go backend/internal/modules/ai/taskinstructionstore.go backend/internal/modules/ai/handlers_taskinstruction.go backend/internal/compose/ownerinstructionprompt.go -->
# Your own mail notes

Margince decides for each mail in your mailbox whether it is work for you. You can add your own notes on top of that one decision.

## Add your notes
<!-- opens: settings/account -->
Open Settings → **Account** and find the **Your notes for mail decisions** card.

Write a short note of up to 600 characters, for example "the weekly vendor bulletin is not work for me". For each kind of mail, choose **Business** to include it or **Not business** to exclude it. With **Margince decides**, Margince judges each message on its own.
**Delivered work** means finished work or material someone asked for. A notice that a package is on its way belongs under **Notification**.

Not sure what to write? Under **Examples to start from** the card shows four notes. **Add** puts one on a new line in your text, and never replaces what you wrote. Change it as you like: it is your own note now. Nothing is saved until you press **Save**. **Add** is locked when your text already has that example, or when the example does not fit in the 600 characters.

The AI does not see the address a mail came from. Describe what the mail is about, not who sent it.
Press **Save**. **Clear my notes** removes them again. While notes are saved, the card shows when you last changed them.

A rule applies only when the mail matches. For example, if you exclude marketing newsletters, a customer asking for approval still gets through. A request or promise can still count as work even in a kind of mail you exclude. You can exclude mail on a private subject, such as pay. That changes only your own work list, never who may read the mail.

If a mail has a file with it or is long, Margince may not see all of it. Your notes can then count it as work, but they cannot exclude it.

Calendar copies and routine file shares keep their automatic labels.

Your matching note takes precedence over the choice for a kind of mail. Your own matching rules take precedence over workspace rules. If Margince cannot use the notes for a message, it uses the usual rules alone. If you have already corrected the decision, your choice stands.

Your notes apply to your own mailbox only. A colleague who reads the same mail keeps their own decision. A note never changes who may read a mail, and it never turns off the checks for private mail. Your note only says what you want, so a sentence that tries to give Margince orders has no effect.

Also called: my own rules for mail, what counts as work.

### What happens to mail Margince already decided?
A new note changes no old decision. The mail keeps its category, so a newsletter you no longer see does not come back.

If your admin enables **My email category**, open the mail to check. It says "This category was chosen under earlier instructions" when your notes or your company's changed since then. Margince decides again only when it reads the mail again. To change the category now, choose another one there.

## Your notes for drafts
<!-- opens: settings/account -->
Open Settings → **Account** and find the **Your notes for drafts** card. It works like the mail card, with text only and no kinds of mail.

Write up to 600 characters on how you like the drafts Margince writes for you, for example "greet by first name and sign off with Best". Press **Save**. **Clear my notes** removes them again.

Your notes apply to the reply drafts and the other drafts written in your name. A connected assistant can read your draft notes and the workspace draft notes. Drafts it asks Margince to write for you use both. It cannot read your mail decision notes or change either kind of note. A colleague's drafts keep their own notes. If your workspace added notes of its own, they come first and yours come after them.

Your note only says what you want. It never changes the answer format, the language rules or a check, so a sentence that tries to give Margince orders has no effect. A draft you already have stays as it is until you ask for a new one.

## Your notes for rewriting
<!-- opens: settings/account -->
Open Settings → **Account** and find the **Your notes for rewriting** card. It has text only, like the card for drafts.

Write up to 600 characters on how the wording should sound, for example "short sentences and plain words". Press **Save**. **Clear my notes** removes them again.

Margince reads these notes when you press **Polish**, **Shorter**, **Warmer**, **More formal** or **Add a deadline** on a mail you write. **Polish wording** on a task or a note reads them too. They shape the wording only. They never add content, such as a greeting or a sign-off. For those, use **Your notes for drafts**.

## Company notes for admins
<!-- opens: settings/models -->
An admin who can read and change AI settings also finds a **Company notes for mail decisions** card under Settings → **AI** → **Tasks**. It works like your own card, without the examples: a note of up to 600 characters and a choice for each kind of mail.

The company notes apply to every mailbox and come before each member's own notes, so a member's matching note wins on the same point. They never change the answer format, a check or who may read a mail. **Clear company notes** removes them again. Clearing also resets the choice for each kind of mail. While notes are saved, the card shows when they were last changed.
