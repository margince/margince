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
// API fields stay ISO; only a Vietnamese document writes the day first.
const shown = (iso) =>
	model.locale === "vi" ? iso.split("-").reverse().join("/") : iso;
const days = (offset) => {
	const date = new Date(model.day + "T12:00:00Z");
	date.setUTCDate(date.getUTCDate() + offset);
	return shown(date.toISOString().slice(0, 10));
};
const currency = model.deals[0].currency;
const format = new Intl.NumberFormat(model.locale, {
	style: "currency",
	currency,
});
const money = (minor) =>
	format.format(minor / 10 ** format.resolvedOptions().maximumFractionDigits);
async function logo(page, company, i) {
	const domain = company.domain;
	if (!/^[a-z]+\.example$/.test(domain)) throw Error("Invalid brand");
	const bytes = await page.evaluate(
		({ i, name }) => {
			const canvas = document.createElement("canvas");
			canvas.width = canvas.height = 160;
			const ctx = canvas.getContext("2d");
			const hue = (i * 137) % 360;
			ctx.fillStyle = `hsl(${hue} 52% 24%)`;
			ctx.beginPath();
			ctx.roundRect(0, 0, 160, 160, 12 + (i % 5) * 12);
			ctx.fill();
			ctx.translate(80, 80);
			ctx.strokeStyle = `hsl(${(hue + 48) % 360} 80% 75%)`;
			ctx.lineWidth = 9;
			ctx.lineCap = "round";
			for (let k = 0; k < 3; k++) {
				ctx.beginPath();
				ctx.arc(
					0,
					0,
					62,
					(k * 2 * Math.PI) / 3,
					((k + 0.69) * 2 * Math.PI) / 3,
				);
				ctx.stroke();
			}
			ctx.fillStyle = "white";
			ctx.font = "bold 54px sans-serif";
			ctx.textAlign = "center";
			ctx.fillText(name.toUpperCase(), 0, 19);
			return canvas.toDataURL().split(",")[1];
		},
		// Vietnamese names open with the business type, so the mark takes the brand's initials.
		{
			i,
			name:
				model.locale === "vi"
					? company.display_name
							.split(" ")
							.slice(-3)
							.map((word) => word[0])
							.join("")
					: company.display_name.slice(0, 2),
		},
	);
	await writeFile(
		join(dir, "logos", domain + ".png"),
		Buffer.from(bytes, "base64"),
	);
}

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
	await mkdir(join(dir, "logos"), { recursive: true });
	await mkdir(join(dir, "documents"), { recursive: true });
	for (const [i, company] of model.accounts.entries()) {
		await logo(page, company, i);
		const deal = model.deals.find((d) => d.account === i);
		let title =
			model.stories[i]?.document ??
			tr("Account review|Kundenübersicht|Tổng quan khách hàng");
		let body = [
			company.description,
			company.facts[1][2] + " · " + company.facts[2][2],
			model.contacts[i].title + " · " + model.contacts[i].full_name,
			model.contacts[i].email,
		];
		if (deal)
			body.push(deal.name, money(deal.amount_minor), shown(deal.close));
		if (i === 40) {
			title = tr("Offer|Angebot|Báo giá");
			body = [
				tr("Inspection units|Prüfeinheiten|Thiết bị kiểm tra") +
					"   2 × " +
					money(model.products[0].unit_price_minor),
				tr(
					"Installation for both lines|Montage beider Linien|Lắp đặt cả hai dây chuyền",
				) +
					"   " +
					money(model.products[16].unit_price_minor),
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
			mark + "  ·  " + shown(model.day),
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
