CREATE TABLE IF NOT EXISTS cli_auth_providers (
 tenant_id VARCHAR(96) NOT NULL, id VARCHAR(96) NOT NULL, data JSON NOT NULL,
 PRIMARY KEY(tenant_id,id)
) ENGINE=InnoDB;
CREATE TABLE IF NOT EXISTS cli_auth_connections (
 tenant_id VARCHAR(96) NOT NULL, id VARCHAR(96) NOT NULL, provider_id VARCHAR(96) NOT NULL,
 owner_hash BINARY(32) NOT NULL, user_id VARCHAR(512) NOT NULL, mode VARCHAR(16) NOT NULL,
 data JSON NOT NULL, cipher MEDIUMBLOB NOT NULL, version BIGINT NOT NULL,
 PRIMARY KEY(tenant_id,id), UNIQUE KEY cli_auth_owner(tenant_id,provider_id,owner_hash)
) ENGINE=InnoDB;
CREATE TABLE IF NOT EXISTS cli_auth_sessions (
 id VARCHAR(96) NOT NULL PRIMARY KEY, tenant_id VARCHAR(96) NOT NULL, connection_id VARCHAR(96) NOT NULL,
 token_hash BINARY(32) NOT NULL, state_hash BINARY(32) NOT NULL, private_data BLOB NOT NULL,
 expires_at DATETIME(6) NOT NULL, started BOOLEAN NOT NULL DEFAULT FALSE, consumed BOOLEAN NOT NULL DEFAULT FALSE,
 UNIQUE KEY cli_auth_state(state_hash), KEY cli_auth_expiry(expires_at)
) ENGINE=InnoDB;
