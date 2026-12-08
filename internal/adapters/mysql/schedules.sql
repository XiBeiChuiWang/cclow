CREATE TABLE IF NOT EXISTS schedules (
  tenant_id VARCHAR(64) NOT NULL,
  id VARCHAR(64) NOT NULL,
  agent_id VARCHAR(64) NOT NULL,
  name VARCHAR(160) NOT NULL,
  instructions MEDIUMTEXT NOT NULL,
  cron VARCHAR(128) NOT NULL,
  timezone VARCHAR(64) NOT NULL,
  enabled BOOLEAN NOT NULL,
  version BIGINT UNSIGNED NOT NULL,
  next_fire_at DATETIME(6) NULL,
  created_by VARCHAR(192) NOT NULL,
  source_key BINARY(32) NULL,
  delivery JSON NULL,
  created_at DATETIME(6) NOT NULL,
  updated_at DATETIME(6) NOT NULL,
  PRIMARY KEY (tenant_id, id),
  UNIQUE KEY (tenant_id, source_key),
  KEY schedules_due (enabled, next_fire_at, tenant_id, id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

CREATE TABLE IF NOT EXISTS schedule_firings (
  tenant_id VARCHAR(64) NOT NULL,
  schedule_id VARCHAR(64) NOT NULL,
  id VARCHAR(64) NOT NULL,
  scheduled_at DATETIME(6) NOT NULL,
  trigger_type VARCHAR(16) NOT NULL,
  trigger_key BINARY(32) NOT NULL,
  status VARCHAR(16) NOT NULL,
  reason VARCHAR(64) NOT NULL,
  run_id VARCHAR(64) NULL,
  PRIMARY KEY (tenant_id, schedule_id, id),
  UNIQUE KEY (tenant_id, schedule_id, trigger_type, trigger_key),
  KEY schedule_firing_history (tenant_id, schedule_id, scheduled_at, id),
  FOREIGN KEY (tenant_id, schedule_id) REFERENCES schedules (tenant_id, id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;
