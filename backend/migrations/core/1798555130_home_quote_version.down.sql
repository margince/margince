SET LOCAL lock_timeout = '3s';

DROP TRIGGER home_day_version_offer_line ON offer_line_item;
DROP FUNCTION home_day_version_offer_line();
DROP TRIGGER home_day_version_offer ON offer;
