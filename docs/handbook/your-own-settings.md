<!-- prose:plain -->
<!-- describes: frontend/src/app/reauthprompt.tsx frontend/src/features/settings/account-settings.tsx frontend/src/features/settings/signeddevices.tsx frontend/src/features/settings/notification-settings.tsx frontend/src/features/sign-in/mfasetup.tsx frontend/src/features/booking/booking-setup.tsx frontend/src/features/voice-knowledge/voice-dna.tsx frontend/src/features/capture/connection-settings.tsx frontend/src/features/capture/unrouted-mail.tsx backend/internal/modules/identity/mfa.go backend/internal/modules/activities/scheduling_profile.go frontend/src/features/settings/settingssignaturerow.tsx backend/internal/modules/contacts/emailsignature.go backend/internal/modules/activities/signature.go frontend/src/app/setup-reminder.tsx frontend/src/app/account.tsx backend/internal/modules/identity/avatar.go backend/internal/modules/identity/providerpicture.go backend/internal/modules/identity/federatedidentity.go backend/internal/compose/avatarprovider.go backend/internal/compose/connectors_picture.go frontend/src/lib/shortcuts.ts frontend/src/lib/setup-checklist.ts frontend/src/features/onboarding/onboarding-conversation/voice-scenes.tsx frontend/src/features/onboarding/onboarding-conversation/connect-scene.tsx frontend/src/features/onboarding/onboarding-account.tsx frontend/src/app/onboarding-gate.ts frontend/src/features/onboarding/onboarding-journey.ts backend/internal/modules/ai/teamrules.go frontend/src/features/ai/ai-tasks.tsx -->
# Your own settings

Your own settings in Margince are the pages under **You** in Settings: **Account**, **Notifications**, **Meetings**, **Writing style**, **AI assistants** and **Connections**. Everything here changes your own seat and nobody else's.
The **Activity** tab of Connections also carries one card that holds for the whole company. It holds the company's rules for what capture keeps out, beside your own. Connections only shows the company's email sharing rule, on a row marked **Whole company**, and changes nothing for anyone else.

For everything else, see [Settings](settings.md).

### How do I open my own settings?
To open your own settings in Margince, open the account menu at the top right and choose **Settings**, then pick a page under **You**. The pages are **Account**, **Notifications**, **Meetings**, **Writing style**, **AI assistants** and **Connections**. **Account** holds your name, password, signature, language and look, and whether Margince prepares your Morning brief overnight. **Meetings** holds your booking link, calendar, working hours and what guests see.
You can also press ⌘K (Ctrl+K) and type the page name, or a word such as "password", "language", "theme" or "mailbox".
Also called: my profile, my account, preferences, user settings.

### What happens the first time I sign in?
The first time you sign in with a full seat, two steps come before the rest of Margince. They are **Train your writing voice** and **Connect your mail and calendar**. If your role may not build a writing voice, you start on the second step. If it may do neither, as with **Read-only**, Home opens with no setup.
1. On **Train your writing voice**, drop files you wrote, choose **Browse files**, or choose **Paste text instead**. For a file with several speakers, the step names the file and asks which speaker is you. Choose **Skip this file** when none of them is.
2. Every sample you added is listed under **Sources**, and **Remove** takes one out again. Then choose **Build my voice profile**, or **Skip for now** to go straight to the second step.
3. If no AI is connected yet, the step says **Connect an AI first**. **Build my voice profile** then waits until an administrator connects one, and your samples are kept.
4. On **Connect your mail and calendar**, pick Google, Microsoft or **Other mail provider**. **Also worth doing now** offers your LinkedIn profile and your AI tool. Once a mailbox is connected, it also offers **Prepare my Morning brief overnight**.
5. A profile you saved stays on its row, with **Change** to correct it. Choose **Continue**, or **Skip for now**. **Back**, or your browser's Back button, returns you to the first step.
6. If the step cannot check your mailboxes, it says so and offers **Retry**, and **Skip for now** still works. If mail capture is not set up on your Margince, the step says so instead of offering accounts.

**Account** and **Sign out** sit at the top of both steps. **Account** opens Settings → **Account**, where you can change your language, name or password, and **Back to setup** returns you. Sign out, and the next sign-in opens setup again. Until setup is done, the other pages of Margince stay closed. Home opens after the second step.

Samples you added are kept even if you skip or the build does not finish. Whatever you skipped waits under **Finish setup**. You can change all of it later in Settings under **Writing style**, **Connections** and **Account**.
Also called: onboarding, first sign-in, welcome steps.

### How do I finish setting up Margince?
To see what is left of your setup in Margince, open Settings and look at **Your setup** on **Overview**. It lists up to four steps Margince needs: **Set up AI**, **Connect mail and calendar**, **Choose language and time zone** and **Connect your AI tool**. Under **When you have time** follow **Train your writing voice** and **Turn on your booking link**; they never keep **Finish setup** open. Which of them you see depends on your role: a step whose page you cannot change is left out.

**Connect mail and calendar** is one step, because a Google or Microsoft sign-in brings both. Its button connects the one that is still missing. Where your mail cannot bring a calendar, the step is called **Connect your mail**. Every member sees **Choose language and time zone**, so a colleague invited to an existing workspace has it too. Its button opens the card on **Account** that sets both. **What Margince reads and writes**, under the steps, opens a short note on what Margince reads, what it writes and how to undo it.

While any of the four steps is open, **Finish setup** at the top of the screen shows how many are done. **Hide until next sign-in** puts it away. Once every step is done, **Your setup** and **Finish setup** are gone, and each step's page stays on **Overview**. If a step comes undone, **Your setup** comes back, and so does **Finish setup** unless you chose **Hide until next sign-in**. On a phone, **Finish setup** is a row in the account menu, right after **Help and feedback**, that opens the page of your next step. Also called: setup list, getting started, onboarding steps.

Google and Microsoft connect through the company's app for each. While no such app is set up, the calendar step says "Waits on an administrator." and offers nothing to press. So does the mail step, unless another mail provider can be connected instead. If you may set the app up yourself, a step that would wait offers **Set up app** instead, which opens Settings → **Sign-in and security**.

The writing voice step names what is next for your voice: **Add samples**, **Build voice** or **View progress**. After a failed build it shows the reason and **Try again**. When a build needs your review it shows **Review voice**, which opens the review on **Writing style**. Your first version is never used on its own. The step is done once you choose **Use this version**. After **Discard this version**, add more samples and build again.

### How do I save a change on a settings page?
To save a change on a settings page in Margince, change a field, then choose **Save** in the bar at the foot of the page. Margince then says **Saved**.

**Discard** in that bar puts every field back as it was. If a field has a mistake, the bar says "Fix the marked fields to save."
Switches work at once and need no save. If you leave or sign out with changes not saved, Margince asks "Save your changes?" and offers **Save**, **Discard** or **Stay**.
Also called: save settings, changes not saved, undo changes.

### How do I change my notifications?
<!-- opens: settings/notifications -->
To change your notifications in Margince, open Settings → **Notifications**.
1. Under **What reaches you**, pick **Off**, **In the app**, **Email** or **Email, once a working day** for each kind. Not every kind offers every choice. A kind with only one choice shows it as words, with no menu.
2. Under **Email summaries**, turn **Morning brief** and **Weekly review** on or off. A switch saves at once.
3. Choose **Save** in the bar at the foot of the page for the menus you changed.

For due reminders from the browser too, press **Allow** in **Browser notifications** under **On this device**, at the foot of the page. Then allow it in the browser's own question. This needs no **Save**. The browser then shows a due reminder on one of your tasks while Margince is open in a tab. To turn it off, block notifications for this site in your browser settings. If the browser blocks them, the row says so and offers no **Allow**.

The other rows under **Email summaries** decide how those emails come:
- **Mornings with nothing to act on**: turn it on for a short summary on a quiet morning. Off, no email comes that morning. It shows only while **Morning brief** is on.
- **Weekly review day**: the day the Weekly review is sent. On a day you do not work, it comes on your next working day. It shows only while **Weekly review** is on.
- **Routine email time**: the hour they are sent, or **Start of my working hours**. They arrive within three hours of it, on your working days and in your time zone. **Email, once a working day** comes at this time too. A **Previous morning schedule** hour times the Morning brief alone, from that hour to the end of the day, until you pick a time.
- **Combine routine emails**: turn it on for one routine email per reporting day instead of several. Approvals still come on their own.
- **Routine email scope** and **Choose a team**: whose work the emails cover, yours, a team you review, or both. **Choose a team** names that team. These rows show only if you review a team.

If this installation sends no email, a line under **Email summaries** says so. Each row then shows your choice as words, and you cannot change it until email is set up.

Every notice also stays in the notification center under the bell, whatever you pick. A notice leaves the center once somebody else settles what it asked for, such as an approval a colleague decided. **Nudges from colleagues** cannot be turned off. The brief and the review always appear on **Home**, and what you still need to do waits on your Worklist there.

Morning and weekly emails use your saved account language. Without a saved language, they use the company language. Password links use the account language too; invitations for a new account use the company language.

Weekly emails show recorded results and name open due tasks separately. An empty week with no work to follow up means no email is sent. A team email opens the selected team and week. If part of the report could not be read, the email says so rather than counting missing information as zero.

Also called: email notifications, turn off emails, alerts, daily digest, email once a day, browser notifications.

In **Appointments**, edit the booking link to offer more choices for meeting minutes. Each choice has its own link to the same booking page. A link without minutes uses your default. Minutes you no longer offer also use that default.

## Account

The Account page in Settings holds these panels. **Profile** holds who you are: your picture, your display and greeting names, and your email signature. **Sign-in** holds your password, two-step sign-in and **Sign out**. **Signed-in devices** lists every browser or phone signed in as you.

More panels follow. **Verify your chat accounts for forwarding** holds the chat accounts you confirmed: see [Your chat accounts](chat-accounts.md). **Your notes for mail decisions**, **Your notes for drafts** and **Your notes for rewriting** hold what you tell the AI: see [Your own mail notes](your-mail-instructions.md). **Language and time zone** holds which language the product uses with you (English, Deutsch or Tiếng Việt), and your time zone. **This browser** holds what applies in this browser only: **Appearance** and **Single-key shortcuts**. **Appearance** is also in the account menu, where it is called **Theme**, and both change the same setting.

Where your browser can add Margince to this device as an app, **This browser** also has a **Margince app** row. It offers **Install**, says how to add the app, or says **Installed**.

### How do I change my password?
<!-- opens: settings/account -->
To change your password in Margince, open Settings → **Account** and choose **Change password** in the **Password** row.
1. Enter your **Current password**.
2. Enter a **New password** of 12 to 256 characters, and type it again in **Confirm new password**.
3. Choose **Save new password**.

Margince says **Password changed** and signs you out on all your other computers and phones. Forgot it? Use **Forgot password?** on the sign-in page where it is shown, or ask an administrator for a new link to set a password. Also called: reset my password, update login.

### How do I sign out a device I lost or share?
<!-- opens: settings/account -->
To sign out another device in Margince, open Settings → **Account** and find the **Signed-in devices** panel. The first line is the device you are using, marked **This device**; use **Sign out** in the **Sign-in** panel to end it. A line for one other sign-in names the browser and system, when it signed in and when it was last active. Choose **Sign out** on the line if you do not know it. **Sign out all others**, at the top of the panel, ends every session except the one you are using. If some sign-ins could not be ended, Margince says how many; choose it again to retry.

Several other sign-ins with the same browser and system share one line. It says how many there are and when the newest activity was. Two computers with the same browser and system share a line too. Choose the arrow at the end to see each sign-in with its own **Sign out**. To end them all, choose **Sign out all** with its number on that line. Also called: log out other devices, lost phone, shared computer.

### How do I turn on two-step sign-in?
<!-- opens: settings/account -->
To turn on two-step sign-in in Margince, open Settings → **Account** and choose **Set up** in the **Two-step sign-in** row.
1. Open an app on your phone that makes sign-in codes, and scan the picture on the screen.
2. If you cannot scan it, choose **Copy key** and add the **Secret key** to the app instead.
3. Type the code the app shows into **Code from the app**, and your password into **Current password**. Choose **Turn on**.
4. Keep the backup codes under **Recovery codes** in a place only you can reach. **Copy codes** helps.
5. Choose **Done**.

Margince asks for your password so that someone else at your computer cannot turn it on for you. If your account has no Margince password, you cannot turn it on. Two-step sign-in in Margince protects only signing in with a password. To protect signing in with Google or Microsoft, turn on MFA in that Google or Microsoft account.

Margince shows the backup codes once, and never again. The row then reads "On · 10 recovery codes left". When two or fewer are left, the row warns you. Turning it on signs you out on all your other computers and phones. It also disconnects the apps and agents that act for you. Also called: MFA, second sign-in step, sign-in code, code app.

A setup you started and did not finish shows **Not finished**. Choose **Remove** in that row, then **Discard setup**, with no code needed.

### What if Margince asks me to set up two-step sign-in before I can continue?
Your installation requires two-step sign-in for password sessions, and you have not set it up yet. After your password, Margince shows **Set up two-step sign-in**. Google and Microsoft manage their own MFA; provider sessions do not require Margince setup.
Choose **Set up**. The steps are the same as on the **Account** page, from the picture to **Turn on**.
Keep your **Recovery codes**, choose **Done**, and Margince opens.

If you already have a password session when the switch goes on, you see this page the next time Margince checks. **Sign out** leaves without setting it up. Also called: required two-step sign-in, must set up, cannot continue.

Older sessions keep the password rule until the next sign-in. Changing a password opens a password session, so the rule applies to it too.

### How do I sign in with two-step sign-in?
To sign in to Margince with two-step sign-in, enter your email and password as usual. Margince then shows **Verification code**.
Type the code your phone app shows now, or one of your backup codes, into **Code**, and choose **Verify code**.
Each backup code works once. A wrong code is refused, and after too many wrong codes Margince makes you wait a short while.

The code page stays open for five minutes. After that, choose **Back to sign in** and start again with your password. Also called: sign-in code, code not working, use a backup code.

### Why does Margince ask for my password again?
Before an admin change, Margince asks you to confirm it is you if you last signed in or confirmed more than 15 minutes ago. Admin changes are changing a role, a member or a team, changing capture settings, and creating a passport by hand. Saving a key, password or secret is one too, such as an AI provider key or a webhook secret. So is changing who may sign in and how, such as two-step sign-in for everyone. Margince does not ask when you remove a key, block an AI tool or take away access. Nor does it ask when a save leaves the sign-in rules as they were.

Enter your current password, or choose **Use a code from the app** and enter the code your phone app shows. Choose **Confirm**, and Margince sends your change again. **Cancel** leaves it not saved. Margince also asks before you authorize an AI tool's connection. A wrong password or code here counts for the same account lock as at sign-in. While your account is locked, Margince refuses it.

If you sign in with Google or Microsoft and have no Margince password, sign out and sign in again. Then repeat the change. Also called: confirm it is you, recent sign-in.

### How do I turn off two-step sign-in?
<!-- opens: settings/account -->
To turn off two-step sign-in in Margince, open Settings → **Account**, choose **Remove** in the **Two-step sign-in** row, and enter a code.
The code is one your phone app shows now, or one of your backup codes. Your backup codes stop working with it.
For new backup codes, or to move to a new phone, remove it and set it up again.

If your installation requires two-step sign-in for password sessions, Margince asks you to set it up again in those sessions. That is also how you get new backup codes there. Also called: new phone, new backup codes, lost phone.

Keep your backup codes where you can find them without your phone. If you lose both, an administrator can remove two-step sign-in for you from **Settings → Members**. You then sign in with your password and set it up again.

### How do I change my display name?
<!-- opens: settings/account -->
To change your display name in Margince, open Settings → **Account**, edit the **Display name** field, and choose **Save** or press Enter. **Save** shows once you change the name. The name and the first letters at the top of the **Profile** panel follow what you type. **Discard** puts the saved name back.
Your display name is what colleagues see on records you edit, in pickers and in the audit log.

It cannot be empty, and it can be up to 120 characters long. Margince keeps it on one line: a new line or a tab turns into a blank, and characters that show nothing are removed. Your email address shows under it, and you do not change it here.
Also called: my name, profile name, rename myself.

### How do I change my profile picture?
<!-- opens: settings/account -->
To change your profile picture in Margince, open Settings → **Account**. Your picture is at the top of the **Profile** panel, next to your name. If it shows only your first letters, choose **Upload picture**. If it shows a picture, choose **Edit picture**, then **Upload picture**. You can also choose the picture itself, or drop a file on it.

Pick a PNG, JPEG or WebP file of up to 5 MB. Margince cuts the middle square out of it, and colleagues see it next to your name. Your browser tries to make a larger phone photo of up to 25 MB smaller before it sends it. If the picture is still over 5 MB, pick a smaller file.
Also called: photo, avatar, profile photo.

Colleagues see a picture you uploaded first. Without one, they see the picture of the Google account you sign in with. It updates at each sign-in, and each time you connect that same account for mail or calendar. Without either, they see the first letters of your name.

To remove your picture, choose **Edit picture**, then **Remove picture**. Margince asks first; choose **Remove picture** again to confirm. The picture then stays off, even after a later sign-in with Google. Only a new upload brings a picture back.

### How do I add an email signature?
<!-- opens: settings/account -->
Open **Settings → Account → Edit signature**, choose **Plain text** or **HTML**, write it and choose **Save**. Your own HTML comes before the company template. See [Your email signature](email-signatures.md) for how to clear it, which signature a send uses and what HTML it keeps.
Also called: email footer, sign-off, signature block.

### How do I change the language?
<!-- opens: settings/account -->
To change the language Margince uses with you, open Settings → **Account**. Pick one in the **Language** row: **English**, **Deutsch** or **Tiếng Việt**, then choose **Save**.
The screen changes once the choice is saved. It is saved to your account, so your next sign-in uses it too, and it changes nothing for anyone else.

The sign-in page has its own language switch at the foot of the page. It starts in the language last set on this browser. That is the language of the last account that signed in here, unless someone picked another one on the sign-in page since. If neither happened, it follows the browser's language.
Also called: change to German, switch to Vietnamese, locale, translation.

### How do I change the theme?
<!-- opens: settings/account -->
To change the theme in Margince, open Settings → **Account** and pick a choice in the **Appearance** row: **Light**, **Dark** or **System**.
You can do the same from the account menu at the top right, under **Theme**. Both change the same setting, and the screen changes at once.
**System** follows the light or dark setting of your computer or phone, and keeps following it.
Also called: dark mode, light mode, appearance, colour scheme.

### How do I turn off single-key shortcuts?
<!-- opens: settings/account -->
To turn off the keyboard shortcuts that are one key, open Settings → **Account**. Turn off **Single-key shortcuts** in the **This browser** card.
The change is made at once, and applies in this browser only. Another browser or computer keeps its own choice.

With it off, `?`, `/`, `C`, `G`, `N` and the other one-key shortcuts do nothing. `⌘K`, `⌘B`, `⌘↵`, `Esc`, and `↑`, `↓` and `↵` in a list keep working.
The full list of shortcuts is in [What Margince is](what-margince-is.md#what-keyboard-shortcuts-does-margince-have).
Also called: turn off keys, keyboard shortcuts, single key.

## Meetings

The Meetings page in Settings is where customers book time with you. It has three tabs: **Booking links**, with your links and the calendar, **Availability**, with **When people can book**, and **Guest page**, with **What guests see**.
While no Google or Microsoft 365 calendar is connected, a card **Connect a calendar to take bookings** comes first on **Booking links**.
**Booking links** also holds **Team links**: links of their own that name the colleagues who join each meeting booked through them. Your personal link always offers only your own free time. A colleague confirms under **Colleagues’ links that name you**; see [Meetings and booking](meetings-and-booking.md#how-do-i-offer-times-when-several-colleagues-are-free).

### How do I set up bookings?
<!-- opens: settings/meetings -->
To let customers book time with you in Margince, open Settings → **Meetings** and follow **Connect a calendar to take bookings**.
1. Choose **Connect calendar** and sign in with Google or Microsoft 365. You come back to Meetings, where a note says how the connection went.
2. Check your hours on the **Availability** tab and choose **Save availability**.
3. Under **Booking links**, turn on **Accept bookings** and choose **Copy link** to share it.
The setup card goes away once a calendar is connected.
Also called: booking page, scheduling link, book a meeting with me.

### How do I set my bookable hours?
<!-- opens: settings/meetings -->
To set when customers can book time with you in Margince, open Settings → **Meetings**, then **Availability**, and fill in **When people can book**.
1. Pick your **Working days**.
2. Set **From** and **Until**. They are read in your own time zone, which you set under Settings → **Account**. Guests see the hours in their own zone.
3. Under **Booking rules**, set **Minimum notice**, **Break between meetings** and **How far ahead**. Pick one of the given times, or **Other**.
4. Choose **Save availability**, which saves hours and rules together.
Saving works even while the calendar is being reconnected, because the rules never ask the calendar anything.
Also called: working hours, availability, office hours, notice.

Without the permission to book meetings, the page shows only the working hours. You save them with **Save working hours**, and a note says "Booking meetings needs permission from an administrator."

Opening meeting settings from a booking draft opens another tab; coming back loads the saved settings again.

### How do I change my time zone?
<!-- opens: settings/account -->
To change your own time zone in Margince, open Settings → **Account**, pick a place in the **Time zone** list and choose **Save**.
To find a place, type its name, an old name such as "Saigon", or a zone name such as "Europe/Berlin".
On your first sign-in, Margince uses your browser's time zone, and a zone you pick stays on every browser.

Every time Margince shows you is in your zone, and so is your booking and mail timing. The company's time zone is separate; see the next question. A task with only a due date falls due on that day in the company's zone.
Also called: change time zone, my time zone, local time.

### How do I change the company's time zone?
<!-- opens: settings/company -->
To change the company's time zone in Margince, open Settings → **Company profile** and set **Company time zone** on its **Regional and calendar** tab.
Report periods, scheduled jobs, documents sent out and the "today" lists use it, and only Admin and Ops change it. Times on screen stay in your own zone.
Also called: company time zone, report time zone, installation time zone.

### How do I share a booking link?
<!-- opens: settings/meetings -->
To share your booking link in Margince, open Settings → **Meetings** and choose **Copy link** on the link in **Booking links**.
1. Turn on **Accept bookings**. It stays off until a calendar is connected and saved under **Calendar**.
2. Choose **Copy link** and paste it in any place, your email signature too.
Guests choose a time and enter their own details; you do not need to pick a contact first. With no link yet, the card offers **Create booking link**. You have one link today.
Also called: booking link, my calendar link, scheduling page.

The link row shows its name, how long it lasts, its video call and status: **Accepting bookings** or **Paused**. Its menu holds three choices:

- **Edit link** opens a side panel. It holds **Meeting name** and how long it lasts
  (one of the given times or **Other**, 15 minutes to 8 hours). It also holds where the meeting
  happens: Google Meet or Microsoft Teams from the connected calendar, your own
  link or address, or no place. Last come the hours it uses, with a **Change
  hours** shortcut. Changes apply to new bookings only.
- **Preview public page** shows what guests will see.
- **Replace address** asks first, then gives the link a new address. Update any
  signature or page where you shared the old one. Meetings already booked keep
  their own change links.

You can always turn **Accept bookings** off: it pauses the link without changing its address. Bookings may be on while the calendar has run out, lost the right to write, or is gone. Then the card warns "Guests can book, but no invitations go out" and offers **Reconnect calendar** or **Pause bookings**.

### Calendar

The **Calendar** card appears once a calendar is connected. It shows the connected calendar as a row: it reads busy times, sends invitations, and shows its last sync. Then comes **Add booked meetings to**, the calendar each booking lands in. Last is **Also count as busy**, other calendars that hide time from guests. Event names stay private. A calendar Margince cannot read is named under its row and in the preview, while guests see only that no times are offered.

With both Google and Microsoft calendars connected, a **Calendar provider** choice comes first. **Save calendar** appears only after a change.

A connection that has run out or can only read shows **Reconnect**, and keeps the saved choices as they were. A calendar connected for reading only cannot send invitations; reconnect it and allow invitation access.

### What guests see

**What guests see** puts a small preview of the public booking page beside three rows:

- **Company name and logo** names the company an Admin assigns you to, with
  **Change** or **Add logo**. With no company name set, guests see your name only.
- **Your name** comes from your account, with **Change**.
- **Reminder email** goes out one hour before each meeting, from your connected
  mailbox. So it needs a mailbox under Connections.

**Preview public page** opens the real page.

### How do I arrange a meeting with a contact?
Press **Meet** in the contact's header, or open its **Meetings** tab and choose **Book a meeting**. Suggest two or three times and check the email before you send it. Or share a personal booking link, or send an invitation for a time you already agreed.
Personal links run out, and can book one meeting.
Suggested times and personal links that still wait on a reply are listed on the same tab. **Withdraw** stops a link working before the guest uses it.

Your free times take private and internal busy time into account, without copying those details into Margince. Margince checks bookable hours, notice and free time around meetings when a guest books. **Creating your invitation…** means it has not gone out yet. **Calendar invitation created** means the calendar provider accepted it. The guest saying yes is a separate event. Open the meeting from its line on the timeline to move it, cancel it, or try again when sending it needs your help.

## Writing style

The Writing style page in Settings holds your **writing profile**: your personal writing voice. It shapes drafts written for you, only you can see it, and it learns only from samples you add.

### How do I set up my writing style?
<!-- opens: settings/voice -->
To set up your writing style in Margince, open Settings → **Writing style**, add writing samples, then choose **Create writing profile**.
1. Under **Add your writing**, drop or pick files, several at once. After that, add more on the **Writing samples** tab. **Add writing** at the top takes you there.
2. The files can be `.txt`, `.md`, `.pdf`, `.docx`, `.vtt`, `.srt` or `.json`. To add text without a file, paste it in **Paste text** and choose **Add text**.
   To use mail you sent, choose **Learn from sent mail**. Margince then reads up to your 200 most recent sent mails.
3. Add at least 800 words of your own writing. The bar shows how far you are.
4. At the top of the page, choose **Create writing profile**. It takes about 60 seconds, and goes on if you leave the page.

When a build finishes, read what it learned at the top of the page. Then choose **Use this version** or **Discard this version**. The page has four tabs: **Your voice**, **Writing samples**, **Your rules** and **Builds**. After the first build, **Rebuild writing profile** is on the **Builds** tab. Notes on how you want to sound go in **Preferences** on the **Your rules** tab, then **Save preferences**. Also called: tone, writing style, writing profile, Voice DNA, sound like me, learn from my email.

The best samples are emails you sent, then proposals and posts, then the written record of calls or meetings. Leave out text others wrote, and AI drafts: Margince learns a different voice from them. A read-only seat sees the page and cannot change it.

### What are team rules?
Team rules are one text for the whole company that every AI draft follows, yours and your colleagues'. It covers what may be said and which wording to use. Where it disagrees with your own **Preferences**, the team rules win. It never lets a draft state a fact the record does not hold. It also covers drafts that an agent or an automation writes for you.

Emails the AI drafts, rewrites of email text and offer lines all follow it. Notes you rewrite do not, because no one outside the team reads them. The text can be up to 20,000 characters, and every draft carries all of it.

Only an administrator or an operations seat can change the text. Open Settings → **AI models** → **Rules**, edit it, then **Save**. The page shows who saved it last and when. If a colleague saved first, your save is refused until you open the page again. Also called: wording rules, style rules for the team.

**Learn from sent mail** reads only mail sent from your own mailbox, never a colleague's mail or a copy of it. It leaves out mail kept private to its participants, and mail whose subject marks it confidential. From each mail it keeps only what you wrote: quoted replies, forwards and signatures are cut. Each mail becomes one sample, named by its subject and date. A sample you remove stays out when you choose the button again.

Margince reads a PDF or Word document to its text in the browser before it sends anything. It skips a file with no text in it. It names a file it cannot open (one with a password, or one that is broken), so you can paste its text in instead. A file must stay just under 1 MB as sent. Text with many quotation marks or new lines reaches that sooner. A larger file is named and left out, so you can split it into smaller files.

When at least half of a file comes from named speakers, Margince reads it as a conversation. The page asks which speaker is you, and keeps only your parts. Under that share, the file counts as plain text and is taken whole. So an email with a line that opens with a heading and a colon, such as "Frage: …", is not asked about.

## AI assistants

The AI assistants page in Settings is where you connect your AI tool, such as
Claude or ChatGPT, to Margince. Under **Your agent** you choose which changes run
without your review, and which proposals leave your own queue. Under **For developers**
you create and revoke **passports**, which let a script or your own code work as you.
Every member can open this page.

To connect your AI tool, see [How do I connect my AI tool to Margince?](agents-and-passports.md#how-do-i-connect-my-ai-tool-to-margince).

### How do I create an agent passport?
<!-- opens: settings/agents -->
To create an agent passport, open Settings → **AI assistants**, then **For developers**, and see [How do I give an agent access to Margince?](agents-and-passports.md#how-do-i-give-an-agent-access-to-margince).
Also called: API key, access token, connect an AI agent.

**Your connections** lists each AI tool you connected. Under **For developers**, the **Agent rules** tab shows the list of actions agents may use. Choosing **Disconnect** on a connection ends the whole connection, not one key. The agent loses access on its next call and cannot get it back. Connecting it again means approving access again.

See [Agents, passports and what they may do](agents-and-passports.md#passports-how-an-agent-is-connected).

## Connections

The Connections page in Settings holds what *you* connected. That is your mail and calendar account, your other email addresses and your LinkedIn network.
Its **Activity** tab shows what those connections did with your mail. **Integrations** is the other side: what the *installation* is connected to, such as webhooks and the company's Telegram bot.

The tabs, in order:

- **Mail and calendar**: one row per account: Google, Microsoft 365, or a mail
  host connected over IMAP. What it brings in is listed under it: **New
  mail**, **Past email** and **Calendar**. Each account has a block **Who sees
  mail from {account}** with **Mail visibility**, a pointer to held threads in
  the **Activity** tab, and **Advanced** settings. A row at the foot, marked
  **Whole company**, shows the company's email sharing rule.
- **Other addresses**: other names for your mailbox, a private domain
  or an address you forward from. Margince counts them as you, so mail between them is not
  captured and never creates a contact.
- **LinkedIn**: import your **LinkedIn connections** from Connections.csv, set your LinkedIn profile URL, and see which companies on file you know someone at.
- **Other accounts**: services an add-on connects with your own credential, shown only where the installation has such an add-on.
- **Messenger**: your sign-in to the messaging service your company chose. It authorizes Messenger to send as you.
- **Activity**: what your connected mail turned into. See below.

**Overnight preparation**, on **Account**, says whether Margince prepares your Morning brief overnight.
When it is off, the card says **Off** and explains that the brief is not made before you start; nothing else stops working.

**What your connections found** counts what they brought in. Its rows are **Sender decisions**, **Waiting on a decision** (only while a sender waits), **Mail not shared with the team** and **Network reach**. Choose **View** on a row to see its list.

### How do I connect my mailbox?
<!-- opens: settings/connections -->
To connect your mailbox and calendar to Margince, open Settings → **Connections** and choose **Connect Google** or **Connect Microsoft 365** in **Mail and calendar**. Once one account is connected, choose **Add account**.
1. **Add account** asks which account first: **Google**, **Microsoft 365** or **Another mail host**.
2. Under **What to bring in**, tick **Mail**, **Calendar** or both, and pick how much past email to import, or **None**. Choose **Continue**.
3. Sign in at Google or Microsoft and allow each permission it lists. With both ticked, Google asks once and Microsoft asks twice.
You land back on Connections, where a note says, for example, "Google connected" and "Mail and Calendar are syncing."
Also called: link my email, sync Gmail, sync Outlook, connect my calendar.

All the detail (IMAP settings, importing past mail, reconnecting, and what capture files where) is in [Connecting your mailbox and calendar](connecting-mail-and-calendars.md#what-you-can-connect).

## Connection activity

The **Activity** tab of Connections says what your connected mail turned into,
and holds the decisions you make about it. The cards, in order:

**Mail not shared with the team.** Threads your mailbox is holding back from the team right now, with the reason. Margince keeps them unshared, so no action is needed. To share one, search for it and choose **Preview and change sharing**; only you can share yours. When a thread is held, its earlier messages that the team could already read are held too. Sharing the thread again opens them.

**Mail sent to addresses that are not yours.** Mail in your mailbox that was sent to other addresses, such as a shared inbox or a colleague. Margince does not check it, so it stays hidden. The card lists each address with its number of messages, and appears only while there is such mail. Only you see it. 

Choose **This address is mine** if the address is yours: it is added to your other addresses, and its mail is checked like the rest. Choose **Not mine** to keep the mail hidden and stop counting the address. **Undo** on the notice takes either answer back. The card lists at most 50 addresses and says when it is cut.

**Capture exclusions** are addresses and domains whose messages never come into the CRM. Your rules apply only to mailboxes you connected. The company's rules apply to everyone, and only an administrator may add or remove one of those. A rule applies from the next message; what is already captured stays.

**Capture activity** shows what the last 24 hours of your mail turned into.

**Outcomes** are counts for those 24 hours: **Captured**, **Internal**, **No contact created**, **Awaiting check** and **Failed**. Click one to narrow the list under it.

**Messages** is the log for each message: which step a message stopped at, and why. Open it when a message you expected did not show up. By default each row names the sender and a short subject. If your installation turned this off, the page says so above the rows.

**Sender decisions.** Every address your mailbox brought in, what was decided about each, and your own answer where there is one. Only you see this list. **Exclude** on a sender destroys their mail. Margince still receives what they send later, but hides and destroys it, so it never shows. **Capture exclusions** work earlier: they stop new mail before it is stored.

### Why did an email not show up in Margince?
To find out why an email did not show up in Margince, open Settings → **Connections**, then **Activity**, and look in **Messages** for the last 24 hours.
1. Click an **Outcomes** count, such as **Internal** or **No contact created**, to narrow the list.
2. Open a row's steps to see where that message stopped, and why.

Mail between colleagues is never stored, and a sender under **Capture exclusions** is always kept out. Also called: missing email, email not captured, email not synced.