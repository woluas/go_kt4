CREATE ROLE orders_app LOGIN PASSWORD 'kt4_app_local';
REVOKE ALL ON DATABASE orders FROM PUBLIC;
GRANT CONNECT ON DATABASE orders TO orders_app;
REVOKE CREATE ON SCHEMA public FROM PUBLIC;
GRANT USAGE ON SCHEMA public TO orders_app;

CREATE TABLE orders (
    order_uid text PRIMARY KEY,
    payload jsonb NOT NULL CHECK (
        jsonb_typeof(payload) = 'object'
        AND payload ? 'order_uid'
        AND payload->>'order_uid' IS NOT NULL
        AND payload->>'order_uid' = order_uid
    ),
    received_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE rejected_messages (
    subject text NOT NULL,
    sequence numeric(20, 0) NOT NULL,
    payload_hash bytea NOT NULL,
    payload bytea NOT NULL,
    reason text NOT NULL,
    received_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (subject, sequence, payload_hash)
);

GRANT SELECT, INSERT ON orders TO orders_app;
GRANT INSERT ON rejected_messages TO orders_app;
