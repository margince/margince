"""One industry supplies the vocabulary for each of five distinct accounts."""

INDUSTRIES = [
    (
        "forge",
        "Manufacturing|Fertigung|Sản xuất",
        "inspection line|Prüflinie|dây chuyền kiểm tra",
        "Safety lead|Sicherheitsleitung|Trưởng bộ phận an toàn",
        "trial plan|Testplan|kế hoạch thử nghiệm",
    ),
    (
        "systems",
        "IT services|IT-Dienste|Dịch vụ CNTT",
        "cloud migration|Cloud-Migration|dự án chuyển đổi đám mây",
        "Security architect|Sicherheitsarchitektur|Kiến trúc sư bảo mật",
        "security review|Sicherheitsprüfung|báo cáo bảo mật",
    ),
    (
        "cloud",
        "Software|Software|Phần mềm",
        "annual subscription|Jahresabo|gói thuê bao năm",
        "IT director|IT-Leitung|Giám đốc CNTT",
        "usage report|Nutzungsbericht|báo cáo sử dụng",
    ),
    (
        "talent",
        "Recruitment|Personalberatung|Tuyển dụng",
        "engineering search|Ingenieursuche|dự án tuyển kỹ sư",
        "Hiring manager|Personalleitung|Trưởng phòng Tuyển dụng",
        "role profile|Stellenprofil|mô tả công việc",
    ),
    (
        "capital",
        "Financial services|Finanzwesen|Tài chính",
        "credit platform|Kreditplattform|nền tảng tín dụng",
        "Privacy officer|Datenschutz|Cán bộ bảo vệ dữ liệu",
        "impact assessment|Folgenabschätzung|đánh giá tác động",
    ),
    (
        "supply",
        "Distribution|Großhandel|Phân phối",
        "parts order|Teilebestellung|đơn phụ tùng",
        "Buyer|Einkauf|Chuyên viên thu mua",
        "price list|Preisliste|bảng giá",
    ),
    (
        "advisory",
        "Consulting|Beratung|Tư vấn",
        "growth study|Marktstudie|nghiên cứu thị trường",
        "Partner|Partner|Giám đốc tư vấn",
        "engagement letter|Auftragsschreiben|thư giao việc",
    ),
    (
        "freight",
        "Logistics|Logistik|Hậu cần",
        "freight tender|Transportausschreibung|gói thầu vận tải",
        "Tender lead|Vergabeleitung|Trưởng ban đấu thầu",
        "route plan|Routenplan|kế hoạch tuyến đường",
    ),
]

STORIES = [
    (
        "inquiry",
        "First inquiry|Erste Anfrage|Yêu cầu đầu tiên",
        "Please quote {product} by {due}. Can you include support?|Bitte um ein Angebot bis {due} für {product}. Ist Support enthalten?|Nhờ gửi báo giá {product} trước ngày {due}. Giá đã gồm hỗ trợ chưa?",
        "Open the request and check who owes a reply.|Anfrage öffnen und Zuständigkeit prüfen.|Mở yêu cầu và kiểm tra ai cần trả lời.",
        "One buyer request. No second lead on retry.|Eine Anfrage. Kein zweiter Lead beim erneuten Import.|Một yêu cầu. Nhập lại không tạo thêm lead.",
    ),
    (
        "quiet",
        "Quiet proposal|Angebot ohne Antwort|Đề xuất chưa có phản hồi",
        "Here is our proposal for {product}. Can we review the scope?|Hier ist unser Angebot für {product}. Können wir den Umfang besprechen?|Mình gửi đề xuất cho {product}. Hai bên cùng xem lại phạm vi được không?",
        "Add the card, log the meeting and review the draft.|Karte erfassen, Gespräch protokollieren und Entwurf prüfen.|Thêm danh thiếp, ghi lại cuộc họp và xem lại thư nháp.",
        "Contact resumes. Negotiation still needs approval.|Wieder in Kontakt. Verhandlung braucht noch Freigabe.|Đã liên hệ lại. Chuyển sang đàm phán vẫn cần duyệt.",
    ),
    (
        "advance",
        "Buyer approval|Kundenfreigabe|Khách phê duyệt",
        "I lead purchasing and approve the pilot for {product}.|Ich leite den Einkauf und genehmige das Pilotprojekt für {product}.|Tôi phụ trách thu mua và đồng ý cho thử nghiệm {product}.",
        "Compare the buyer’s words with every exit criterion.|Aussage mit allen Austrittskriterien vergleichen.|Đối chiếu lời khách với từng điều kiện chuyển giai đoạn.",
        "Only supported open stages qualify. No win.|Nur belegte offene Phasen. Kein Abschluss.|Chỉ chuyển giai đoạn khi đủ bằng chứng. Chưa chốt.",
    ),
    (
        "expand",
        "Expansion|Erweiterung|Mở rộng",
        "Can we add a second site for {product} by {due}?|Können wir bis {due} einen zweiten Standort für {product} ergänzen?|Bên mình triển khai {product} thêm ở cơ sở thứ hai trước ngày {due} được không?",
        "Compare the new request with the existing order.|Anfrage und bestehenden Auftrag vergleichen.|So sánh yêu cầu mới với đơn hàng hiện có.",
        "Original purchase stays intact.|Der ursprüngliche Auftrag bleibt erhalten.|Đơn hàng ban đầu giữ nguyên.",
    ),
    (
        "wait",
        "Requested pause|Gewünschte Pause|Đề nghị chờ",
        "Please wait until {wait} before contacting us about {product}.|Bitte melden Sie sich erst am {wait} wieder zu {product}.|Nhờ anh chị đợi đến ngày {wait} rồi hãy liên hệ lại về {product}.",
        "Review the next action and the date.|Nächsten Schritt und Termin prüfen.|Xem lại việc tiếp theo và ngày hẹn.",
        "No early chase or automatic loss.|Kein vorzeitiges Nachfassen oder Schließen.|Không nhắc sớm, không tự ghi thất bại.",
    ),
]

INBOX = [
    "Does the €40,000 include fitting both lines? Please confirm today.|Sind im Preis von 40.000 € beide Montagen enthalten? Bitte heute bestätigen.|1.000.000.000 đồng đã gồm lắp đặt cả hai dây chuyền chưa? Nhờ xác nhận trong hôm nay.",
    "Your replacement part has shipped.|Ihr Ersatzteil ist unterwegs.|Phụ tùng thay thế đã được gửi đi.",
    "Our monthly equipment bulletin.|Unser monatlicher Maschinenbericht.|Bản tin thiết bị hằng tháng.",
    "Automatic reply: I am away until {wait}.|Automatische Antwort: Ich bin bis {wait} abwesend.|Trả lời tự động: Tôi vắng mặt đến ngày {wait}.",
    "Undeliverable: mailbox unavailable.|Unzustellbar: Postfach nicht verfügbar.|Không gửi được: hộp thư không khả dụng.",
    "Updated invitation: trial moved to {due}.|Aktualisierte Einladung: Test verschoben auf {due}.|Lời mời cập nhật: buổi thử nghiệm chuyển sang ngày {due}.",
    STORIES[4][2],
    "I will send the drawing on {next_day}.|Ich sende die Zeichnung am {next_day}.|Mình sẽ gửi bản vẽ vào ngày {next_day}.",
]
