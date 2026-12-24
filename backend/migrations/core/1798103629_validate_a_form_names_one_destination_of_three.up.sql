SET LOCAL lock_timeout = '3s';

ALTER TABLE web_form VALIDATE CONSTRAINT web_form_one_destination_of_three;
-- The new check covers the two destinations the old one held apart.
ALTER TABLE web_form DROP CONSTRAINT web_form_one_destination;
