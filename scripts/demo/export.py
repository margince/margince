"""Materialize a dated rehearsal kit without contacting the product."""

import json
import sys
from datetime import date, timedelta
from html import escape
from pathlib import Path

from cast import synthetic_name
from edition import LOCALES, build
from guide import guide
from localize import label_amount, text_date
from mail import inbox


def export(locale, day, folder, port=None, records=None):
    data = build(locale, day)
    folder.mkdir(parents=True, exist_ok=True)

    def tr(words):
        return words.split("|")[LOCALES.index(locale)]

    cards = []
    title = tr("Sales rehearsal|Vertriebsprobe|Diễn tập bán hàng")
    html = [
        f'<!doctype html><html lang="{locale}"><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>{title}</title>',
        "<style>body{max-width:870px;margin:auto;color:#113731;background:#f6f8f6;font:17px/1.55 system-ui;padding:4%}section{border-top:2px solid #286b55;margin:32px 0}a{color:#175a44;margin-right:1em}h1,h2{font-family:Georgia,serif}blockquote{border-left:4px solid #cca35d;margin:0;padding:12px}</style>",
        f"<h1>{title} · {text_date(day.isoformat(), locale)}</h1>",
    ]
    html.append("<p>" + tr(
        "The records are fictional. Home recommendations require a connected model.|Die Daten sind fiktiv. Empfehlungen auf der Startseite erfordern ein verbundenes KI-Modell.|Đây là dữ liệu giả định. Cần kết nối mô hình AI để có đề xuất trên Trang chủ."
    ) + "</p>")
    link, checks = guide(data, folder, port, records)

    def deal_label(n):
        deal = data["deals"][n]
        return label_amount(deal["amount_minor"], deal["currency"], locale)

    if records is not None:
        html.append("<p>" + link("home", tr("Open Home|Startseite öffnen|Mở Trang chủ")) + "</p>")
    html.extend(
        [
            "<p>"
            + tr("Seller|Vertrieb|Nhân viên kinh doanh")
            + " · seat0@lattice.example · "
            + link("deal0", data["deals"][0]["name"])
            + "</p>",
            "<p>"
            + tr("Forecast|Prognose|Dự báo")
            + " · seat10@lattice.example · "
            + link("deal32", deal_label(32))
            + " + "
            + link("deal33", deal_label(33))
            + "</p>",
            '<p><a href="documents/40.pdf">'
            + tr("Offer|Angebot|Báo giá")
            + '</a><a href="#checks">'
            + tr("201 checks|201 Prüfpunkte|201 bước kiểm tra")
            + "</a></p>",
            "<nav>"
            + "".join(
                f'<a href="#{item["id"]}">{data["accounts"][item["account"]]["industry"]}</a>'
                for item in data["stories"][::5]
            )
            + "</nav>",
        ]
    )
    html.extend(inbox(data, folder, tr))
    for s in data["stories"]:
        i = s["account"]
        account = data["accounts"][i]
        name = synthetic_name(2400 + i, locale)
        transcript = tr("""Buyer: We need the {doc} before we can approve the order.
Seller: I will send it on {a}.
Buyer: Could you also separate delivery costs?
Seller: Yes. I will send the breakdown on {b}.
Buyer: I will confirm receipt on {c}.
Seller: When will the committee meet?
Buyer: On {d}. We might add a second site later.
Seller: Shall I quote that separately?
Buyer: Please wait until we decide.|Kunde: Vor der Freigabe brauchen wir das Dokument „{doc}“.
Vertrieb: Ich sende es am {a}.
Kunde: Können Sie die Lieferkosten einzeln ausweisen?
Vertrieb: Ja, ich schicke die Aufstellung am {b}.
Kunde: Ich bestätige den Eingang am {c}.
Vertrieb: Wann tagt der Ausschuss?
Kunde: Am {d}. Vielleicht kommt ein zweiter Standort dazu.
Vertrieb: Soll ich den gesondert anbieten?
Kunde: Bitte warten Sie unsere Entscheidung ab.|Khách: Bên mình cần {doc} rồi mới duyệt đơn được.
Bán hàng: Mình sẽ gửi vào ngày {a}.
Khách: Phí giao hàng có tách riêng được không?
Bán hàng: Được, mình gửi bảng chi tiết vào ngày {b}.
Khách: Nhận được thì ngày {c} mình báo lại.
Bán hàng: Khi nào hội đồng họp?
Khách: Ngày {d}. Sau này có thể bên mình thêm một cơ sở nữa.
Bán hàng: Có cần báo giá riêng cho cơ sở đó không?
Khách: Đợi bên mình quyết định đã.""").format(
            doc=s["document"], **{key: text_date((day + timedelta(days=n)).isoformat(), locale) for key, n in zip("abcd", [2, 3, 5, 8])}
        )
        cards.append(dict(name=name, email="review@" + account["domain"], transcript=transcript))
        key = s["id"]
        html.append(
            f'<section id="{key}"><h2>{link("account" + str(i), account["display_name"])} · {link("email" + str(8 + i), s["title"])}</h2><blockquote>{escape(s["message"])}</blockquote><p>{s["action"]}</p><p><b>{s["expect"]}</b></p>'
        )
        for path, label in [
            (key + ".jpg", "Card|Visitenkarte|Danh thiếp"),
            (key + ".txt", "Transcript|Transkript|Biên bản"),
            (f"documents/{i}.pdf", "File|Datei|Tài liệu"),
        ]:
            html.append(f'<a href="{path}">{tr(label)}</a>')
        html.append("</section>")
    html.extend(checks)
    data["cards"] = cards
    (folder / "edition.json").write_text(json.dumps(data, ensure_ascii=False, indent=2))
    (folder / "index.html").write_text("\n".join(html) + "</html>")


if __name__ == "__main__":
    for language in LOCALES:
        export(language, date.fromisoformat(sys.argv[1]), Path(".tmp/demo") / language)
