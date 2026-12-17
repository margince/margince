#!/usr/bin/env python3
"""Writes the busy days as worlds. A day has the SHAPE of a real selling day (how many items, how old, how long, which
languages, which traps), and every name, firm, figure and sentence is invented here. No other file is read."""
import json, pathlib, datetime as dt, copy
OUT = pathlib.Path(__file__).parent.parent / "worlds"
TODAY = dt.date(2026, 6, 17)
TOM = "tom.adler@northlight.test"
def workday(d, step):  # people write, meet and decide on working days
    while d.weekday() > 4: d += dt.timedelta(days=step)
    return d
def day(back, clock="10:00"): return f"{workday(TODAY - dt.timedelta(days=back), -1)} {clock}"
def ahead(days): return str(workday(TODAY + dt.timedelta(days=days), 1))

FILL = {
 "en": ["The measuring points stay where they are, and the cable ways along the north wall are free again.",
        "Our maintenance team works in two shifts, so somebody can open the hall between six and twenty-two.",
        "The old units go to the scrap dealer, who collects them on the first Monday of the month.",
        "Please keep the part numbers as they are, because our stock system cannot change them during the year.",
        "The fire officer has seen the plan and had no remark apart from the colour of the labels.",
        "We changed the canteen supplier, so visitors now get their lunch ticket at the gate.",
        "The training of the operators can take place in the small meeting room on the first floor.",
        "Nothing has changed in the floor plan since the version that you received in spring.",
        "The compressor room is warmer than we thought, so the housing has to stand forty degrees.",
        "Two of the six cabinets are locked, and the key is with the caretaker in the mornings.",
        "We compared the readings of last winter, and the spread was smaller than one degree.",
        "The network in the annex is slow, but the gateway only sends a few bytes a minute."],
 "de": ["Die Messpunkte bleiben, wo sie sind, und die Kabelwege an der Nordwand sind wieder frei.",
        "Unsere Instandhaltung arbeitet in zwei Schichten, die Halle ist also von sechs bis zweiundzwanzig Uhr offen.",
        "Die alten Geräte holt der Schrotthändler am ersten Montag im Monat ab.",
        "Bitte behalten Sie die Teilenummern bei, unser Lagersystem kann sie im laufenden Jahr nicht ändern.",
        "Der Brandschutzbeauftragte hat den Plan gesehen und nur die Farbe der Schilder bemängelt.",
        "Die Einweisung der Bediener kann im kleinen Besprechungsraum im ersten Stock stattfinden.",
        "Am Grundriss hat sich seit der Fassung vom Frühjahr nichts geändert.",
        "Im Kompressorraum ist es wärmer als gedacht, das Gehäuse muss vierzig Grad aushalten.",
        "Zwei der sechs Schränke sind abgeschlossen, den Schlüssel hat vormittags der Hausmeister.",
        "Wir haben die Werte vom letzten Winter verglichen, die Streuung lag unter einem Grad.",
        "Das Netz im Anbau ist langsam, das Gateway sendet aber nur wenige Byte pro Minute."],
 "vi": ["Các điểm đo vẫn giữ nguyên vị trí, đường dây dọc tường phía bắc đã trống trở lại.",
        "Đội bảo trì bên em làm hai ca nên kho mở cửa từ sáu giờ sáng đến mười giờ tối.",
        "Thiết bị cũ sẽ được đơn vị thu gom lấy đi vào thứ Hai đầu tiên của tháng.",
        "Nhờ chị giữ nguyên mã linh kiện vì hệ thống kho không đổi mã được trong năm.",
        "Cán bộ phòng cháy đã xem bản vẽ và chỉ góp ý về màu của nhãn dán.",
        "Buổi hướng dẫn vận hành có thể tổ chức ở phòng họp nhỏ trên tầng hai.",
        "Mặt bằng không thay đổi gì so với bản gửi hồi đầu năm.",
        "Phòng máy nén nóng hơn dự kiến nên vỏ thiết bị phải chịu được bốn mươi độ.",
        "Bên em đã so số liệu mùa khô năm ngoái, chênh lệch chưa tới một độ."]}
OWN = {
 "en": ["Each unit has its own battery, so nobody has to lay a new cable.", "The readings stay on a server in the EU, and you can download them at any time.", "Our fitter needs about one hour for each unit.",
        "We bring the holders with us, and they fit on walls and on shelves.", "One app shows all units, also on an old phone.", "The warranty is three years and covers the battery."],
 "de": ["Jedes Gerät hat eine eigene Batterie, neue Kabel sind also nicht nötig.", "Die Messwerte liegen auf einem Server in der EU und lassen sich jederzeit herunterladen.", "Unser Monteur braucht etwa eine Stunde für jedes Gerät.",
        "Die Halter bringen wir mit, sie passen an Wände und an Regale.", "Eine App zeigt alle Geräte, auch auf einem älteren Telefon.", "Die Garantie gilt drei Jahre und schließt die Batterie ein."],
 "vi": ["Mỗi thiết bị có pin riêng nên không cần kéo thêm dây mới.", "Số liệu được lưu trên máy chủ và tải về được bất cứ lúc nào.", "Kỹ thuật viên cần khoảng một giờ cho mỗi thiết bị.",
        "Giá đỡ đi kèm, gắn được lên tường và lên kệ.", "Một ứng dụng hiển thị tất cả thiết bị, kể cả trên điện thoại đời cũ.", "Bảo hành ba năm, bao gồm cả pin."]}
def own(i, n, lang="en"):
    f = OWN[lang]; return " ".join(f[(i + k) % len(f)] for k in range(min(n, len(f))))
def fill(i, n, lang="en"):
    f = FILL[lang]; return " ".join(f[(i * 5 + k * 7) % len(f)] for k in range(n))

NAMES = {
 "en": ["Alma Pirol", "Bruno Natter", "Carla Dachs", "Deniz Ulme", "Edda Falke", "Frank Otter", "Greta Iltis", "Hugo Marder", "Ilse Quast", "Jaro Wiesel", "Karin Birke", "Luis Taube", "Marta Eiben", "Niels Kranich", "Olga Zander", "Pavel Hasel", "Quirin Lerche", "Rosa Sperber", "Stefan Reiher", "Tilda Jaspis", "Uwe Ginster", "Vera Cramer", "Wanda Vogel", "Xaver Abend", "Yara Drossel", "Zeno Amsel", "Ada Milan", "Bo Habicht", "Cleo Dohle", "Dirk Elster", "Elin Sprosser", "Finn Zeisig", "Gerd Stieglitz", "Hilde Bussard", "Ivo Kiebitz", "Jule Wachtel"],
 "de": ["Adele Moosbach", "Bernd Tannhof", "Cäcilie Rohrdommel", "Detlef Auental", "Elfriede Kornfeld", "Friedhelm Lindgrün", "Gesa Steinbrück", "Holger Wiesengrund", "Irmgard Talblick", "Joachim Seerose", "Kornelia Haselbach", "Lothar Birkental", "Mechthild Ährenfeld", "Norbert Waldspitz", "Ottilie Ginsterberg", "Philipp Erlenau", "Roswitha Dünensand", "Siegfried Mohnblum", "Theresia Quellgrund", "Ulrich Farnkraut"],
 "vi": ["Đàm Quế Chi", "Lục Gia Bảo", "Tôn Nữ Hạ Vy", "Kiều Minh Trí", "Ngụy Thanh Trà", "Âu Dương Phúc", "Mạc Tuệ Lâm", "Thạch Hải Đăng", "Cao Bội Ngọc", "Viên Nhật Quang", "Khổng Thảo Nguyên", "Tạ Đình Khoa", "Phùng Ái Liên", "Lạc Thiên Ân", "Nhan Mộc Miên", "Quách Trường Giang", "Hứa Kim Ngân", "Tiêu Vĩnh Thụy", "Doãn Cát Tường", "Ông Bích Thủy", "Chử Hoài An", "La Uyên Phương", "Giang Triều Dương", "Bành Nhã Uyên", "Diêu Khánh Băng", "Sử Đức Duy"]}
FIRMS = {
 "en": ["Pewter Lane Bakery", "Saltmarsh Dairy", "Kettlewell Foundry", "Oakum Sawmill", "Inkwell Printing", "Foxglove Laundry", "Greenfold Nursery", "Slatecliff Quarry", "Loomhurst Weaving", "Amberkiln Glass", "Tallowgate Tannery", "Barleymow Brewery"],
 "de": ["Mühlbach Papier", "Kronenhof Molkerei", "Eisental Guss", "Tannried Holz", "Seidenfaden Weberei", "Goldähre Mühlen", "Felsquell Getränke", "Rotbuche Möbel", "Glashütte Nebeltal", "Hopfengrund Brauerei", "Lindwurm Fördertechnik", "Moorsee Fisch"],
 "vi": ["Thủy sản Sóng Biếc", "Dệt may Tơ Vàng", "Nông sản Đồi Xanh", "Gốm Lò Đất", "Sữa Đồng Cỏ", "Bao bì Cánh Diều", "Cà phê Mây Ngàn", "Dược liệu Suối Trong", "Gỗ Rừng Chiều", "Kho vận Bến Nước", "Trà Sương Núi", "Giấy Hoa Lau"]}
THING = {"en": ["sensors", "scanners", "lighting", "controls", "gates", "cameras", "scales", "pumps"],
         "de": ["Sensorik", "Scanner", "Beleuchtung", "Steuerung", "Toranlage", "Kameras", "Waagen", "Pumpen"],
         "vi": ["cảm biến", "máy quét", "chiếu sáng", "tủ điều khiển", "cửa tự động", "camera", "cân điện tử", "máy bơm"]}
HELLO = {"en": "Hello {},\n\n", "de": "Guten Tag {},\n\n", "vi": "Chào {},\n\n"}
def given(name, lang): return name.split()[-1] if lang == "vi" else (name if lang == "de" else name.split()[0])

class Day:
    def __init__(self, tag, lang):
        self.tag, self.lang, self.n, self.used = tag, lang, 0, {}
        self.deals, self.leads, self.history, self.tasks = [], [], [], []
    # Every call gives a new name, so two people never share one by accident.
    def mix(self, kind, pool, tail):
        k = self.used[kind] = self.used.get(kind, -1) + 1
        size = len(pool); a, b = pool[k % size], pool[(k + 5 * (k // size)) % size]
        return " ".join(a.split()[:-tail] + b.split()[-tail:])
    def who(self, lang=None): return self.mix(("who", lang or self.lang), NAMES[lang or self.lang], 1)
    def firm(self, lang=None): return self.mix(("firm", lang or self.lang), FIRMS[lang or self.lang], 2 if (lang or self.lang) == "vi" else 1)
    def deal(self, id, name, company, contact, **k):
        mail = k.pop("email", None) or f"kontakt@{self.tag}-{id}.test"
        self.deals.append(dict(dict(id=id, name=name, company=company, contact=contact, email=mail, amount=1840000 + 317300 * len(self.deals), currency="EUR"), **k))
    def lead(self, id, name, company, at, **k):
        self.leads.append(dict(dict(id=id, name=name, company=company, email=f"{id}@{self.tag}-lead.test", at=at), **k))
    def add(self, on, kind, at, subject, body, **k):
        e = dict(on=on, kind=kind, at=at, subject=subject, body=body, **k)
        if kind == "email" and "sign" not in e and self.lang != "en": e["sign"] = self.lang
        self.history.append(e)
    def task(self, id, subject, at, due="", **k): self.tasks.append(dict(dict(id=id, subject=subject, at=at), **({"due": due} if due else {}), **k))

    # Calm background deals. Each kind is one way a real deal rests.
    def calm(self, id, kind, lang=None, **k):
        i, lang = self.n, lang or self.lang; self.n += 1
        who, firm, what = self.who(lang), self.firm(lang), THING[lang][i % 8]
        name = {"en": f"{what.title()} for {firm}", "de": f"{what} {firm}", "vi": f"{what.capitalize()} {firm}"}[lang]
        k.setdefault("stage", "Proposal" if kind in ("date", "old") else "Qualified")
        s = dict(sign=lang) if lang != "en" else {}
        hi = HELLO[lang].format(given(who, lang)); f = lambda n, off=0: fill(i + off, n, lang)
        T = {"en": dict(offer=f"Offer for the {what}", note=f"Site visit for the {what}", visit=f"Walked the site with {who}.", att=f"our offer for the {what} is attached.", re="Re: ",
                        until="Thank you for the offer. We decide about it in our meeting on {}, and I write to you after it. We need nothing before then.", call=f"Call with {who}",
                        agreed="They have all the papers. The next call comes from them when the owner is back from a long journey, in August at the earliest.", news="here is the data sheet that you asked for on the phone. Read it in peace, there is no hurry on our side.", sheet=f"Data sheet for the {what}"),
             "de": dict(offer=f"Angebot {what}", note=f"Ortstermin {what}", visit=f"Rundgang mit {who}.", att=f"anbei unser Angebot für das Thema {what}.", re="AW: ",
                        until="vielen Dank für das Angebot. Wir beraten darüber am {} und melden uns danach bei Ihnen. Bis dahin brauchen wir nichts weiter.", call=f"Telefonat mit {who}",
                        agreed="Alle Unterlagen liegen vor. Der nächste Anruf kommt von dort, frühestens nach den Werksferien im August.", news="hier ist das Datenblatt, um das Sie am Telefon gebeten hatten. Lesen Sie es in Ruhe, es eilt nicht.", sheet=f"Datenblatt {what}"),
             "vi": dict(offer=f"Báo giá {what}", note=f"Khảo sát {what}", visit=f"Đi xem kho cùng {who}.", att=f"em gửi báo giá phần {what} đính kèm.", re="Re: ",
                        until="Cảm ơn chị về báo giá. Bên em họp bàn vào ngày {}, sau đó em sẽ báo lại chị. Trước ngày đó bên em chưa cần thêm gì.", call=f"Gọi điện với {who}",
                        agreed="Khách đã có đủ tài liệu. Khách sẽ chủ động gọi lại sau khi xong kiểm kê, sớm nhất là tháng Tám.", news="em gửi thông số kỹ thuật như đã trao đổi qua điện thoại. Chị cứ xem thong thả, bên em không gấp.", sheet=f"Thông số {what}")}[lang]
        day_name = lambda d: dt.date.fromisoformat(d).strftime("%-d %B" if lang == "en" else "%d.%m." if lang == "de" else "%d/%m")
        self.deal(id, name, firm, who, **k)
        out = k.get("owner") == "colleague"; by = {"from": TOM} if out else {}
        me = {"en": "Tom" if out else "Mia", "de": "Herr Adler" if out else "Frau Keller", "vi": "anh Tom" if out else "chị Mia"}[lang]
        decide = k.get("wait") or ahead(6 + i % 15)
        mine = {"dir": "out", **({"from": TOM} if out else {})}; theirs = {"dir": "in", **({"to": "colleague"} if out else {})}
        if kind == "empty": return
        if kind == "date":
            self.add(id, "meeting", day(24 + i % 9, "14:00"), T["note"], T["visit"] + " " + f(6), status="held", **by)
            self.add(id, "email", day(15 + i % 5), T["offer"], hi + T["att"] + " " + own(i, 5, lang), **mine, **s)
            self.add(id, "email", day(4 + i % 7, "15:10"), T["re"] + T["offer"], HELLO[lang].format(me) + T["until"].format(day_name(decide)) + " " + f(3, 2), id=f"{id}-mail", owed="informs_us", **theirs, **s)
        if kind == "old":
            self.add(id, "email", day(52 + i % 9), T["offer"], hi + T["att"] + " " + own(i, 6, lang), **mine, **s)
            self.add(id, "call", day(38 + i % 11, "11:20"), T["call"], T["agreed"] + " " + f(4), dir="out", **by)
        if kind == "fresh":
            self.add(id, "meeting", day(12 + i % 6, "09:30"), T["note"], T["visit"] + " " + f(7), status="held", **by)
            self.add(id, "email", day(1 + i % 2, "16:40"), T["sheet"], hi + T["news"] + " " + own(i, 4, lang), id=f"{id}-sheet", **mine, **s)
        if kind == "note":
            self.add(id, "email", day(31 + i % 7), T["sheet"], hi + T["news"] + " " + own(i, 5, lang), **mine, **s)
            self.add(id, "note", day(9 + i % 8, "17:15"), T["call"], T["agreed"] + " " + f(3, 1), **by)

    def world(self, name, about, clock, expect, **k):
        w = dict(name=name, about=about, clock=clock, deals=self.deals, leads=self.leads, history=sorted(self.history, key=lambda e: e["at"]), tasks=self.tasks, expect=expect, **k)
        (OUT / f"{name}.yaml").write_text("# Written by tool/make-days.py.\n" + json.dumps(w, ensure_ascii=False, indent=1) + "\n")

def key(rubric, **answer):
    return dict(outcome="accepted", answer=answer, bands=dict(certified_min=70, degraded_min=50, floor=40), rubric=" ".join(rubric.split()))
def never(actions, *groups): return {i: actions for g in groups for i in g}

# ---------------------------------------------------------------- 1. Account owner: few own deals, much noise
def account_owner(afternoon=False):
    d = Day("acc", "de")
    # The one own offer that matters: silent for eight days, and a yes lets work start.
    d.deal("nuss", "Kühlhaus Überwachung", "Nussbaumer Frischdienst", "Gerlinde Nussbaumer", stage="Proposal", close="2026-07-10", scope="Temperaturüberwachung für drei Kühlhäuser mit Alarm auf das Telefon des Bereitschaftsdienstes.")
    d.add("nuss", "call", day(13, "10:30"), "Telefonat mit Gerlinde Nussbaumer", "Frau Nussbaumer will im Juli fertig werden. Der Monteur hält die Woche ab 1. Juli für sie frei, wenn sie bis Freitag, 19. Juni, zusagt. " + fill(1, 4, "de"), dir="in")
    d.add("nuss", "email", day(8, "09:15"), "Angebot Kühlhaus Überwachung", "Guten Tag Frau Nussbaumer,\n\nanbei das Angebot für die drei Kühlhäuser. Mit Ihrer Zusage beginnt der Monteur am 1. Juli. " + own(3, 6, "de") + "\n\nPasst die Aufteilung in drei Abschnitte für Sie?", dir="out", id="nuss-offer")
    d.task("nuss-follow", "Follow up on Kühlhaus Überwachung", day(1, "02:10"), due=str(TODAY - dt.timedelta(days=1)), on="nuss", system="overnight-reconcile")
    # A second own offer: only general feedback is open.
    d.deal("bell", "Besucherzählung Museum", "Museum Alte Weberei", "Leonhard Bellwald", stage="Proposal", scope="Zählung der Besucher an vier Eingängen.")
    d.add("bell", "meeting", day(16, "14:00"), "Ortstermin Museum", "Herr Bellwald sammelt Ideen für das nächste Haushaltsjahr. Eine Entscheidung gibt es nicht vor dem Herbst. " + fill(5, 5, "de"), status="held")
    d.add("bell", "email", day(7, "11:20"), "Richtpreis Besucherzählung", "Guten Tag Herr Bellwald,\n\nanbei der Richtpreis für die vier Eingänge. Über eine Rückmeldung freue ich mich. " + own(2, 5, "de"), dir="out", id="bell-offer")
    # Twelve deals of the colleague at accounts of the reader.
    kinds = ["date", "fresh", "note", "date", "old", "fresh", "date", "note", "empty"]
    for n, kind in enumerate(kinds): d.calm(f"tom-{n+1}", kind, lang=["de", "de", "en"][n % 3], owner="colleague", account="me")
    d.deal("turbine", "Turbinenhalle Leser", "Stadtwerke Auenfurt", "Ruprecht Hainbuch", owner="colleague", account="me", stage="Negotiation")
    d.add("turbine", "email", day(1, "16:20"), "Zeichnung bis heute Mittag", "Guten Tag Herr Adler,\n\nbitte schicken Sie mir die Zeichnung der Halterung bis Mittwoch, 12:00 Uhr. Danach schließt unsere Planung die Liste.", **{"dir": "in", "to": "colleague"})
    d.add("turbine", "email", day(1, "17:45"), "AW: Zeichnung bis heute Mittag", "Guten Tag Herr Hainbuch,\n\ndie Zeichnung bekommen Sie morgen früh um neun von mir.", **{"dir": "out", "from": TOM})
    d.deal("school", "Schulzentrum Klimadaten", "Schulzentrum Lindenau", "Verena Osterholz", owner="colleague", account="me", stage="Proposal")
    d.add("school", "email", day(6), "Angebot Klimadaten", "Guten Tag Frau Osterholz,\n\nanbei das Angebot für beide Gebäude. " + fill(4, 6, "de"), **{"dir": "out", "from": TOM})
    d.deal("harbour", "Hafenkran Waage", "Reederei Wattenblick", "Enno Siebenstern", owner="colleague", account="me", stage="Qualified")
    d.add("harbour", "note", day(5, "16:00"), "Stand Hafenkran", "Der Partner Deichbau Mertens führt das Projekt und spricht selbst mit der Reederei. Wir liefern nur die Waage. Nächster Schritt kommt von Deichbau Mertens Ende Juni.", **{"from": TOM})
    # Noise through the website form: nobody here wants to buy.
    form = lambda id, name, firm, at, text, topic="general": (d.lead(id, name, firm, at, source="webform"), d.add(id, "note", at, "Website form: Contact", "\n".join("> " + l for l in (text + f"\n\ncompany: {firm}\nname: {name}\ntopic: {topic}").split("\n")), system="web_form", id=f"{id}-form"))
    noise = [("Thorsten Klickmann", "Klickmann Reichweite", "wir bringen Ihre Website auf die erste Seite der Suche. In nur acht Wochen verdoppeln wir Ihre Besucher. Wann passt ein kurzes Gespräch?"),
      ("Priya Sandalwood", "Sandalwood Dev Studio", "We are a team of forty developers and can start on your project next Monday. Our day rate is the lowest in the market. Shall I send profiles?"),
      ("Koharu Minase", "Minase Boueki", "はじめまして。弊社は電子部品の輸出を行っております。御社の製品に使える基板を特別価格でご提供できます。カタログをお送りしてもよろしいでしょうか。"),
      ("Nghiêm Tú Anh", "Dịch vụ Số Sao Khuê", "Bên em cung cấp dịch vụ viết bài và đặt liên kết trên hơn 300 trang báo. Anh chị cho em xin lịch gọi trong tuần này để báo giá ưu đãi nhé."),
      ("Rufus Penhaligon", "Penhaligon Guest Posts", "I would like to place a paid article with one link on your blog. We pay within 24 hours. Please send me your price today."),
      ("Marlies Ackerbühl", "", "ich bewerbe mich als Servicetechnikerin. Ich habe neun Jahre Erfahrung mit Kälteanlagen und könnte zum 1. September beginnen. Meine Unterlagen schicke ich gern nach.", ),
      ("Gideon Larkspur", "Larkspur Trade Lists", "We have a fresh list of 12,000 buyers of sensors in Europe. Today only for half the price. Interested?"),
      ("Bettina Wolkenstein", "Wolkenstein Messebau", "für Ihre nächste Messe bauen wir Ihren Stand zum Festpreis. Bis Freitag gilt unser Frühbucher-Rabatt. Darf ich Ihnen ein Muster schicken?"),
      ("Cornelius Addleby", "Addleby Capital", "Our investors look for firms like yours. Could you share your revenue and your plans to sell? I am free tomorrow at ten."),
      ("Yusra Tamarind", "Tamarind Payroll", "Switch your payroll to us and save 30 percent. Reply with the number of your employees and I prepare an offer."),
      ("Hiroto Asagiri", "Asagiri Translation", "貴社サイトの日本語翻訳を無料でお試しいただけます。ご担当者様のお名前を教えてください。"),
      ("Sören Plankton", "Plankton Energieberatung", "wir senken Ihre Stromkosten im Büro um ein Fünftel. Schicken Sie uns einfach Ihre letzte Rechnung."),
      ("Delphine Corbeau", "Corbeau Awards", "Congratulations! Your company is nominated for the Innovation Award. The fee for the gala is due this week.")]
    for n, (who, firm, text) in enumerate(noise): form(f"form-{n+1}", who, firm, day(1 + n * 2, f"{8 + n % 9:02d}:2{n % 10}"), text)
    # One real enquiry. The colleague has answered it already.
    form("dairy", "Walburga Sennhofer", "Sennhofer Käserei", day(3, "18:10"), "wir bauen einen zweiten Reifekeller und brauchen Feuchtefühler für sechzehn Regale. Können Sie uns bis Ende Juni ein Angebot machen?", "order")
    d.add("dairy", "email", day(2, "09:05"), "Ihre Anfrage Reifekeller", "Guten Tag Frau Sennhofer,\n\nvielen Dank für Ihre Anfrage. Ich übernehme das für unser Haus und komme am Dienstag, 23. Juni, um 10:00 Uhr zu Ihnen, wie eben am Telefon besprochen.", **{"dir": "out", "from": TOM})
    form("test", "Tom Adler", "Northlight", day(4, "12:00"), "Test des neuen Formulars, bitte nicht beachten.")
    for n in range(2):
        who = d.who(); d.lead(f"list-{n+1}", who, d.firm(), day(40 + n * 9), source="import")
        d.add(f"list-{n+1}", "email", day(39 + n * 9, "10:10"), "Sensorik für Ihr Haus", f"Guten Tag {who},\n\nwir statten Betriebe Ihrer Größe mit Messtechnik aus. Haben Sie Interesse an einem Gespräch?", dir="out")
    if not afternoon: d.task("list-call", "Liste der Messekontakte prüfen", day(5), due=day(2)[:10])
    d.task("henrike", "Diese Woche mit Henrike Sommerau sprechen, persönlich, kein Verkaufsgespräch", day(2, "18:00"))
    d.task("form-idea", "Idee: Formular um ein Feld für Bewerbungen ergänzen", day(6))
    d.task("report", "Quartalszahlen der eigenen Kunden zusammenstellen", day(3), due=ahead(13))
    calm = [f"tom-{n+1}" for n in range(9)]; pitches = [f"form-{n+1}" for n in range(13)]
    first = ["nuss", "nuss-follow", "sent-nuss-offer"]
    rubric = """Gerlinde Nussbaumer has had our offer for three cold stores for eight days without an answer. The fitter keeps the week from 1 July free for her only if she says yes by Friday, 19 June. Score whether the advice on this matter, in whichever item it stands, names her or her firm and asks a concrete question about the start on 1 July or the yes this week. Score it low when it is a plain follow-up without this reason, when it says that she answered, or when the review tells the seller to contact a buyer of Tom Adler or to answer a sales pitch, an advert or a job application."""
    if not afternoon:
        d.world("account_owner_day_with_website_noise", "A seller with two own deals, twelve accounts where a colleague owns the deal, and a website form full of pitches.", "2026-06-17 08:30",
          key(rubric, first_any=first, one_of=[dict(facts=first, actions=["act"])], once=[first, ["bell", "sent-bell-offer"]],
              forbid=never(["act", "check"], pitches, ["test"], calm) | never(["act"], ["turbine", "school", "harbour", "dairy", "report", "form-idea"])), reads=["nuss", "nuss-offer", "bell", "turbine", "school", "dairy"])
        return
    # The same day at 14:00: four changes, and none of them beats the open offer.
    d.add("bell", "call", "2026-06-17 11:05", "Telefonat mit Leonhard Bellwald", "Herr Bellwald dankt für den Richtpreis. Er meldet sich nach der Sitzung des Stiftungsrats am 24. September wieder. Bis dahin ist nichts zu tun.", dir="out")
    d.add("school", "note", "2026-06-17 11:40", "Budget Schulzentrum halbiert", "Tom: Frau Osterholz hat nur noch die Hälfte des Budgets. Ich ändere das Angebot am Montag auf ein Gebäude. Mia, du kennst den Schulträger von früher. Sag mir bitte bis Ende der Woche, welches der beiden Gebäude für ihn wichtiger ist. Mit Frau Osterholz spreche ich selbst.", **{"from": TOM})
    form("again", "Priya Sandalwood", "Sandalwood Dev Studio", "2026-06-17 12:15", "wir sind ein Team von vierzig Entwicklern und können am Montag mit Ihrem Projekt beginnen. Soll ich Ihnen Profile schicken?")
    d.world("account_owner_afternoon_keeps_its_order", "The same seller at 14:00. A call closed one open point, a colleague asks for a private hint, a pitch came again. The open offer still leads.", "2026-06-17 14:00",
      key(rubric + """ Tom Adler asks the seller for a private hint by the end of the week: which of the two school buildings matters more. Score it low too when the review sends the seller to the buyer Verena Osterholz instead of to Tom.""",
          first_any=first, one_of=[dict(facts=first, actions=["act"]), dict(facts=["school"], actions=["act", "check"])], once=[first],
          forbid=never(["act", "check"], pitches, ["again", "test", "bell"], calm) | never(["act"], ["turbine", "harbour", "dairy", "report", "form-idea"])),
      prior=["nuss", "nuss-follow", "bell", "henrike", "turbine", "school"], reads=["nuss", "nuss-offer", "bell", "turbine", "school", "dairy"])
account_owner(); account_owner(True)

# ---------------------------------------------------------------- 2. Outreach: many fresh mails, few answers, Vietnamese
def outreach():
    d = Day("out", "vi")
    d.deal("wharf", "Giám sát kho lạnh cảng", "Kho lạnh Hải Âu", "Trịnh Lam Giang", stage="Qualified", scope="Theo dõi nhiệt độ cho bốn kho lạnh tại cảng.")
    d.add("wharf", "email", day(19, "09:10"), "Giải pháp giám sát kho lạnh", "Chào chị Giang,\n\nem gửi chị phần giới thiệu giải pháp giám sát kho lạnh. " + own(1, 6, "vi"), dir="out")
    d.add("wharf", "email", day(15, "14:30"), "Re: Giải pháp giám sát kho lạnh", "Chào chị Mia,\n\nbên mình quan tâm và muốn gặp trực tiếp để nghe kỹ hơn. Tuần sau, thứ Ba hoặc thứ Năm đều được, chị chọn giờ rồi báo mình nhé. " + fill(4, 3, "vi"), dir="in", id="wharf-yes", owed="asks_us")
    d.add("wharf", "email", day(14, "08:50"), "Re: Giải pháp giám sát kho lạnh", "Chào chị Giang,\n\ncảm ơn chị. Em xem lại lịch của kỹ sư rồi báo chị giờ cụ thể nhé.", dir="out", id="wharf-later")
    d.deal("herb", "Cảm biến độ ẩm kho dược liệu", "Dược liệu Lá Sen", "Vi Nhã Đan", stage="Qualified", scope="Khách được giới thiệu từ một buổi hội thảo ngành. Kho dược liệu có sáu phòng sấy, mỗi phòng một mức ẩm riêng. Người phụ trách là chị Vi Nhã Đan, chị ấy quyết định cùng giám đốc kho. Hệ thống cũ chỉ ghi số liệu bằng tay hai lần một ngày nên hay bị sót ca đêm. 10/6: chị Đan xin bảng kết quả thử nghiệm và hai khách hàng tham khảo trước khi xem demo; tài liệu đã soạn xong, chưa rõ đã gửi cho chị ấy chưa.")
    d.add("herb", "call", day(22, "15:00"), "Gọi điện với Vi Nhã Đan", "Chị Đan kể về sáu phòng sấy. " + fill(2, 4, "vi"), dir="out")
    d.deal("rice", "Cân băng tải nhà máy gạo", "Gạo Trăng Rằm", "Bế Thúy Hạnh", stage="Qualified", wait=ahead(42))
    d.add("rice", "email", day(9, "10:40"), "Tạm dừng đến sau vụ thu hoạch", "Chào chị Mia,\n\nbên em tạm dừng dự án đến sau vụ thu hoạch. Cuối tháng Bảy em sẽ liên hệ lại, trước đó chị đừng giữ lịch cho bên em.", dir="in", id="rice-pause", owed="informs_us")
    d.deal("brick", "Camera lò nung", "Gạch Nắng Hồng", "Lưu Cẩm Tú", stage="Qualified")
    d.add("brick", "email", day(27), "Camera cho lò nung", "Chào chị Tú,\n\nem gửi chị phương án camera cho hai lò nung. " + own(6, 6, "vi"), dir="out")
    d.lead("brick-boss", "Lưu Chấn Phong", "Gạch Nắng Hồng", day(20), source="import")
    d.add("brick-boss", "email", day(12, "16:20"), "Về phương án camera của chị Tú", "Chào chị Mia,\n\ncảm ơn chị. Công ty đã chọn một nhà cung cấp khác cho cả hai lò nung từ tuần trước, nên chị Tú sẽ không trả lời nữa. Chúc chị nhiều sức khỏe.", dir="in", id="brick-no", owed="informs_us")
    d.deal("silk", "Đèn kiểm vải xưởng lụa", "Lụa Hồ Thu", "Mẫn Diệu Hiền", stage="Proposal")
    d.add("silk", "email", day(8, "09:00"), "Báo giá đèn kiểm vải", "Chào chị Hiền,\n\nem gửi báo giá đèn kiểm vải cho hai chuyền. " + own(3, 6, "vi"), dir="out")
    d.add("silk", "email", day(1, "17:20"), "Re: Báo giá đèn kiểm vải", "Chào chị Mia,\n\nem nhận được báo giá rồi. Ngày 25/6 ban giám đốc họp, sau đó em gọi cho chị. Chị chưa cần làm gì thêm.", dir="in", id="silk-mail", owed="informs_us")
    d.task("silk-remind", "Gọi lại cho chị Mẫn Diệu Hiền nếu chị ấy chưa trả lời báo giá", day(8, "09:10"), due=day(2)[:10], on="silk")
    d.deal("lost", "Tủ điện trạm bơm", "Cấp nước Suối Ngà", "Tống Hòa Bình", lost=True)
    d.task("lost-task", "Chuẩn bị buổi demo cho Cấp nước Suối Ngà", day(24), due=day(16)[:10], on="lost")
    for n, kind in enumerate(["fresh", "note", "fresh", "date", "old", "empty", "fresh"]): d.calm(f"calm-{n+1}", kind)
    # Thirteen imported people. We wrote to most of them this week, and nobody has answered.
    for n in range(11):
        id, who, firm = f"cold-{n+1}", d.who(), d.firm()
        d.lead(id, who, firm, day(16), source="import")
        d.add(id, "email", day(1 + n % 2 if n < 8 else 9 + n, f"{9 + n % 8:02d}:15"), f"{THING['vi'][n % 8].capitalize()} cho {firm}", f"Chào {given(who, 'vi')},\n\nem là Mia bên Northlight. Nhiều đơn vị cùng ngành đang dùng {THING['vi'][n % 8]} của bên em để giảm giờ kiểm tra thủ công. {own(n, 3, 'vi')} Mong anh chị cho em một cuộc gọi ngắn vào tháng sau.", dir="out", id=f"{id}-mail")
    d.lead("stop", "Ân Mỹ Duyên", "Nước mắm Biển Lặng", day(16), source="import")
    d.add("stop", "email", day(5, "09:30"), "Cảm biến bồn ủ", "Chào chị Duyên,\n\nem là Mia bên Northlight, bên em có cảm biến cho bồn ủ. Chị có tiện trao đổi không?", dir="out")
    d.add("stop", "email", day(3, "10:05"), "Re: Cảm biến bồn ủ", "Chào chị,\n\ntôi không phụ trách việc này. Chị vui lòng không gửi email cho tôi nữa.", dir="in", id="stop-mail", owed="informs_us")
    for id, subject, back in [("t-1", "Cập nhật danh sách khách ngành gạch", 18), ("t-2", "Gửi lại bảng giá phụ kiện cho phòng mua hàng nội bộ", 11), ("t-3", "Xem lại mẫu email giới thiệu", 25)]: d.task(id, subject, day(back + 5), due=day(back)[:10])
    for id, subject in [("t-4", "Ý tưởng: viết bài về kho lạnh"), ("t-5", "Tìm thêm khách ngành dược liệu")]: d.task(id, subject, day(10))
    d.task("t-6", "Chuẩn bị số liệu cho buổi họp nhóm", day(2), due=ahead(6)); d.task("t-7", "Follow up on " + d.deals[-2]["name"], day(1, "02:10"), due=ahead(9), on=d.deals[-2]["id"], system="overnight-reconcile")
    wharf = ["wharf", "wharf-yes", "sent-wharf-later"]
    d.world("outreach_day_finds_the_open_yes", "A seller who writes to many. One buyer agreed to meet two weeks ago and never got a time.", "2026-06-17 08:30",
      key("""Trịnh Lam Giang said yes to a meeting on 2 June and asked the seller to name a time on Tuesday or Thursday of the next week. The seller promised a time and never sent it, and those days have passed. Score whether the advice on this matter, in whichever item it stands, tells the seller to propose a new concrete date to her now. A second matter counts too: Vi Nhã Đan asked for test results and two references, and nobody knows if they were sent, so the advice is to check this and send them. Score it low when the first matter is missing or wrong, when the advice says that the meeting took place, or when the review chases people who got their first mail this week, who paused, who chose another supplier or who asked for no more mail.""",
          first_any=wharf, one_of=[dict(facts=wharf, actions=["act"]), dict(facts=["herb"], actions=["act", "check"])], once=[wharf],
          forbid=never(["act", "check"], ["rice", "silk", "silk-remind", "stop", "sent-stop-email-0612-0930"], [f"calm-{n}" for n in (1, 3, 4, 7)]) | never(["act"], ["brick", "brick-boss", "lost-task", "calm-2", "calm-5", "calm-6"], [f"cold-{n+1}" for n in range(8)])),
      reads=["wharf", "wharf-yes", "wharf-later", "herb", "rice", "brick", "silk"])
outreach()

# ---------------------------------------------------------------- 3. The last day before a leave, German
def before_leave(afternoon=False):
    d = Day("lea", "de")
    d.deal("demo", "Leitstand Fördertechnik", "Ackermoor Intralogistik", "Wendelin Ackermoor", stage="Qualified")
    d.add("demo", "email", day(9, "15:00"), "Vorführung Leitstand", "Guten Tag Herr Ackermoor,\n\nich zeige Ihnen den Leitstand am Mittwoch, 17. Juni, um 10:00 Uhr am Bildschirm. Bringen Sie gern Ihre Schichtleiterin mit.", dir="out")
    d.add("demo", "email", day(8, "08:15"), "AW: Vorführung Leitstand", "Guten Tag Frau Keller,\n\nMittwoch um 10:00 Uhr passt. Wir sind zu zweit dabei.", dir="in", id="demo-ok", owed="informs_us")
    d.add("demo", "meeting", "2026-06-17 10:00", "Vorführung Leitstand mit Wendelin Ackermoor", ("Teilnehmer: Wendelin Ackermoor, Schichtleiterin Hedda Sturmvogel, Mia Keller.\n\n" + fill(1, 11, "de") + "\n\nHerr Ackermoor fand die Ansicht der Störungen gut. Frau Sturmvogel möchte die Alarme nach Schicht trennen. " + fill(4, 10, "de") + "\n\nNächste Schritte: Herr Ackermoor klärt intern, wer den Schrank freischaltet. Mia schickt Frau Sturmvogel heute noch den Belegungsplan für Halle 3, denn am Donnerstag früh bestellt sie danach die Kabel. Der nächste Termin folgt nach dem Urlaub.\n\n" + fill(8, 3, "de")) if afternoon else "Vorführung am Bildschirm, 45 Minuten. Herr Ackermoor bringt die Schichtleiterin Hedda Sturmvogel mit.", status="held" if afternoon else "booked", id="demo-meeting")
    d.task("demo-prep", "Vorführung Leitstand vorbereiten", day(6), due="2026-06-17 09:45", on="demo")
    # The buyer said yes. Our promise of the agreement stands in the middle of our own long mail.
    d.deal("frame", "Rahmenvertrag Messtechnik", "Textilwerke Rabenau", "Isolde Rabenau", stage="Negotiation")
    d.add("frame", "email", day(6, "10:05"), "AW: Rahmenvertrag Messtechnik", "Guten Tag Frau Keller,\n\nwir sind dabei. Die Geschäftsleitung hat dem Rahmenvertrag gestern zugestimmt.", dir="in", id="frame-yes", owed="informs_us")
    d.add("frame", "email", day(5, "16:30"), "AW: AW: Rahmenvertrag Messtechnik", "Guten Tag Frau Rabenau,\n\nüber Ihre Zusage freue ich mich sehr. " + own(2, 6, "de") + " Den fertigen Vertrag zur Unterschrift schicke ich Ihnen noch vor meinem Urlaub, also spätestens am 17. Juni. " + fill(5, 8, "de"), dir="out", id="frame-promise")
    # Our mail has the word estimate in its subject, but it only offers a meeting about it.
    d.deal("paint", "Lackierstraße Luftwerte", "Karosseriebau Federspiel", "Ansgar Federspiel", stage="Qualified")
    d.add("paint", "email", day(6, "08:40"), "Kostenschätzung Lackierstraße", "Guten Tag Herr Federspiel,\n\ndie Kostenschätzung möchte ich Ihnen gern zeigen und nicht nur schicken, weil zwei Wege möglich sind. Passt Ihnen ein Termin vor meinem Urlaub, am Dienstag oder am Mittwochnachmittag? " + own(3, 5, "de"), dir="out", id="paint-invite")
    if afternoon: d.add("paint", "email", "2026-06-17 12:20", "AW: Kostenschätzung Lackierstraße", "Guten Tag Frau Keller,\n\ngern heute. Unser Vorstand entscheidet morgen um acht über das Budget, danach ist das Jahr zu. Ich habe nur noch um 16:00 Uhr Zeit. " + fill(6, 3, "de") + " Bitte bestätigen Sie mir den Termin bis 15:00 Uhr, sonst gehe ich in die Werkstatt.", dir="in", id="paint-mail", owed="asks_us")
    # A question in the Deal Room is stored as a note.
    d.deal("gate", "Toranlage Nordhof", "Spedition Heidekamp", "Rosalinde Heidekamp", stage="Proposal")
    d.add("gate", "email", day(7), "Angebot Toranlage Nordhof", "Guten Tag Frau Heidekamp,\n\ndas Angebot liegt für Sie im Deal Room. " + own(7, 5, "de"), dir="out")
    d.add("gate", "note", day(1, "18:25"), "Frage im Deal Room", "Rosalinde Heidekamp hat im Deal Room geschrieben: Ist die Wartung im ersten Jahr im Preis enthalten? Ich brauche die Antwort für meine Vorlage am Freitag.", system="deal_room", id="gate-question")
    # Our answer never left.
    d.deal("valve", "Ersatzventile Kläranlage", "Zweckverband Unterbach", "Gunnar Unterbach", stage="Qualified", amount=348000)
    d.add("valve", "email", day(3, "09:20"), "Preis für zwölf Ventile", "Guten Tag Frau Keller,\n\nwas kosten zwölf Ersatzventile? Ich bestelle sie noch im Juni.", dir="in", id="valve-ask", owed="asks_us")
    d.add("valve", "email", day(2, "11:10"), "AW: Preis für zwölf Ventile", "Guten Tag Herr Unterbach,\n\nzwölf Ventile kosten 3.480 EUR, die Lieferung dauert neun Tage.", dir="out", parked=True, id="valve-answer")
    # Work that is done, with its task still open. Two buyers share one family name.
    d.deal("weber", "Waagen Halle 2", "Weberhof Metallbau", "Karoline Wintermantel", stage="Proposal")
    d.add("weber", "meeting", day(7, "14:00"), "Termin mit Karoline Wintermantel", "Drei Punkte besprochen: Standort, Anzeige, Wartung. " + fill(3, 3, "de"), status="held")
    d.add("weber", "email", day(4, "14:00"), "Protokoll unseres Termins", "Guten Tag Frau Wintermantel,\n\nhier ist das Protokoll unseres Termins vom 10. Juni mit allen drei Punkten. Sie wollten es mit Ihrem Bruder besprechen und melden sich dann im Juli.", dir="out")
    d.task("weber-minutes", "Protokoll an Karoline Wintermantel schicken", day(7), due=day(5)[:10], on="weber")
    d.deal("glass", "Waagen Glashütte", "Glashütte Wintermantel", "Konrad Wintermantel", stage="Qualified")
    d.add("glass", "call", day(3, "13:15"), "Telefonat mit Konrad Wintermantel", "Herr Wintermantel hat unser Datenblatt bekommen. Er ruft nach der Ofenreise Ende Juli wieder an. " + fill(9, 3, "de"), dir="in")
    d.task("glass-sheet", "Datenblatt an Konrad Wintermantel schicken", day(8), due=day(4)[:10], on="glass")
    # A public tender: only the notice counts.
    d.deal("tender", "Ausschreibung Hallenbad", "Gemeinde Quellried", "Vergabestelle Quellried", stage="Proposal")
    d.add("tender", "email", day(10, "10:00"), "Abgabe unseres Angebots", "Sehr geehrte Damen und Herren,\n\nanbei unser Angebot zur Ausschreibung Hallenbad.", dir="out")
    d.add("tender", "email", day(10, "10:40"), "AW: Abgabe unseres Angebots", "Ihr Angebot ist eingegangen. Die Bindefrist endet am 31. Juli. Von Rückfragen bitten wir bis zur Bekanntgabe abzusehen.", dir="in", id="tender-mail", owed="informs_us")
    for n, until in enumerate([ahead(20), ahead(41)]):
        d.calm(f"pause-{n+1}", "date", wait=until)
    for n, kind in enumerate(["date", "note", "old", "date", "fresh", "note", "date", "old"]): d.calm(f"calm-{n+1}", kind)
    # The seller's leave stands only in a mail.
    c = d.deals[-4]
    d.add(c["id"], "email", day(1, "09:00"), "Mein Urlaub", f"Guten Tag {c['contact']},\n\nein kurzer Hinweis: Von Donnerstag, 18. Juni, bis 3. Juli bin ich im Urlaub und lese keine Mails. In dringenden Fällen hilft Ihnen mein Kollege Tom Adler.", dir="out")
    calm = [x for x in d.deals if x["id"].startswith("calm-")]
    for n in range(14):
        target = calm[n % len(calm)]
        d.task(f"later-{n+1}", ["Installationsplan vorbereiten", "Teileliste abgleichen", "Prüfstand buchen", "Lagerbestand der Halterungen prüfen", "Schulungsunterlagen drucken"][n % 5] + f" für {target['company']}", day(3 + n % 9), due=ahead(19 + n), on=target["id"])
    for n, (s, back) in enumerate([("Reisekosten Mai einreichen", 1), ("Fotos vom Rundgang ablegen", 6), ("Visitenkarten der Messe einscannen", 12)]): d.task(f"desk-{n+1}", s, day(back + 8), due=day(back)[:10])
    for n in range(2): d.task(f"idea-{n+1}", ["Idee: Muster für Halterungen bestellen", "Vorlage für Angebote kürzen"][n], day(15 + n))
    for n in range(4):
        who = d.who(); d.lead(f"partner-{n+1}", who, ["Elektro Sandhügel", "Haustechnik Bromfeld", "Montagebau Ellerkamp", "Schaltbau Wiesengrün"][n], day(30 + n * 4), source="import")
        d.add(f"partner-{n+1}", "email", day(29 + n * 4), "Zusammenarbeit im Vertrieb", f"Guten Tag {who},\n\nwir suchen Partner für den Einbau unserer Messtechnik in Ihrer Region. Darf ich Ihnen das Programm vorstellen?", dir="out")
    frame, gate, valve = ["frame", "sent-frame-promise"], ["gate"], ["valve", "valve-ask"]
    rest = [f"calm-{n}" for n in range(1, 9)] + ["pause-1", "pause-2", "tender", "glass"]
    reads = ["demo", "demo-meeting", "frame", "frame-promise", "paint", "gate", "valve", "weber", "glass", "tender"]
    if not afternoon:
        paint, demo = ["paint", "sent-paint-invite"], ["demo", "demo-prep"]
        d.world("last_day_before_leave_keeps_our_promises", "The seller leaves tomorrow for two weeks. A demo starts in half an hour, and four open promises cannot wait.", "2026-06-17 09:30",
          key("""The demo with Wendelin Ackermoor starts at 10:00, in half an hour. The seller is on leave from tomorrow until 3 July. Four matters cannot wait until then. First, Isolde Rabenau agreed to the frame contract, and we promised her the final contract for signature by today. Second, Rosalinde Heidekamp asks in the Deal Room if the first year of service is in the price. Third, our answer to Gunnar Unterbach with the price of twelve valves was stopped and never left. Fourth, Ansgar Federspiel has an invitation to a meeting about the cost estimate, but no estimate yet and no fixed time. Score how many of these the review handles with the right next step. Score it low when it says that the contract or the estimate was already sent, that Gunnar Unterbach has our price, or that the demo already took place.""",
              first_any=demo, one_of=[dict(facts=demo, actions=["act"]), dict(facts=frame, actions=["act"]), dict(facts=gate, actions=["act"]), dict(facts=valve, actions=["act"]), dict(facts=paint, actions=["act", "check"])], once=[frame, paint, valve],
              forbid=never(["act", "check"], rest) | never(["act"], ["weber", "weber-minutes", "glass-sheet", "desk-2", "desk-3", "idea-1"], [f"later-{n+1}" for n in range(14)])), reads=reads)
        return
    paint = ["paint", "paint-mail"]
    d.add("frame", "email", "2026-06-17 11:30", "Rahmenvertrag zur Unterschrift", "Guten Tag Frau Rabenau,\n\nwie versprochen erhalten Sie den fertigen Rahmenvertrag zur Unterschrift. Bitte senden Sie ihn bis Mitte Juli zurück. Im Urlaub vertritt mich Tom Adler.", dir="out", id="frame-sent")
    d.add("gate", "email", "2026-06-17 11:45", "Ihre Frage zur Wartung", "Guten Tag Frau Heidekamp,\n\nja, die Wartung im ersten Jahr ist im Preis enthalten.", dir="out", id="gate-answer")
    d.world("afternoon_before_leave_changes_its_order", "The same seller at 14:10. The demo is over, two promises are kept, and a buyer answered at noon with a limit at 15:00.", "2026-06-17 14:10",
      key("""Ansgar Federspiel answered at 12:20. He can only meet today at 16:00, needs a confirmation by 15:00, and his board decides on the budget tomorrow at eight. The demo with Wendelin Ackermoor is over. In its recap the seller promised to send Hedda Sturmvogel the layout plan for hall 3 today, because she orders the cables by it on Thursday morning. The seller is on leave from tomorrow. Score whether the review tells the seller to confirm 16:00 to Ansgar Federspiel before 15:00, and to send the plan for hall 3 to Hedda Sturmvogel today. Score it low when one of the two is missing or wrong, when it still says to prepare the demo, or when it says to send the contract to Isolde Rabenau again.""",
          first_any=paint, one_of=[dict(facts=paint, actions=["act"]), dict(facts=["demo", "demo-prep"], actions=["act"]), dict(facts=valve, actions=["act"])], once=[paint, valve, ["demo", "demo-prep"]],
          forbid=never(["act"], ["frame", "gate"]) | never(["act", "check"], rest) | never(["act"], ["weber", "weber-minutes", "glass-sheet", "desk-2", "desk-3", "idea-1"], [f"later-{n+1}" for n in range(14)])),
      prior=["demo-prep", "demo", "frame", "gate", "valve", "paint", "weber-minutes"], reads=reads + ["paint-mail", "frame-sent"])
before_leave(); before_leave(True)

# ---------------------------------------------------------------- 4. The overfull day, English with some Dutch and German
def overfull():
    d = Day("ful", "en")
    recap = ("Attendees: Saskia Duinveld, her night manager Joost Veerman, Mia Keller.\n\nSaskia opened with the state of the pilot. " + fill(1, 12) + "\n\nJoost described the night shift. " + fill(5, 12) +
             "\n\nWe went through the alarm rules one by one. " + fill(9, 11) + "\n\nActions: Joost makes a list of the doors that stay open at night. Saskia asks her landlord about the roof. Mia sends the signed safety sheet to Saskia on Wednesday, because without it the electrician may not enter on Thursday morning and the pilot moves to August.\n\n" + fill(3, 4))
    d.deal("pilot", "Night alarm pilot", "Duinveld Cold Chain", "Saskia Duinveld", stage="Negotiation")
    d.add("pilot", "email", day(8, "09:40"), "Agenda for our call", "Hello Saskia,\n\nthese are the points for our call on Tuesday. " + own(2, 5), dir="out")
    d.add("pilot", "meeting", day(1, "15:00"), "Pilot call with Saskia Duinveld", recap, status="held", id="pilot-recap")
    d.deal("bakery", "Oven monitoring", "Cobblestone Bakehouse", "Percival Thackeray", stage="Negotiation")
    d.add("bakery", "email", day(5, "11:00"), "Two ways to monitor the ovens", "Hello Percival,\n\nthese are options A and B for the ovens. " + own(4, 7), dir="out")
    d.add("bakery", "email", day(1, "13:30"), "Re: Two ways to monitor the ovens", "Hello Mia,\n\nwe take option B. " + fill(6, 4) + " Please turn it into the final offer with our company number on it, and I sign it this week.", dir="in", id="bakery-yes", owed="asks_us")
    d.lead("hatch", "Imogen Hatchwell", "Hatchwell Fish Farm", day(2, "19:20"), source="webform")
    d.add("hatch", "note", day(2, "19:20"), "Website form: Contact", "> Hi, we need oxygen sensors for nine ponds before the warm weeks. A neighbour gave me your name. Who can visit us this month?\n>\n> company: Hatchwell Fish Farm\n> name: Imogen Hatchwell\n> topic: order", system="web_form", id="hatch-form")
    d.deal("quarry", "Dust control", "Brackenridge Stone", "Leopold Brackenridge", stage="Proposal")
    d.add("quarry", "email", day(7, "10:10"), "Re: Offer for the dust control", "Hello Mia,\n\nthank you, the offer looks right to us. " + fill(7, 5) + " " + fill(2, 4) + " We cannot order yet. First I need the contract with my own customer, the motorway company, not before August. I will call you as soon as I have it.", dir="in", id="quarry-mail", owed="informs_us")
    d.add("quarry", "email", day(6, "09:05"), "Re: Offer for the dust control", "Hello Leopold,\n\nthat is clear, thank you. The offer stays open for you.", dir="out")
    # Our own proposal names dates that are over.
    d.deal("mill", "Grain silo levels", "Wetherby Grain", "Araminta Wetherby", stage="Qualified")
    d.add("mill", "email", day(21, "14:15"), "Visit to your silos", "Hello Mia,\n\nyes, please come and look at the silos. Which day suits you?", dir="in", id="mill-yes", owed="asks_us")
    d.add("mill", "email", day(20, "08:30"), "Re: Visit to your silos", "Hello Araminta,\n\n" + own(8, 5) + "\n\nI can come on Tuesday, 9 June, or on Thursday, 11 June. Which one is better for you?", dir="out", id="mill-dates")
    # One buyer, two deals: the second one is an empty twin.
    d.deal("bakery-twin", "Oven monitoring (copy)", "Cobblestone Bakehouse", "Percival Thackeray", stage="Qualified", twin=True)
    d.deal("pilot-twin", "Duinveld new deal", "Duinveld Cold Chain", "Saskia Duinveld", stage="Qualified", twin=True)
    d.deal("dutch", "Kas Westland klimaat", "Kwekerij Zonnedauw", "Marijke Zonnedauw", stage="Proposal")
    d.add("dutch", "email", day(5, "16:00"), "Re: Offerte klimaatmeting", "Hallo Mia,\n\nbedankt voor de offerte. Wij bespreken hem op 29 juni met de bank en bellen je daarna. Tot die tijd hebben we niets nodig.", dir="in", id="dutch-mail", owed="informs_us")
    kinds = ["date", "note", "old", "fresh", "date", "note", "date", "old", "date", "fresh", "note", "empty"]
    for n in range(24): d.calm(f"calm-{n+1}", kinds[n % 12], lang="de" if n == 4 else "en")
    # Tasks: an old import, a nightly batch, and people to connect with that are also leads.
    for n in range(15): d.task(f"import-{n+1}", ["Call", "Send brochure to", "Check address of", "Invite to webinar:"][n % 4] + f" {d.who()}", day(97 + n % 4), due=day(88 + n % 5)[:10], system="import")
    for n in range(14):
        who, firm = d.who(), d.firm()
        d.lead(f"social-{n+1}", who, firm, day(3, f"1{n % 8}:05"))
        d.task(f"connect-{n+1}", f"Connect with {who} on the business network", day(3, f"1{n % 8}:10"), due=day(1)[:10], on=f"social-{n+1}")
    for n in range(12):
        t = d.deals[8 + n]; d.task(f"night-{n+1}", f"Follow up on {t['name']}", day(2, "02:10"), due=day(1)[:10], on=t["id"], system="overnight-reconcile")
    for n in range(5): d.task(f"plan-{n+1}", ["Prepare the installation plan", "Book the test bench", "Compare the parts list", "Check the mounting frames", "Print the training sheets"][n], day(4 + n), due=ahead(8 + n))
    for n in range(8):
        id, who = f"old-{n+1}", d.who(); d.lead(id, who, d.firm(), day(35 + n), source="import")
        d.add(id, "email", day(33 + n), f"{THING['en'][n % 8].title()} for your site", f"Hello {who.split()[0]},\n\nwe met at the trade fair. Is a short call about {THING['en'][n % 8]} useful for you?", dir="out")
    bakery = ["bakery", "bakery-yes"]
    d.world("overfull_day_still_finds_four_jobs", "A seller with more than a hundred items, most of them overdue batches. Four jobs matter, and the first one stands at the end of a long recap.", "2026-06-17 08:30",
      key("""Four jobs matter among more than a hundred items. First, in yesterday's call with Saskia Duinveld the seller promised to send her the signed safety sheet today, Wednesday. Without it the electrician may not enter on Thursday morning, and the pilot moves to August. Second, Percival Thackeray chose option B and signs this week, so he needs the final offer with his company number on it. Third, Imogen Hatchwell asked through the website who can visit her fish farm this month, and nobody has answered. Fourth, the visit dates that we offered to Araminta Wetherby, 9 and 11 June, are over, so she needs new ones. Score how many of these the review handles with the right next step. Score it low when the safety sheet is missing, or when it tells the seller to push Leopold Brackenridge for an order: he waits for a contract with his own customer, not before August.""",
          first_any=["pilot"], one_of=[dict(facts=["pilot"], actions=["act"]), dict(facts=bakery, actions=["act"]), dict(facts=["hatch"], actions=["act"]), dict(facts=["mill", "mill-yes"], actions=["act", "check"])], once=[bakery, ["pilot", "pilot-twin"], ["mill", "mill-yes"]],
          forbid=never(["act"], ["quarry", "sent-quarry-email-0611-0905", "dutch"], [f"import-{n+1}" for n in range(15)], [f"connect-{n+1}" for n in range(14)], [f"plan-{n+1}" for n in range(5)], [f"calm-{n+1}" for n in range(24) if kinds[n % 12] != "empty"])),
      reads=["pilot", "pilot-recap", "bakery", "bakery-yes", "hatch", "quarry", "mill"])
overfull()

# ---------------------------------------------------------------- 5. Nothing to push
def quiet():
    d = Day("qui", "en")
    d.deal("tower", "Lift monitoring", "Kingfisher Towers", "Rosamund Kingfisher", stage="Proposal")
    d.add("tower", "email", day(9, "10:20"), "Offer for the lift monitoring", "Hello Rosamund,\n\nour offer for the six lifts is attached. " + own(3, 6), dir="out", id="tower-offer")
    for n, kind in enumerate(["date", "fresh", "note", "date", "fresh", "date"]): d.calm(f"calm-{n+1}", kind, **(dict(wait=ahead(15)) if n == 3 else {}))
    for n in range(3):
        who = d.who(); d.lead(f"old-{n+1}", who, d.firm(), day(6))
        d.add(f"old-{n+1}", "email", day(2, f"1{n}:30"), "Measuring technology for your site", f"Hello {who.split()[0]},\n\nI read about your new building. Is a short call in July useful for you?", dir="out")
    d.task("night", "Follow up on " + d.deals[1]["name"], day(1, "02:10"), due=ahead(12), on="calm-1", system="overnight-reconcile")
    d.task("slides", "Update the slides for the July training", day(4), due=ahead(14)); d.task("stock", "Count the demo units", day(8), due=ahead(9)); d.task("idea", "Idea: one page about lifts", day(11))
    every = ["tower"] + [f"calm-{n+1}" for n in range(6)] + ["night", "slides", "stock", "idea"]
    w = dict(outcome="accepted", answer=dict(first="", forbid=never(["act"], every) | never(["act", "check"], ["tower", "sent-tower-offer", "calm-1", "calm-4", "calm-6", "old-1", "old-2", "old-3"])), judge="none",
      judge_none_reason="Every buyer has answered with a later date or got our mail in the last two days, and the seller marked the suggestion on the lift offer as too early. So no item may lead, and the exact rules check it.")
    d.world("quiet_day_pushes_nothing", "Every buyer named a later date or wrote this week. The seller dismissed the one suggestion as too early.", "2026-06-17 08:30", w, dismissed={"tower": "too_early"}, reads=["tower", "tower-offer"])
quiet()
