"""How one edition writes money and dates. API fields keep minor units and ISO days."""

from datetime import date

CURRENCY = {"en": "EUR", "de": "EUR", "vi": "VND"}
# ISO 4217 minor-unit digits, and what one euro of the shared figures is worth.
DIGITS = {"EUR": 2, "VND": 0}
PER_EURO = {"EUR": 1, "VND": 25_000}


def local_amount(euros, locale):
    return euros * PER_EURO[CURRENCY[locale]]


def minor_units(amount, currency):
    return amount * 10 ** DIGITS[currency]


def major_units(minor, currency):
    return minor // 10 ** DIGITS[currency]


def text_amount(amount, locale):
    """The figure as a sentence writes it. English and German mails keep plain digits."""
    return f"{amount:,}".replace(",", ".") if locale == "vi" else str(amount)


def label_amount(minor, currency, locale):
    """The figure as a heading writes it, with its currency."""
    amount = major_units(minor, currency)
    return f"{text_amount(amount, locale)} đồng" if locale == "vi" else f"€{amount:,}"


def text_date(day, locale):
    return date.fromisoformat(day).strftime("%d/%m/%Y") if locale == "vi" else day
