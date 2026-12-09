CREATE TABLE wallets (
  id         BIGSERIAL PRIMARY KEY,
  owner      VARCHAR NOT NULL REFERENCES users(username),
  currency   CHAR(3) NOT NULL,
  balance    BIGINT NOT NULL,
  version    BIGINT NOT NULL DEFAULT 0,
  status     VARCHAR NOT NULL DEFAULT 'active',
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  CONSTRAINT wallets_owner_currency_unique UNIQUE (owner, currency),
  CONSTRAINT wallets_balance_non_negative CHECK (balance >= 0),
  CONSTRAINT wallets_status_valid CHECK (status IN ('active', 'frozen'))
);

CREATE TABLE commands (
  transaction_id UUID PRIMARY KEY,
  type           VARCHAR NOT NULL,
  payload        JSONB NOT NULL,
  payload_hash   BYTEA NOT NULL,
  status         VARCHAR NOT NULL,
  reject_reason  VARCHAR,
  created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
  CONSTRAINT commands_type_valid CHECK (type IN ('balance_transfer', 'credit')),
  CONSTRAINT commands_status_valid CHECK (status IN ('received', 'applied', 'rejected'))
);

CREATE TABLE events (
  seq            BIGSERIAL PRIMARY KEY,
  transaction_id UUID NOT NULL REFERENCES commands(transaction_id),
  wallet_id      BIGINT NOT NULL REFERENCES wallets(id),
  type           VARCHAR NOT NULL,
  amount         BIGINT NOT NULL,
  balance_after  BIGINT NOT NULL,
  created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
  CONSTRAINT events_amount_positive CHECK (amount > 0),
  CONSTRAINT events_balance_after_non_negative CHECK (balance_after >= 0),
  CONSTRAINT events_type_valid CHECK (type IN ('debited', 'credited'))
);

CREATE INDEX ON events (wallet_id, seq);
CREATE INDEX ON events (transaction_id);

CREATE OR REPLACE FUNCTION forbid_mutation() RETURNS trigger AS $$
BEGIN
  RAISE EXCEPTION 'events are immutable';
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER events_immutable
  BEFORE UPDATE OR DELETE ON events
  FOR EACH ROW
  EXECUTE FUNCTION forbid_mutation();

DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'vaultline_app') THEN
    REVOKE UPDATE, DELETE ON events FROM vaultline_app;
  END IF;
END
$$;