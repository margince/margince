// Render inside Chromium so the release and local guide use the same layout.
import { createRequire } from "node:module";
import { readFile, writeFile, mkdir } from "node:fs/promises";
import { join } from "node:path";
const { chromium } = createRequire(
	new URL("../../frontend/package.json", import.meta.url),
)("@playwright/test");
const dir = process.cwd();
const model = JSON.parse(await readFile(join(dir, "edition.json"), "utf8"));
const language = ["en", "de", "vi"].indexOf(model.locale);
if (language < 0) throw Error("Unsupported language");
const tr = (words) => words.split("|")[language];
const days = (offset) => {
	const date = new Date(model.day + "T12:00:00Z");
	date.setUTCDate(date.getUTCDate() + offset);
	return date.toISOString().slice(0, 10);
};
const money = (cents) =>
	new Intl.NumberFormat(model.locale, {
		style: "currency",
		currency: "EUR",
	}).format(cents / 100);
const browser = await chromium.launch();
try {
	const page = await browser.newPage({ viewport: { width: 960, height: 560 } });
	await page.route("**/*", (route) => route.abort());
	await page.setContent(`<style>
    body{margin:0;font:22px/1.5 sans-serif;color:#153b34}
    main{padding:60px;border-top:18px solid #087362}
    h1{font:52px/1.15 Georgia,serif;margin:28px 0} small{letter-spacing:2px;color:#076a58}
    div{white-space:pre-line;overflow-wrap:anywhere}footer{margin-top:45px;padding-top:15px;border-top:1px solid #96afa4;font-size:16px}
    @page{size:A4;margin:0}
  </style><main><small></small><h1></h1><div></div><footer></footer></main>`);
	async function layout(...lines) {
		await page.evaluate(
			(values) =>
				document.querySelectorAll("main > *").forEach((el, i) => {
					el.textContent = values[i];
				}),
			lines,
		);
	}
	const mark = tr("Fictional example|Fiktives Beispiel|Ví dụ giả định");
	for (const story of model.stories) {
		const company = model.accounts[story.account];
		const contact = model.cards[story.account];
		await layout(
			company.display_name,
			contact.name,
			story.role + "\n" + contact.email,
			mark,
		);
		if ((await page.locator("main").evaluate((el) => el.offsetHeight)) > 560)
			throw Error("Card overflow");
		if (!/^[a-z]+[.][a-z]+$/.test(story.id)) throw Error("Invalid story ID");
		await page.screenshot({ path: join(dir, story.id + ".jpg"), quality: 93 });
		await writeFile(join(dir, story.id + ".txt"), contact.transcript);
	}
	await mkdir(join(dir, "documents"), { recursive: true });
	for (const [i, company] of model.accounts.entries()) {
		const deal = model.deals.find((d) => d.account === i);
		let title =
			model.stories[i]?.document ??
			tr("Account review|Kundenübersicht|Tổng quan khách hàng");
		let body = [
			company.industry,
			model.contacts[i].title + " · " + model.contacts[i].full_name,
			model.contacts[i].email,
		];
		if (deal) body.push(deal.name, money(deal.amount_minor), deal.close);
		if (i === 40) {
			title = tr("Offer|Angebot|Báo giá");
			body = [
				tr("Inspection units|Prüfeinheiten|Thiết bị kiểm tra") +
					"   2 × " +
					money(1800000),
				tr(
					"Installation for both lines|Montage beider Linien|Lắp đặt cả hai dây chuyền",
				) +
					"   " +
					money(400000),
				tr("Net total|Nettobetrag|Tổng trước thuế") +
					"   " +
					money(deal.amount_minor),
				tr("Expected decision|Erwartete Entscheidung|Dự kiến quyết định") +
					"   " +
					days(8),
				tr("Valid through|Gültig bis|Có hiệu lực đến") + "   " + days(15),
			];
		}
		await layout(
			"LATTICE VALE  /  " + company.display_name,
			title,
			body.join("\n\n"),
			mark + "  ·  " + model.day,
		);
		await page.pdf({
			path: join(dir, "documents", i + ".pdf"),
			preferCSSPageSize: true,
			printBackground: true,
		});
	}
} finally {
	await browser.close();
}
