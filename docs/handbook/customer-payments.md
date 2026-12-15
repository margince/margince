<!-- prose:plain -->
<!-- describes: frontend/src/features/brief/brief.payments.tsx frontend/src/features/brief/brief.payments.queries.ts backend/internal/modules/finance -->
# Customer payments

**Payments**, on **Home**, shows overdue invoices for the companies whose payment data you may read. You need both company and finance read access. It shows the companies you own or that someone shared with you, not those a teammate owns. An unshared account outside that scope adds nothing to the amounts, counts or invoice list.

It names up to three customers, starting with recent overdue invoices, then large amounts in the same currency. Each row gives the days its oldest invoice is overdue and the amount, in whole units. Under the rows, **Total** gives the overdue amount of each currency. When it adds up more companies than the rows name, it says how many, such as "Total, 5 companies". The line under the rows says when the accounting data was last read: only the time when that was today.

**View overdue invoices** opens the invoice list, with **Days late**, **Outstanding** and a total. Open a customer there to see its **Finance** tab.

Invoices more than 365 days overdue move to **Long overdue** at the foot of the section. The closed group shows the count and each currency total. Open it to check the amount, or open **View overdue invoices** for the rows. The group starts closed there too.

In **Settings**, open the accounting source and set **Long overdue after (days)** to change that age. It changes only the Home grouping. Company totals and the open amounts stay the same. Check write-offs in your accounting system. A credit note or void invoice leaves the overdue list after the next sync.

With no accounting source connected, or no linked company you may read, the section stays off Home. After a complete sync with no overdue invoices, the section leaves Home. While a first sync or a new customer link still waits for data, amounts stay hidden. If a later sync fails, the last good amounts stay with their date and a warning.

Disputed invoices and former customers stay out of collection work. Changes in access apply again on each invoice page. If a share ends, earlier pages are read again before the list continues.
