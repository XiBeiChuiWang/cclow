CREATE TABLE IF NOT EXISTS resources (
  tenant_id VARCHAR(64) NOT NULL,
  kind VARCHAR(40) NOT NULL,
  id VARCHAR(64) NOT NULL,
  version BIGINT UNSIGNED NOT NULL,
  PRIMARY KEY (tenant_id, kind, id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

CREATE TABLE IF NOT EXISTS resource_revisions (
  tenant_id VARCHAR(64) NOT NULL,
  kind VARCHAR(40) NOT NULL,
  id VARCHAR(64) NOT NULL,
  version BIGINT UNSIGNED NOT NULL,
  name VARCHAR(255) NOT NULL,
  enabled BOOLEAN NOT NULL,
  data JSON NOT NULL,
  created_at DATETIME(6) NOT NULL,
  PRIMARY KEY (tenant_id, kind, id, version),
  FOREIGN KEY (tenant_id, kind, id) REFERENCES resources (tenant_id, kind, id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

CREATE TABLE IF NOT EXISTS app_credentials (
  tenant_id VARCHAR(64) NOT NULL,
  id VARCHAR(64) NOT NULL,
  application_id VARCHAR(80) NOT NULL,
  token_digest BINARY(32) NOT NULL,
  created_at DATETIME(6) NOT NULL,
  revoked_at DATETIME(6) NULL,
  PRIMARY KEY (tenant_id, id),
  UNIQUE KEY (token_digest)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

CREATE TABLE IF NOT EXISTS audit_log (
  seq BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  tenant_id VARCHAR(64) NOT NULL,
  actor VARCHAR(192) NOT NULL,
  action VARCHAR(128) NOT NULL,
  target VARCHAR(255) NOT NULL,
  created_at DATETIME(6) NOT NULL,
  KEY (tenant_id, seq)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

CREATE TABLE IF NOT EXISTS conversations (
  tenant_id VARCHAR(64) NOT NULL,
  id VARCHAR(64) NOT NULL,
  application_id VARCHAR(80) NOT NULL,
  subject_key VARBINARY(192) NOT NULL,
  agent_id VARCHAR(64) NOT NULL,
  external_context_key VARBINARY(256) NULL,
  created_at DATETIME(6) NOT NULL,
  last_run_seq BIGINT UNSIGNED NOT NULL DEFAULT 0,
  last_message_seq BIGINT UNSIGNED NOT NULL DEFAULT 0,
  last_event_seq BIGINT UNSIGNED NOT NULL DEFAULT 0,
  head_run_id VARCHAR(64) NULL,
  queue_depth BIGINT UNSIGNED NOT NULL DEFAULT 0,
  lease_owner VARCHAR(128) NULL,
  lease_epoch BIGINT UNSIGNED NOT NULL DEFAULT 0,
  lease_expires_at DATETIME(6) NULL,
  PRIMARY KEY (tenant_id, id),
  UNIQUE KEY (tenant_id, application_id, subject_key, external_context_key),
  KEY (lease_expires_at, tenant_id, id),
  KEY (tenant_id, created_at, id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

CREATE TABLE IF NOT EXISTS runs (
  tenant_id VARCHAR(64) NOT NULL,
  id VARCHAR(64) NOT NULL,
  conversation_id VARCHAR(64) NOT NULL,
  application_id VARCHAR(80) NOT NULL,
  agent_id VARCHAR(64) NOT NULL,
  initiated_user VARBINARY(192) NOT NULL,
  kind VARCHAR(24) NOT NULL,
  status VARCHAR(24) NOT NULL,
  version BIGINT UNSIGNED NOT NULL,
  queue_seq BIGINT UNSIGNED NOT NULL,
  cancel_requested_at DATETIME(6) NULL,
  created_at DATETIME(6) NOT NULL,
  payload JSON NOT NULL,
  PRIMARY KEY (tenant_id, id),
  UNIQUE KEY (tenant_id, conversation_id, queue_seq),
  KEY (status, created_at, tenant_id, conversation_id, queue_seq),
  KEY (tenant_id, created_at, id),
  FOREIGN KEY (tenant_id, conversation_id) REFERENCES conversations (tenant_id, id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

CREATE TABLE IF NOT EXISTS messages (
  tenant_id VARCHAR(64) NOT NULL,
  conversation_id VARCHAR(64) NOT NULL,
  run_id VARCHAR(64) NOT NULL,
  id VARCHAR(64) NOT NULL,
  seq BIGINT UNSIGNED NOT NULL,
  role VARCHAR(24) NOT NULL,
  content_text MEDIUMTEXT NOT NULL,
  properties JSON NOT NULL,
  created_at DATETIME(6) NOT NULL,
  PRIMARY KEY (tenant_id, conversation_id, seq),
  UNIQUE KEY (tenant_id, id),
  FOREIGN KEY (tenant_id, conversation_id) REFERENCES conversations (tenant_id, id),
  FOREIGN KEY (tenant_id, run_id) REFERENCES runs (tenant_id, id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

CREATE TABLE IF NOT EXISTS conversation_events (
  tenant_id VARCHAR(64) NOT NULL,
  conversation_id VARCHAR(64) NOT NULL,
  seq BIGINT UNSIGNED NOT NULL,
  run_id VARCHAR(64) NOT NULL,
  type VARCHAR(64) NOT NULL,
  payload JSON NOT NULL,
  created_at DATETIME(6) NOT NULL,
  PRIMARY KEY (tenant_id, conversation_id, seq),
  FOREIGN KEY (tenant_id, conversation_id) REFERENCES conversations (tenant_id, id),
  FOREIGN KEY (tenant_id, run_id) REFERENCES runs (tenant_id, id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

CREATE TABLE IF NOT EXISTS idempotency_keys (
  tenant_id VARCHAR(64) NOT NULL,
  application_id VARCHAR(80) NOT NULL,
  subject_key VARBINARY(192) NOT NULL,
  operation VARCHAR(24) NOT NULL,
  target_key VARCHAR(64) NOT NULL,
  idempotency_key VARBINARY(128) NOT NULL,
  request_digest BINARY(32) NOT NULL,
  resource_id VARCHAR(64) NULL,
  created BOOLEAN NOT NULL DEFAULT FALSE,
  created_at DATETIME(6) NOT NULL,
  PRIMARY KEY (tenant_id, application_id, subject_key, operation, target_key, idempotency_key)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

CREATE TABLE IF NOT EXISTS summaries (
  tenant_id VARCHAR(64) NOT NULL,
  conversation_id VARCHAR(64) NOT NULL,
  through_seq BIGINT UNSIGNED NOT NULL,
  run_id VARCHAR(64) NOT NULL,
  content_text MEDIUMTEXT NOT NULL,
  created_at DATETIME(6) NOT NULL,
  PRIMARY KEY (tenant_id, conversation_id, through_seq),
  FOREIGN KEY (tenant_id, conversation_id) REFERENCES conversations (tenant_id, id),
  FOREIGN KEY (tenant_id, run_id) REFERENCES runs (tenant_id, id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

CREATE TABLE IF NOT EXISTS resolutions (
  tenant_id VARCHAR(64) NOT NULL,
  run_id VARCHAR(64) NOT NULL,
  call_id VARCHAR(192) NOT NULL,
  decision VARCHAR(24) NOT NULL,
  evidence MEDIUMTEXT NOT NULL,
  actor VARCHAR(192) NOT NULL,
  response JSON NOT NULL,
  created_at DATETIME(6) NOT NULL,
  PRIMARY KEY (tenant_id, run_id, call_id),
  FOREIGN KEY (tenant_id, run_id) REFERENCES runs (tenant_id, id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

CREATE TABLE IF NOT EXISTS inbox (
  seq BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  tenant_id VARCHAR(64) NOT NULL,
  binding_id VARCHAR(64) NOT NULL,
  message_id VARBINARY(256) NOT NULL,
  chat_id VARBINARY(256) NOT NULL,
  sender VARBINARY(192) NOT NULL,
  kind VARCHAR(24) NOT NULL,
  content_text MEDIUMTEXT NOT NULL,
  raw_payload MEDIUMTEXT NOT NULL,
  conversation_id VARCHAR(64) NULL,
  run_id VARCHAR(64) NULL,
  received_at DATETIME(6) NOT NULL,
  closed_at DATETIME(6) NULL,
  UNIQUE KEY (tenant_id, binding_id, message_id),
  KEY (closed_at, seq),
  KEY (tenant_id, binding_id, chat_id, closed_at, seq)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

CREATE TABLE IF NOT EXISTS channel_contexts (
  tenant_id VARCHAR(64) NOT NULL,
  binding_id VARCHAR(64) NOT NULL,
  chat_id VARBINARY(256) NOT NULL,
  conversation_id VARCHAR(64) NULL,
  PRIMARY KEY (tenant_id, binding_id, chat_id),
  FOREIGN KEY (tenant_id, conversation_id) REFERENCES conversations (tenant_id, id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

CREATE TABLE IF NOT EXISTS deliveries (
  id VARCHAR(64) NOT NULL PRIMARY KEY,
  tenant_id VARCHAR(64) NOT NULL,
  binding_id VARCHAR(64) NOT NULL,
  message_id VARBINARY(256) NOT NULL,
  kind VARCHAR(24) NOT NULL,
  content_text MEDIUMTEXT NOT NULL,
  state VARCHAR(24) NOT NULL,
  attempts INT UNSIGNED NOT NULL DEFAULT 0,
  next_attempt_at DATETIME(6) NOT NULL,
  last_error MEDIUMTEXT NULL,
  created_at DATETIME(6) NOT NULL,
  UNIQUE KEY (tenant_id, binding_id, message_id, kind),
  KEY (state, next_attempt_at, id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

CREATE TABLE IF NOT EXISTS delivery_attempts (
  tenant_id VARCHAR(64) NOT NULL,
  delivery_id VARCHAR(64) NOT NULL,
  attempt_no INT UNSIGNED NOT NULL,
  state VARCHAR(24) NOT NULL,
  error_text MEDIUMTEXT NOT NULL,
  created_at DATETIME(6) NOT NULL,
  PRIMARY KEY (tenant_id, delivery_id, attempt_no),
  FOREIGN KEY (delivery_id) REFERENCES deliveries (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;
