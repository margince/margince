import { createHash } from "node:crypto";
import assert from "node:assert/strict";
import { createRequire } from "node:module";
import { readFile, writeFile } from "node:fs/promises";
import { join } from "node:path";
import { finishReindex } from "./reindex.mjs";
const { chromium, expect } = createRequire(
	new URL("../../frontend/package.json", import.meta.url),
)("@playwright/test");
const dir = process.cwd();
const port = Number(process.env.DEMO_FE_PORT);
assert.ok(Number.isInteger(port) && port > 0 && port <= 65535);
const local = new URL("http://localhost");
local.port = String(port);
const app = local.origin;
const edition = JSON.parse(await readFile(join(dir, "edition.json"), "utf8"));
const keys = Object.fromEntries(
	(await readFile(join(dir, "records.jsonl"), "utf8"))
		.trim()
		.split("\n")
		.map((line) => JSON.parse(line)),
);
assert.deepEqual(keys.edition.slice(0, 2), [edition.locale, edition.day]);
const views = new URL("/mcp-apps/", app);
async function localAsset(file) {
	const target = new URL(file, views);
	assert.equal(target.origin, app);
	assert.ok(target.pathname.startsWith(views.pathname));
	const response = await fetch(target, { redirect: "error" });
	assert.equal(response.status, 200, file);
	return response;
}
const digests = await (await localAsset("digests.json")).json();
assert.ok(Object.keys(digests).length);
for (const [file, digest] of Object.entries(digests)) {
	const response = await localAsset(file);
	const content = Buffer.from(await response.arrayBuffer());
	assert.equal(
		createHash("sha256").update(content).digest("hex"),
		digest,
		file,
	);
}
const ready = await (
	await fetch(new URL("/readyz", local), { redirect: "error" })
).text();
assert.match(ready, /^ai: (fake|unconfigured|configured)$/m);
const live = /^ai: configured$/m.test(ready);
const currency = edition.deals[0].currency;
const amountFormat = new Intl.NumberFormat(edition.locale, {
	style: "currency",
	currency,
});
const digits = amountFormat.resolvedOptions().maximumFractionDigits;
const minor = (amount) => amount * 10 ** digits;
// Vietnamese writes the given name last and shares it with no other buyer in the queue.
const given = (fullName) =>
	edition.locale === "vi"
		? fullName.split(" ").at(-1)
		: fullName.split(" ")[0];
// A figure as a pattern, whichever mark the screen groups thousands with.
const grouped = (amount) =>
	amount.toLocaleString("en").replaceAll(",", "[.,]");
const pipeline = [32, 33].map((n) => edition.deals[n].amount_minor);
const total = pipeline[0] + pipeline[1];
const expected = [pipeline[1] * 0.7, pipeline[0] * 0.4];
const named = (name) => new RegExp(`(^|\\s)${name}(?=$|[^\\p{L}])`, "u");
const browser = await chromium.launch();
try {
	for (const seat of ["admin", 0, 10]) {
		const page = await browser.newPage({
			viewport: { width: 1650, height: 880 },
		});
		const api = page.request;
		const login = await api.post(app + "/v1/auth/login", {
			maxRedirects: 0,
			data: {
				email: seat === "admin" ? "admin@demo.test" : edition.seats[seat].email,
				password: process.env.ADMIN_PASSWORD || "demo-password-123",
			},
		});
		assert.equal(login.status(), 200);
		async function read(path) {
			const response = await api.get(app + "/v1/" + path, { maxRedirects: 0 });
			assert.equal(response.status(), 200, path);
			return response.json();
		}
		assert.equal(
			(await read("me")).user.id,
			seat === "admin" ? keys.edition[2] : keys["seat" + seat],
		);
		const visibleText = (text, exact = true) =>
			page.getByText(text, { exact }).filter({ visible: true }).first();
		const visit = async (route, text) => {
			await page.goto(app + "/#/" + route);
			await visibleText(text, false).waitFor({ timeout: 30000 });
			await expect(page.locator("html")).toHaveAttribute(
				"lang",
				edition.locale,
			);
			if (seat === "admin" && route === "home") return;
			await page.screenshot({
				path: join(dir, seat + "-" + route.split("/")[0] + ".png"),
				fullPage: true,
			});
		};
		// The load runs without a model, so the search index is built once one is connected.
		// Without an embeddings model there is no index, and the route answers 501.
		if (seat === "admin" && live) {
			const index = await api.get(app + "/v1/embeddings/reindex/status", {
				maxRedirects: 0,
			});
			assert.ok([200, 501].includes(index.status()), "reindex status");
			if (index.status() === 200)
				await finishReindex({
					readStatus: () => read("embeddings/reindex/status"),
					start: async () => {
						const started = await api.post(app + "/v1/embeddings/reindex", {
							maxRedirects: 0,
							data: {},
						});
						assert.ok([202, 409].includes(started.status()), "reindex start");
					},
					pause: () => page.waitForTimeout(5000),
				});
		}
		if (seat === "admin") {
			const marks = new Set();
			for (const [n, company] of edition.accounts.entries()) {
				const path = "companies/" + keys["account" + n];
				const record = await read(path);
				assert.equal(record.display_name, company.display_name);
				assert.equal(record.description, company.description);
				assert.ok(record.logo_url.startsWith("/v1/" + path + "/logo?"));
				const logo = await api.get(app + record.logo_url, { maxRedirects: 0 });
				assert.equal(logo.status(), 200);
				assert.equal(logo.headers()["content-type"], "image/png");
				marks.add(
					createHash("sha256")
						.update(await logo.body())
						.digest("hex"),
				);
				await logo.dispose();
			}
			assert.equal(marks.size, edition.accounts.length);
			for (const [n, lead] of edition.leads.entries()) {
				if (lead.origin !== "website") continue;
				const record = await read("leads/" + keys["lead" + n]);
				assert.ok(record.last_inbound_id, lead.full_name);
				const message = await read("activities/" + record.last_inbound_id);
				assert.ok(message.body?.trim());
				assert.equal(message.direction, "inbound");
				if (lead.owner === "admin") {
					await visit("leads/" + record.id, message.body.split("\n")[0]);
				}
			}
		}
		const firstDeal =
			edition.deals[seat === "admin" ? 34 : seat === 0 ? 0 : 32];
		await visit("home", firstDeal.name.split(" · ").at(-1));
		const dealRow = async (deal) => {
			let row = page.locator(".daily-deal");
			for (const part of deal.name.split(" · "))
				row = row.filter({ hasText: part });
			await row.first().waitFor();
		};
		await dealRow(firstDeal);
		const home = await read("home/deals");
		const localDay = new Intl.DateTimeFormat("sv-SE", {
			timeZone: edition.locale === "de" ? "Europe/Berlin" : "Asia/Ho_Chi_Minh",
		});
		const today = localDay.format(new Date(home.as_of));
		if (seat === 10) {
			for (const [deal, task, mail] of [["deal32","task710","email0"],["deal33","task712","email1128"]]) {
                const response = home.deals.find((row) => row.id === keys[deal]);
                assert.equal(response.action?.task_id, keys[task]);
                assert.ok(!home.other_work.some((row) => row.id === keys[mail]));
            }
			const drawing = await read("activities/" + keys.task711);
			assert.equal(drawing.is_done, false);
			const due = localDay.format(new Date(drawing.due_at));
			assert.ok(
				(await read("activities/" + keys.email7)).body.includes(
					edition.locale === "vi"
						? due.split("-").reverse().join("/")
						: due,
				),
			);
			if (live)
				assert.equal(
					home.priority_order[0]?.obligation,
					"activity:" + keys.task710,
				);
		}
		if (live) {
			assert.equal(
				home.review?.coverage,
				"complete",
				"Request a live Home review for " + seat,
			);
			assert.equal(home.plan.mode, "personal");
			// A live buyer request can outrank the first saved decision.
			const top = home.priority_order[0];
			assert.equal(top?.origin, "reviewed");
			const first = home.plan.items.find(
				(item) => item.obligation === top.obligation,
			);
			assert.ok(first?.obligation && first.why?.trim());
			const parts = first.why.split("\n").filter(Boolean);
			// A ranked task can show its instructions instead of restating the review.
			const task = home.other_work?.find(
				(row) =>
					row.source === "task" && first.obligation === "activity:" + row.id,
			);
			const lead = page.locator(".daily-lead");
			// The visible headline is removed from the explanation and dates are localized.
			const reason = lead.getByText(parts.at(-1));
			const verdict = first.headline?.trim()
				? reason.or(lead.getByText(first.headline.trim()))
				: reason;
			const instructions = task?.why?.text?.trim();
			const recommendation = instructions
				? verdict.or(lead.getByText(instructions))
				: verdict;
			await recommendation
				.filter({ visible: true })
				.first()
				.waitFor({ timeout: 10000 });
		}
		if (seat === "admin") {
			for (const deal of edition.deals.filter((d) => d.owner === "admin"))
				await dealRow(deal);
			await page.screenshot({
				path: join(dir, "admin-home.png"),
				fullPage: true,
			});
			await page.goto(app + "/#/worklist");
			const drawer = page.getByRole("dialog");
			// Interview scheduling and pilot scope are separate from today's
			// shortlist and pilot-limit replies, even for the same buyers.
			const lead = (n) => given(edition.leads[n].full_name);
			const contact = (n) => given(edition.contacts[n].full_name);
			const buyers = [
				lead(26),
				contact(45),
				lead(8),
				lead(9),
				lead(10),
				lead(131),
				contact(42),
				contact(43),
				contact(44),
			];
			for (const [task, name] of [
				["task3", contact(43)],
				["task4", contact(44)],
				["task708", lead(71)],
				["task709", contact(45)],
			]) {
				const due = (await read("activities/" + keys[task])).due_at;
				if (localDay.format(new Date(due)) <= today) buyers.push(name);
			}
			const n = buyers.length;
			await drawer
				.getByText(
					new RegExp(
						`^(${n} left today|${n} noch offen heute|Còn ${n} việc hôm nay)$`,
					),
				)
				.waitFor();
			const buttons = drawer.getByRole("list").first().getByRole("button");
			await expect(buttons).toHaveCount(buyers.length);
			for (const button of await buttons.all()) {
				await button.click();
				const buyer = await drawer
					.locator(".home-focus")
					.locator(".voice-words, h2, h3")
					.filter({
						hasText: new RegExp(
							buyers.map((name) => named(name).source).join("|"),
							"u",
						),
					})
					.first()
					.innerText({ timeout: 10000 });
				const found = buyers.find((name) => named(name).test(buyer));
				assert.ok(found, buyer);
				buyers.splice(buyers.indexOf(found), 1);
			}
			assert.equal(buyers.length, 0);
			await buttons.first().click();
			await page.screenshot({ path: join(dir, "admin-worklist.png") });
		} else if (seat === 0) {
			await visit("leads", edition.leads[0].full_name);
			assert.equal((await read("leads/" + keys.lead0)).origin, "website");
			assert.equal(
				(await read("leads/" + keys.lead600)).assessment_status,
				"dormant",
			);
			await visit("deals/" + keys.deal0, edition.deals[0].name);
		} else {
			const home = await page.locator("body").innerText();
			const sum = grouped(total / 10 ** digits);
			assert.match(
				home,
				new RegExp(
					`^(?:My deals|Meine Deals|Deal của tôi)(?: · |\\s+)€?${sum}(?:[.,]00)?(?:\\s[€₫])?$`,
					"m",
				),
			);
			await dealRow(edition.deals[33]);
			let weighted = 0,
				open = 0;
			for (const n of [32, 33]) {
				const deal = await read("deals/" + keys["deal" + n]);
				assert.equal(deal.owner_id, keys.seat10);
				assert.equal(deal.expected_close_date, edition.deals[n].close);
				assert.equal(deal.status, "open");
				weighted += (deal.amount_minor * deal.win_probability) / 100;
				open += deal.amount_minor;
			}
			assert.equal(open, total);
			assert.equal(weighted, expected[0] + expected[1]);
			const offer = (await read("deals/" + keys.deal32 + "/offers")).data.find(
				(o) => o.id === keys.offer32,
			);
			assert.equal(offer.language, edition.locale);
			assert.equal(offer.net_minor, pipeline[0]);
			assert.equal(offer.currency, currency);
			const expires = new Date(edition.day + "T00:00:00Z");
			expires.setUTCDate(expires.getUTCDate() + 15);
			assert.equal(offer.valid_until, expires.toISOString().slice(0, 10));
			await visit("deals/" + keys.deal32, edition.deals[32].name);
			await page.goto(app + "/#/deals");
			const mine = { en: "Mine", de: "Meine", vi: "Của tôi" }[edition.locale];
			await visibleText(mine).click();
			const count = {
				en: "2 deals in Sales",
				de: "Deals in Sales: 2",
				vi: "2 deal trong Sales",
			}[edition.locale];
			await visibleText(count).waitFor();
			for (const amount of expected) {
				const figure = grouped(amount / 10 ** digits);
				await visibleText(
					new RegExp(
						`^€?${figure}(?:\\s*[€₫])? (expected|erwartet|dự kiến)$`,
					),
				).waitFor();
			}
			const collided = await page.locator(".board-band").evaluateAll((bands) =>
				bands.some((band) => {
					const total = band.querySelector(".board-col-money");
					const foot = band.querySelector(".board-band-foot");
					if (!total || !foot) return false;
					const a = total.getBoundingClientRect();
					const b = foot.getBoundingClientRect();
					return a.right > b.left && a.bottom > b.top && b.bottom > a.top;
				}),
			);
			if (collided) throw new Error("A stage total runs into its expected amount");
			await page.screenshot({ path: join(dir, "10-board.png") });
		}
		await api.post(app + "/v1/auth/logout", { data: {}, maxRedirects: 0 });
		await page.close();
	}
	await writeFile(
		join(dir, "verified.json"),
		JSON.stringify({
			day: edition.day,
			verifiedAt: new Date().toISOString(),
			locale: edition.locale,
			live,
			checked: [
				"each company and unique logo",
				"all website inquiries and the admin's lead pages",

				"default Home and distinct due tasks in the Worklist",
				...(live
					? [
							"personal review with a visible recommendation for all three accounts",
						]
					: []),
				"seller Home",
				"website lead",
				"dormant lead",
				"quiet proposal",
				"forecast Home",
				"weighted value calculated from API probabilities",
				"seller board shows 42000 and 16000",
				"offer total",
			],
		}),
	);
} finally {
	await browser.close();
}
