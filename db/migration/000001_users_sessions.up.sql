CREATE TABLE users (
  username            VARCHAR PRIMARY KEY,
  hashed_password     VARCHAR NOT NULL,
  full_name           VARCHAR NOT NULL,
  email               VARCHAR UNIQUE NOT NULL,
  role                VARCHAR NOT NULL DEFAULT 'depositor',
  password_changed_at TIMESTAMPTZ NOT NULL DEFAULT '0001-01-01 00:00:00Z',
  created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
  CONSTRAINT users_role_valid CHECK (role IN ('depositor', 'banker'))
);

CREATE TABLE sessions (
  id            UUID PRIMARY KEY,
  username      VARCHAR NOT NULL REFERENCES users(username),
  refresh_token VARCHAR NOT NULL,
  user_agent    VARCHAR NOT NULL,
  client_ip     VARCHAR NOT NULL,
  is_blocked    BOOLEAN NOT NULL DEFAULT FALSE,
  expires_at    TIMESTAMPTZ NOT NULL,
  created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX ON sessions (username);