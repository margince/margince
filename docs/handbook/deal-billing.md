<!-- prose:plain -->
<!-- describes: backend/internal/modules/deals/winbilling.go backend/internal/modules/deals/pipelinebilling.go frontend/src/features/deals/dealbilling.edit.ts frontend/src/features/deals/deal360/winbilling.tsx frontend/src/features/settings/settings.pipelinebilling.tsx -->
# Deal billing

### When does Margince ask for a deal's billing?
In the pipeline's settings, choose an open stage for when to ask about billing and press **Save**. Margince asks in that stage and later open stages, and at win. **Only at win** leaves earlier moves alone.

The confirmation asks for missing **Work starts on**. A deal without product lines also asks for **Contract length (months)** and **Billing**. **Skip for now** moves the deal without filling those answers, including when you win it. A later qualifying move asks again.

Choose **One time** for one payment or **Monthly** for a payment each month. Enter the number of months for monthly payments. Each product keeps its own billing. A separate line holds any unassigned amount.

**About** shows the billing and term or **Varies by product**. If rounding changes the total, check the difference before you save.

Open **Edit** on the deal to fill in the same answers later. For a deal without lines, saving its months and billing creates the line. When rounding changes the total there, choose the rounded total before saving.
