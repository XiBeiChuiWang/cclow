CREATE TABLE IF NOT EXISTS project_users (
  tenant_id VARCHAR(64) NOT NULL,
  id VARCHAR(64) NOT NULL,
  display_name VARCHAR(255) NOT NULL,
  enabled BOOLEAN NOT NULL,
  created_at DATETIME(6) NOT NULL,
  last_seen_at DATETIME(6) NOT NULL,
  PRIMARY KEY (tenant_id, id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

CREATE TABLE IF NOT EXISTS project_user_identities (
  tenant_id VARCHAR(64) NOT NULL,
  source VARCHAR(32) NOT NULL,
  issuer VARCHAR(255) NOT NULL,
  subject VARCHAR(255) NOT NULL,
  application VARCHAR(255) NOT NULL,
  user_id VARCHAR(64) NOT NULL,
  PRIMARY KEY (tenant_id, source, issuer, subject),
  KEY project_user_identity_owner (tenant_id, user_id),
  FOREIGN KEY (tenant_id, user_id) REFERENCES project_users (tenant_id, id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;
