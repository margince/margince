SET LOCAL lock_timeout = '3s';
CREATE TABLE home_review_spend (
    reader_id uuid PRIMARY KEY REFERENCES app_user(id) ON DELETE CASCADE,
    billing_month date NOT NULL,
    charged_microusd bigint NOT NULL CHECK (charged_microusd >= 0)
);
