"""Buyer requests and their replies. An unanswered message stays unanswered."""

from datetime import date

from localize import text_date

# The same requests drive the dated tasks and the upcoming meetings.
REQUESTS = {
    8: "We need accounts for our team and external auditors. Do readers need paid seats too?|Wir brauchen Zugänge für unser Team und externe Prüfer. Kosten reine Lesezugänge auch etwas?|Nhóm mình và bên kiểm toán đều cần tài khoản. Tài khoản chỉ xem có mất phí không?",
    9: "Can we talk this week? We need a site engineer and a team lead. I can do afternoons.|Können wir diese Woche telefonieren? Wir suchen eine Bauleitung und eine Teamleitung. Nachmittags passt es mir.|Tuần này mình gọi vào một buổi chiều được không? Bên mình đang cần một kỹ sư công trường và một trưởng nhóm.",
    10: "Our security team won't release client files for a trial. Is there another way to test the checks?|Unsere IT gibt keine Kundendaten für den Test frei. Wie können wir die Prüfung trotzdem ausprobieren?|Bộ phận bảo mật không cho đưa hồ sơ khách hàng ra để chạy thử. Có cách nào khác để thử quy trình thẩm định không?",
    26: "Finance will discuss the pilot on {date}. Can you check back with me afterwards?|Am {date} bespricht die Finanzabteilung den Pilotversuch. Melden Sie sich danach noch einmal bei mir?|Ngày {date} phòng tài chính sẽ bàn về đợt thử nghiệm. Sau hôm đó anh chị liên hệ lại giúp mình nhé.",
    71: "Would a technical workshop help your team compare the two rollout options?|Würde ein technischer Workshop Ihrem Team helfen, die beiden Varianten für den Start zu vergleichen?|Một buổi trao đổi kỹ thuật có giúp việc so sánh hai phương án triển khai dễ hơn không?",
    131: "We help parts suppliers sort returns by warehouse. Who handles that at Bellure?|Wir helfen Ersatzteilhändlern, Retouren nach Lager zu sortieren. Wer kümmert sich bei Bellure darum?|Bên mình giúp các nhà cung cấp phụ tùng phân loại hàng trả về theo từng kho. Ở Đồi Mơ Mới ai phụ trách việc này?",
}

BRIEFINGS = [
    (
        "First site|Erster Standort|Cơ sở đầu tiên",
        "Can you call me about the first migration? We still need to agree who signs it off.|Rufen Sie mich bitte wegen der ersten Migration an. Wer sie abnimmt, ist noch offen.|Anh chị gọi giúp mình về đợt chuyển đổi đầu tiên nhé. Hai bên còn phải thống nhất ai ký nghiệm thu.",
    ),
    (
        "25 seats|25 Lizenzen|25 tài khoản",
        "Please send the annual quote for 25 seats before our call on {date}. Is €9,500 still correct?|Bitte schicken Sie mir vor unserem Gespräch am {date} das Jahresangebot für 25 Lizenzen. Bleibt es bei 9.500 €?|Nhờ gửi báo giá một năm cho 25 tài khoản trước cuộc gọi ngày {date}. Tổng phí vẫn là 237.500.000 đồng đúng không?",
    ),
    (
        "First interviews|Erstgespräche|Phỏng vấn vòng đầu",
        "Please send two engineering profiles with their earliest start dates. Can we agree interview slots on {date}?|Bitte schicken Sie mir zwei Ingenieurprofile mit dem frühesten Eintrittstermin. Können wir am {date} die Gesprächstermine festlegen?|Nhờ gửi hai hồ sơ kỹ sư kèm ngày sớm nhất có thể đi làm. Ngày {date} mình chốt lịch phỏng vấn được không?",
    ),
    (
        "Pilot scope|Umfang des Piloten|Phạm vi thử nghiệm",
        "Will 100 credit checks cover the first week? Please list exclusions before we meet on {date}.|Reichen 100 Bonitätsprüfungen für die erste Woche? Bitte schicken Sie mir vor dem Termin am {date} auch die Ausschlüsse.|100 lượt thẩm định có đủ cho tuần đầu không? Nhờ liệt kê luôn các trường hợp loại trừ trước cuộc họp ngày {date}.",
    ),
    (
        "Split delivery|Teillieferung|Giao hàng hai đợt",
        "Can you price one shipment and two separate deliveries for the 80 kits? Show freight separately before the order review on {date}.|Was kosten eine Gesamtlieferung und zwei Teillieferungen für die 80 Sets? Bitte die Fracht vor unserer Besprechung am {date} separat ausweisen.|Nhờ báo giá giao 80 bộ một lần và chia hai đợt, tách riêng phí vận chuyển, trước buổi duyệt đơn ngày {date}.",
    ),
]

QUESTIONS = [
    (
        "Can we test {qty} parts on the inspection line?|Können wir {qty} Teile auf der Prüflinie testen?|Bên mình chạy thử {qty} chi tiết trên dây chuyền được không?",
        "Yes. Please label the samples by batch so the results can be compared.|Ja. Bitte die Muster nach Charge kennzeichnen, damit wir die Ergebnisse vergleichen können.|Được. Nhờ đánh dấu mẫu theo từng lô để tiện đối chiếu kết quả.",
    ),
    (
        "How long will the migration of {qty} servers take?|Wie lange dauert der Umzug von {qty} Servern?|Chuyển {qty} máy chủ thì mất bao lâu?",
        "Allow two weekends. We can test the rollback in the first window.|Planen Sie zwei Wochenenden ein. Im ersten Zeitfenster testen wir die Rückkehr zum alten System.|Dự kiến làm trong hai dịp cuối tuần. Đợt đầu sẽ chạy thử phương án quay về hệ thống cũ.",
    ),
    (
        "Can we add {qty} seats during the year?|Können wir im laufenden Jahr {qty} Lizenzen ergänzen?|Giữa năm bên mình thêm {qty} tài khoản được không?",
        "Yes. We charge only for the months left on your contract.|Ja, wir berechnen nur die verbleibenden Vertragsmonate.|Được. Phí chỉ tính cho những tháng còn lại của hợp đồng.",
    ),
    (
        "Can your team screen {qty} applicants before the interviews?|Können Sie vor den Gesprächen {qty} Bewerbungen prüfen?|Anh chị sàng lọc giúp {qty} hồ sơ ứng viên trước buổi phỏng vấn được không?",
        "Yes. The shortlist will include availability and language skills.|Ja, in der Vorauswahl stehen auch Verfügbarkeit und Sprachkenntnisse.|Được. Danh sách chọn lọc sẽ ghi rõ ngày ứng viên đi làm được và trình độ ngoại ngữ.",
    ),
    (
        "Can we run {qty} checks without using customer names?|Können wir {qty} Prüfungen ohne Kundennamen durchführen?|Mình chạy thử {qty} hồ sơ thẩm định mà không cần tên khách hàng được không?",
        "Yes. Use the anonymous test file in the pilot environment.|Ja. Nutzen Sie dafür die anonymisierte Testdatei in der Pilotumgebung.|Được. Cứ dùng tệp đã ẩn danh trong môi trường thử nghiệm.",
    ),
    (
        "Is there a price break at {qty} sets?|Gilt ab {qty} Sets ein Mengenrabatt?|Đặt {qty} bộ thì có được giảm giá không?",
        "Yes, if you order together. We can still split the shipments.|Ja, bei gemeinsamer Bestellung. Teillieferungen bleiben möglich.|Có, nếu đặt chung một đơn. Hàng vẫn giao thành nhiều đợt được.",
    ),
    (
        "Can you compare {qty} distributors in the study?|Können Sie in der Studie {qty} Vertriebspartner vergleichen?|Báo cáo nghiên cứu có so sánh được {qty} nhà phân phối không?",
        "Yes. We will compare territory, margins and service coverage.|Ja. Wir vergleichen Gebiete, Margen und Serviceabdeckung.|Được. Báo cáo sẽ đối chiếu địa bàn, biên lợi nhuận và phạm vi dịch vụ.",
    ),
    (
        "Can we track temperatures on {qty} routes?|Können wir die Temperatur auf {qty} Routen verfolgen?|Có theo dõi được nhiệt độ trên {qty} tuyến không?",
        "Yes. Each truck exports its own temperature log.|Ja. Jeder Lkw liefert ein eigenes Temperaturprotokoll.|Được. Mỗi xe xuất một nhật ký nhiệt độ riêng.",
    ),
]


# Vietnamese has more ways to ask and answer, so the same few lines do not repeat across companies.
SECTOR_VARIANTS = [
    [
        ("Gửi trước {qty} mẫu thì bên anh chị kiểm tra được không?", "Được. Mẫu gửi trong tuần sẽ có kết quả vào tuần sau."),
        ("Dây chuyền này kiểm được {qty} chi tiết mỗi giờ không?", "Được, nếu các chi tiết cùng kích cỡ. Nhờ gửi bản vẽ để xác nhận."),
        ("Bên mình muốn xem thử kết quả với {qty} chi tiết trước khi đặt.", "Được. Báo cáo đo sẽ ghi riêng từng chi tiết."),
    ],
    [
        ("Với {qty} máy chủ thì hệ thống phải ngừng bao lâu?", "Mỗi đợt ngừng không quá một buổi tối, làm vào cuối tuần."),
        ("Bên mình chuyển trước {qty} máy chủ được không?", "Được. Nên chọn những máy ít người dùng để làm đợt đầu."),
        ("Chuyển xong {qty} máy chủ thì ai trực trong tuần đầu?", "Trong tuần đầu có hai kỹ sư trực, cả ban đêm."),
    ],
    [
        ("Thêm {qty} người dùng thì phí tính thế nào?", "Phí tính theo số tháng còn lại, ghi thành một dòng riêng."),
        ("Bên mình cần {qty} tài khoản cho chi nhánh mới, bao lâu thì dùng được?", "Tài khoản dùng được ngay trong ngày nhận đơn."),
        ("Giảm bớt {qty} tài khoản khi gia hạn có được không?", "Được. Số tài khoản mới áp dụng từ ngày gia hạn."),
    ],
    [
        ("Đợt này cần lọc {qty} hồ sơ, mất khoảng bao lâu?", "Khoảng một tuần là có danh sách chọn lọc."),
        ("Trong {qty} hồ sơ này có ai đi làm ngay được không?", "Có. Danh sách sẽ đánh dấu những người đi làm được ngay."),
        ("Xem giúp {qty} hồ sơ trước, sau đó mới hẹn phỏng vấn nhé.", "Vâng. Xem xong sẽ gửi nhận xét cho từng hồ sơ."),
    ],
    [
        ("Gói thử có đủ cho {qty} hồ sơ thẩm định không?", "Đủ. Số hồ sơ vượt gói sẽ được báo trước."),
        ("Chạy {qty} hồ sơ thì bao lâu có kết quả?", "Phần lớn có kết quả trong ngày."),
        ("Bên mình có {qty} hồ sơ cũ, dùng để đối chiếu được không?", "Được, sau khi đã xóa tên và số giấy tờ của khách."),
    ],
    [
        ("Mua {qty} bộ thì giá mỗi bộ còn bao nhiêu?", "Giá theo số lượng được ghi sẵn trong báo giá."),
        ("Còn sẵn {qty} bộ trong kho không?", "Còn một phần, số còn lại giao sau hai tuần."),
        ("{qty} bộ giao đến kho trong tuần này được không?", "Được, nếu đơn được xác nhận trước thứ Tư."),
    ],
    [
        ("Khảo sát {qty} đại lý thì cần bao lâu?", "Khoảng ba tuần, gồm cả phần phỏng vấn trực tiếp."),
        ("Thêm {qty} nhà phân phối vào danh sách khảo sát được không?", "Được. Phạm vi và phí sẽ được cập nhật trong thư giao việc."),
        ("Báo cáo về {qty} đối thủ có kèm giá bán không?", "Có, với những nơi công bố giá."),
    ],
    [
        ("Gắn cảm biến cho {qty} xe thì mất mấy ngày?", "Mỗi ngày gắn được vài xe, xe không phải nghỉ chạy."),
        ("{qty} chuyến mỗi tuần thì có đủ xe lạnh không?", "Đủ. Lịch xe được chốt từ thứ Sáu tuần trước."),
        ("Nhiệt độ của {qty} chuyến hàng xem lại ở đâu?", "Mỗi chuyến có một tệp nhật ký gửi kèm biên bản giao."),
    ],
]

EXCHANGE_VARIANTS = [
    [
        ("Hàng giao tới cả kho chính và chi nhánh được chứ?", "Được. Mỗi nơi sẽ có một biên bản giao riêng."),
        ("Đợt này chia hàng cho hai cơ sở giúp bên mình được không?", "Được. Nhờ báo số lượng cho từng cơ sở."),
        ("Cơ sở thứ hai nhận hàng sau một tuần được không?", "Được, lịch giao sẽ ghi hai ngày khác nhau."),
    ],
    [
        ("Kỹ sư qua lắp đặt thì cần đăng ký trước những gì?", "Cần họ tên và số căn cước của hai kỹ sư."),
        ("Muốn vào xưởng thì phải đăng ký trước mấy ngày?", "Bên em xin gửi danh sách người vào trước hai ngày."),
        ("Bảo vệ tòa nhà yêu cầu danh sách người và biển số xe.", "Em gửi danh sách và biển số xe trong hôm nay."),
        ("Cuối tuần có vào được phòng máy không?", "Được, nếu đăng ký từ thứ Năm."),
        ("Khách đến làm việc phải đeo thẻ và đi cùng nhân viên.", "Bên em sẽ đến sớm mười lăm phút để làm thẻ."),
        ("Khu sản xuất bắt buộc có đồ bảo hộ, anh chị chuẩn bị giúp.", "Hai kỹ sư bên em sẽ mang đủ mũ và giày bảo hộ."),
        ("Ai sẽ là người vào lắp đặt đợt này?", "Một kỹ sư chính và một kỹ sư hỗ trợ, em gửi tên sau."),
    ],
    [
        ("Phí hỗ trợ hằng năm nằm ở đâu trong báo giá?", "Có một dòng riêng, tính theo năm."),
        ("Nếu không mua gói hỗ trợ thì giá còn bao nhiêu?", "Bỏ dòng hỗ trợ ra, các dòng còn lại giữ nguyên."),
        ("Hỗ trợ ngoài giờ có tính thêm tiền không?", "Có. Mức phí ngoài giờ được ghi thành mục riêng."),
    ],
    [
        ("Cho một phòng ban dùng trước rồi mở rộng sau được không?", "Được. Các phòng ban khác thêm vào lúc nào cũng được."),
        ("Tháng đầu chỉ vài người dùng thử thì có được không?", "Được, sau tháng đầu mới tính đủ số người."),
        ("Bắt đầu ở một chi nhánh trước thì thủ tục thế nào?", "Chỉ cần một đơn đặt cho chi nhánh đó."),
    ],
]


def exchange(locale, tr, question, answer, variants, k):
    options = [(tr(question), tr(answer))]
    if locale == "vi":
        options += variants
    return options[k % len(options)]


def lead_mail(data, tr, at):
    for n, lead in enumerate(data["leads"]):
        group, i = lead["group"], lead["account"]
        if group == "dormant" or n < 8:
            continue
        account = data["accounts"][i]
        pair = exchange(
            data["locale"], tr, *QUESTIONS[account["sector"]], SECTOR_VARIANTS[account["sector"]], n
        )
        question, answer = [line.format(qty=5 + n % 42) for line in pair]
        if n in REQUESTS:
            question = tr(REQUESTS[n]).format(date=text_date(at(-3), data["locale"]))
        age = 1 if group == "new" else 4 + n % 9
        if group == "converted":
            age = max(
                age,
                14
                + (
                    date.fromisoformat(data["day"]) - date.fromisoformat(data["deals"][n - 218]["close"])
                ).days,
            )
        if group == "disqualified":
            age += 35
        if group == "outbound":
            if n not in REQUESTS:
                question = tr(
                    "Who at {brand} evaluates suppliers for this project?|Wer bei {brand} entscheidet über die Anbieter für dieses Projekt?|Ai ở {brand} đang phụ trách việc chọn nhà cung cấp cho dự án này?"
                ).format(brand=account["display_name"])
            lines = [(True, question)]
        elif group == "waiting":
            lines = [
                (False, question),
                (
                    True,
                    answer
                    + " "
                    + tr(
                        "Would a call help?|Sollen wir dazu telefonieren?|Có cần trao đổi thêm qua điện thoại không?"
                    ),
                ),
            ]
            if n == 71:
                lines = [(True, question)]
        elif group == "disqualified":
            lines = [
                (True, tr("Is this project still open?|Ist das Projekt noch offen?|Dự án này còn triển khai không?")),
                (
                    False,
                    tr(
                        "We already signed with another provider.|Wir haben schon bei einem anderen Anbieter unterschrieben.|Bên mình đã ký với nhà cung cấp khác rồi."
                    ),
                ),
            ]
        elif group == "new":
            lines = [(False, question)]
        elif n == 26:
            lines = [
                (
                    True,
                    tr(
                        "Has finance reviewed the pilot costs?|Hat die Finanzabteilung die Kosten für den Piloten geprüft?|Phòng tài chính đã xem chi phí thử nghiệm chưa?"
                    ),
                ),
                (False, question),
            ]
        else:
            lines = [
                (False, question),
                (True, answer),
                (
                    False,
                    tr(
                        "That works. Please send a proposal for {city}.|Das passt. Bitte schicken Sie uns ein Angebot für {city}.|Phương án này phù hợp. Nhờ gửi báo giá cho cơ sở ở {city}."
                    ).format(city=account["address"]["city"]),
                ),
            ]
        yield n, age, lines
