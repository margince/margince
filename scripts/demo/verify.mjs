import { createHash } from "node:crypto";
import assert from "node:assert/strict";
import { createRequire } from "node:module";
import { readFile, writeFile } from "node:fs/promises";
import { join } from "node:path";
const { chromium, expect } = createRequire(
	new URL("../../frontend/package.json", import.meta.url),
)("@playwright/test");
const [dir, port] = process.argv.slice(2);
assert.match(port, /^\d+$/);
const app = "http://localhost:" + port;
const edition = JSON.parse(await readFile(join(dir, "edition.json"), "utf8"));
const keys = Object.fromEntries(
	(await readFile(join(dir, "records.jsonl"), "utf8"))
		.trim()
		.split("\n")
		.map((line) => JSON.parse(line)),
);
assert.deepEqual(keys.edition.slice(0, 2), [edition.locale, edition.day]);
const views = new URL("/mcp-apps/", app);
const digests = await (await fetch(new URL("digests.json", views))).json();
assert.ok(Object.keys(digests).length);
for (const [file, digest] of Object.entries(digests)) {
	const response = await fetch(new URL(file, views));
	assert.equal(response.status, 200, file);
	const content = Buffer.from(await response.arrayBuffer());
	assert.equal(createHash("sha256").update(content).digest("hex"), digest, file);
}
const browser = await chromium.launch();
try {
	for (const seat of ["admin", 0, 10]) {
		const page = await browser.newPage({
			viewport: { width: 1650, height: 880 },
		});
		const api = page.request;
		const ready = await api.get(app + "/readyz", { maxRedirects: 0 });
		assert.match(await ready.text(), /^ai: fake$/m);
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
		const visit = async (route, text) => {
			await page.goto(app + "/#/" + route);
			await page
				.locator("body")
				.getByText(text, { exact: false })
				.first()
				.waitFor({ timeout: 30000 });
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
		await visit(
			"home",
			edition.deals[seat === "admin" ? 34 : seat === 0 ? 0 : 32].name,
		);
		const home = await read("home/deals");
		assert.equal(home.review.coverage, "complete");
		assert.equal(home.plan.mode, "personal");
		const first = home.plan.items[0];
		assert.equal(
			first.obligation,
			"activity:" +
				keys[seat === "admin" ? "task2" : seat === 0 ? "task713" : "task710"],
		);
		const [title, reason] = first.why.split("\n");
		assert.ok(title && reason);
		await page
			.getByRole("heading", { name: title, exact: true })
			.first()
			.waitFor({ timeout: 6000 });
		await page
			.getByText(reason, { exact: true })
			.first()
			.waitFor({ timeout: 6000 });
		if (seat === "admin") {
			for (const deal of edition.deals.filter((d) => d.owner === "admin")) {
				await page.getByText(deal.name, { exact: true }).first().waitFor();
			}
			await page
				.getByText(edition.leads[8].full_name, { exact: false })
				.first()
				.waitFor();

			for (const name of ["Noa", "Milo", "Luca"]) {
				await page.getByText(name, { exact: false }).first().waitFor();
			}
			await page.screenshot({
				path: join(dir, "admin-home.png"),
				fullPage: true,
			});
			await page.goto(app + "/#/worklist");
			const drawer = page.getByRole("dialog");
			await drawer
				.getByText(/9 left today|9 noch offen heute|Còn 9 việc hôm nay/)
				.waitFor();
			// A linked deal can name the company in the list and the buyer in its task.
			const buyers = new Set(["Edda", "Milo", "Sina", "Kai", "Mira", "Toni", "Noa", "Luca", "Lena"]);
			const buttons = drawer.getByRole("list").first().getByRole("button");
			await expect(buttons).toHaveCount(buyers.size);
			for (const button of await buttons.all()) {
				await button.click();
				const buyer = await drawer.locator(".home-focus")
					.getByRole("heading", { name: new RegExp([...buyers].join("|")) })
					.first()
					.innerText({ timeout: 10000 });
				const found = [...buyers].find((name) => buyer.includes(name));
				assert.ok(found, buyer);
				buyers.delete(found);
			}
			assert.equal(buyers.size, 0);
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
			assert.match(home, /100[.,\s]000[.,]00/);
			assert.ok(home.includes(edition.deals[33].name));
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
			assert.equal(open, 10000000);
			assert.equal(weighted, 5800000);
			const offer = (await read("deals/" + keys.deal32 + "/offers")).data.find(
				(o) => o.id === keys.offer32,
			);
			assert.equal(offer.language, edition.locale);
			assert.equal(offer.net_minor, 4000000);
			const expires = new Date(edition.day + "T00:00:00Z");
			expires.setUTCDate(expires.getUTCDate() + 15);
			assert.equal(offer.valid_until, expires.toISOString().slice(0, 10));
			await visit("deals/" + keys.deal32, edition.deals[32].name);
			await page.goto(app + "/#/deals");
			const mine = { en: "Mine", de: "Meine", vi: "Của tôi" }[edition.locale];
			await page.getByText(mine, { exact: true }).first().click();
			const count = {
				en: "2 deals in Sales",
				de: "Deals in Sales: 2",
				vi: "2 deal trong Sales",
			}[edition.locale];
			await page.getByText(count, { exact: true }).first().waitFor();
			for (const amount of [
				/^€?42[.,]000(?:\s*€)? (expected|erwartet|dự kiến)$/,
				/^€?16[.,]000(?:\s*€)? (expected|erwartet|dự kiến)$/,
			]) {
				await page.getByText(amount).first().waitFor();
			}
			await page.screenshot({ path: join(dir, "10-board.png") });
		}
		await api.post(app + "/v1/auth/logout", { data: {} });
		await page.close();
	}
	await writeFile(
		join(dir, "verified.json"),
		JSON.stringify({
			day: edition.day,
			verifiedAt: new Date().toISOString(),
			locale: edition.locale,
			checked: [
				"default Home and nine distinct tasks in the Worklist",
				"complete personalized review with matching headline and reason for all three accounts",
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
