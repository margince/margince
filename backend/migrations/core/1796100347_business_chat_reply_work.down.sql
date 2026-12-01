SET LOCAL lock_timeout = '3s';

DROP TRIGGER home_read_fence_business_connection ON channel_connection;
ALTER TABLE activity DROP COLUMN business_chat_customer_keys, DROP COLUMN business_chat_link_id;
