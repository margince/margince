SET LOCAL lock_timeout = '3s';

DROP TRIGGER forget_advice_sources ON audit_log;
DROP FUNCTION forget_advice_sources();
DROP TRIGGER forget_advice_on_revocation ON passport;
DROP FUNCTION forget_advice_on_revocation();
DROP SEQUENCE home_advice_generation;
