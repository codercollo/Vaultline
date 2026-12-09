CREATE TABLE snapshots (
  id         BIGSERIAL PRIMARY KEY,
  as_of_seq  BIGINT NOT NULL UNIQUE,
  as_of_time TIMESTAMPTZ NOT NULL,
  location   VARCHAR NOT NULL,
  checksum   BYTEA NOT NULL
);

CREATE INDEX ON snapshots (as_of_time);