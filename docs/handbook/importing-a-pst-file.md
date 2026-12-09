<!-- prose:plain -->
<!-- describes: backend/internal/modules/capture/pstimport/pstimport.go backend/internal/modules/capture/backfillfile.go backend/internal/compose/historyfile.go -->
# Importing an Outlook data file

An Outlook data file (`.pst`) holds a mailbox you can no longer reach through Outlook's online
connection, such as an archive or an export. You can import it as past email of an Outlook
mailbox you have connected.

### How do I import an Outlook data file?
To import one, upload the file to a connected Outlook mailbox, check the folders, and start the import.
1. Open **Settings → Connections**, open the account's menu and choose **Import a PST file**.
2. Choose the `.pst` file. The folders of the file are listed with the number of emails in each.
3. Untick the folders you do not want, then press **Start import**.
The **Past email** row shows how far the import is. **Stop** keeps what was imported so far.
Also called: PST import, import an Outlook archive, import an Outlook export.

### Which folders are read?
Every folder with email is ticked, except **Deleted Items** and **Junk Email**. You can tick those too.
Empty folders are not listed as ticked. The import reads only the folders you leave ticked.

### Whose email is it?
The email belongs to the mailbox you connected, never to the owner named inside the file. The file's
owner name is not used for anything.

Imported email goes through the same checks as any other imported email. Mail from addresses and
domains you excluded is left out, internal mail is left out unless an Admin has authorized it, and an
email Margince already holds is not stored a second time. Importing the same file twice changes
nothing.

### Why was my file refused?
Margince tells you why and nothing is stored. Each refusal says what to do.
- **Not an Outlook data file.** Choose a `.pst` file exported from Outlook.
- **An older ANSI file.** Only the Unicode format is read. In Outlook, create a new data file, copy
  the mail into it and export that.
- **Password protected or encrypted.** Remove the protection in Outlook and export again.
- **Damaged.** Repair the file with Outlook's inbox repair tool and upload it again.
- **Too many folders or emails.** Export part of the mailbox and import it in pieces.
- **Too large.** A file may be up to 2 GB.

### What if the import stops?
If it stops on an error, start it again with the same file and folders. It continues where it
stopped. Only one import runs per mailbox at a time, and uploading a new file replaces the last
one you uploaded, so wait until a running import ends.

An Outlook data file imports only into a connected Outlook mailbox. Contacts, calendar and tasks inside
the file are not imported.
