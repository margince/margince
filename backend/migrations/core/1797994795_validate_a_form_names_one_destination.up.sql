SET LOCAL lock_timeout = '3s';

ALTER TABLE web_form VALIDATE CONSTRAINT web_form_one_destination;
