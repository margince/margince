<!-- prose:plain -->
<!-- describes: backend/internal/modules/deals/dealnametemplate.go backend/internal/modules/deals/suggestiondecide.go frontend/src/features/settings/settings.pipelinedealname.tsx -->
# Deal names

### How do I choose the name of deals Margince opens?
Margince names a deal after its company when it opens the deal itself, or when you accept a suggestion without typing a name. To name them differently, open **Settings** → **Deals**, choose the pipeline, fill in **Automatic deal name** and press **Save**.

Write **{company}** where the company's name goes and **{pipeline}** where this pipeline's name goes. "Partner acquisition {company}" names a deal "Partner acquisition Acme GmbH", and "{company} - {pipeline}" names it "Acme GmbH - Sales" in the Sales pipeline.

Margince refuses any other word between { and }, such as **{topic}**, and says which one. A name you type always wins. An empty field names the deal after the company. Deals that already exist keep their names. A name past 120 characters is cut at 120.
