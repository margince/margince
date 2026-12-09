<!-- prose:plain -->
<!-- describes: backend/internal/modules/capture/pstimport/pstimport.go backend/internal/modules/capture/backfillfile.go backend/internal/compose/historyfile/handler.go -->
# Importing an Outlook data file

An Outlook data file (`.pst`) holds a whole mailbox as one file, such as an archive or an export. You can import it as past email of an Outlook mailbox you have connected.

### How do I import an Outlook data file?
To import one, upload the file to a connected Outlook mailbox, check the folders, and start the import.
1. Open **Settings → Connections**, open the account's menu and choose **Import older email**, then **Import a PST file**.
2. Choose the `.pst` file. Margince lists the folders in the file and how many emails each one holds.
3. Untick the folders you do not want, then press **Start the import**.
The **Past email** row shows how far the import is. **Stop** keeps what was imported so far.
Also called: `.pst` import, import an Outlook archive, import an Outlook export.

### Which folders are read?
Every folder with email is ticked, except **Deleted Items** and **Junk Email**, which are left out by their English names. You can tick those too. A folder with no email cannot be ticked. The import reads only the folders you leave ticked.

### Whose email is it?
The email belongs to the mailbox you connected. The owner named in the file is not used.

Imported email goes through the same checks as other past email. Mail from an address or domain you left out stays out. Internal mail stays out unless an Admin has allowed it. Email that Margince already holds is not stored again. Importing the same file twice changes nothing.

### Why was my file refused?
Margince says why, and nothing is stored. Each message says what to do.
- **Not an Outlook data file.** Choose a `.pst` file that Outlook made.
- **An old file format.** Only the new format is read. In Outlook, make a new data file, copy the mail into it and use that one.
- **Locked with a password.** Remove the lock in Outlook and make the file again.
- **Broken.** Fix the file with the inbox tool in Outlook and upload it again.
- **Too many folders or emails.** Export part of the mailbox and import it in parts.
- **Too large.** A file may be up to 2 GB.

### What if the import stops?
If it stops on an error, upload the file again and start a new import. Email that was already imported is not stored twice, so only the rest is added. Only one import runs for a mailbox at a time. A new upload replaces the last one, so wait until a running import ends.

An Outlook data file imports only into a connected Outlook mailbox. Contacts, calendar and tasks in the file are not imported.
