CREATE TABLE IF NOT EXISTS conversations (
 tenant_id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 binding_id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 external_hash BINARY(32) NULL,
 status VARCHAR(24) NOT NULL,
 blocked BOOLEAN NOT NULL DEFAULT FALSE,
 next_seq BIGINT NOT NULL DEFAULT 0,
 active_run_id VARCHAR(96) NULL,
 lease_owner VARCHAR(96) NULL,
 lease_until DATETIME(6) NULL,
 execution_epoch BIGINT NOT NULL DEFAULT 0,
 created_at DATETIME(6) NOT NULL,
 updated_at DATETIME(6) NOT NULL,
 data JSON NOT NULL,
 PRIMARY KEY (tenant_id,id),
 UNIQUE KEY external_context (tenant_id,binding_id,external_hash),
 KEY claim_scan (blocked,lease_until,updated_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;
CREATE TABLE IF NOT EXISTS runs (
 order_id BIGINT NOT NULL AUTO_INCREMENT,
 tenant_id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 conversation_id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 status VARCHAR(24) NOT NULL,
 admitted BOOLEAN NOT NULL DEFAULT FALSE,
 cancel_requested BOOLEAN NOT NULL DEFAULT FALSE,
 attempt_count INT NOT NULL DEFAULT 0,
 created_at DATETIME(6) NOT NULL,
 data JSON NOT NULL,
 config JSON NOT NULL,
 PRIMARY KEY (order_id),
 UNIQUE KEY run_identity (tenant_id,id),
 KEY conversation_queue (tenant_id,conversation_id,status,order_id),
 KEY tenant_runs (tenant_id,created_at,id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;
CREATE TABLE IF NOT EXISTS request_keys (
 tenant_id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 subject_hash BINARY(32) NOT NULL,
 operation VARCHAR(160) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 request_hash BINARY(32) NOT NULL,
 payload_hash BINARY(32) NOT NULL,
 response JSON NULL,
 created_at DATETIME(6) NOT NULL,
 PRIMARY KEY (tenant_id,subject_hash,operation,request_hash)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;
CREATE TABLE IF NOT EXISTS inbound_requests (
 tenant_id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 binding_id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 source_hash BINARY(32) NOT NULL,
 payload_hash BINARY(32) NOT NULL,
 run_id VARCHAR(96) NOT NULL,
 PRIMARY KEY (tenant_id,binding_id,source_hash)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;
CREATE TABLE IF NOT EXISTS messages (
 tenant_id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 conversation_id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 run_id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 seq BIGINT NOT NULL,
 data JSON NOT NULL,
 reasoning_content LONGTEXT NOT NULL,
 PRIMARY KEY (tenant_id,conversation_id,seq),
 UNIQUE KEY message_identity (tenant_id,id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;
CREATE TABLE IF NOT EXISTS session_events (
 tenant_id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 conversation_id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 seq BIGINT NOT NULL,
 run_id VARCHAR(96) NULL,
 event_type VARCHAR(64) NOT NULL,
 occurred_at DATETIME(6) NOT NULL,
 data JSON NOT NULL,
 PRIMARY KEY (tenant_id,conversation_id,seq)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;
CREATE TABLE IF NOT EXISTS model_attempts (
 tenant_id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 run_id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 message_id VARCHAR(96) NOT NULL,
 attempt_number INT NOT NULL,
 status VARCHAR(24) NOT NULL,
 started_at DATETIME(6) NOT NULL,
 finished_at DATETIME(6) NULL,
 request_json JSON NOT NULL,
 response_json JSON NULL,
 error_json JSON NULL,
 PRIMARY KEY (tenant_id,id),
 UNIQUE KEY run_attempt (tenant_id,run_id,attempt_number)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;
CREATE TABLE IF NOT EXISTS tool_invocations (
 tenant_id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 conversation_id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 run_id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 attempt_id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 position INT NOT NULL,
 state VARCHAR(24) NOT NULL,
 data JSON NOT NULL,
 PRIMARY KEY (tenant_id,id),
 UNIQUE KEY batch_position (tenant_id,attempt_id,position),
 KEY pending_run_tools (tenant_id,run_id,state)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;
CREATE TABLE IF NOT EXISTS artifacts (
 tenant_id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 conversation_id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 run_id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 created_at DATETIME(6) NOT NULL,
 data JSON NOT NULL,
 PRIMARY KEY (tenant_id,id),
 KEY artifact_list (tenant_id,created_at,id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;
CREATE TABLE IF NOT EXISTS compactions (
 tenant_id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 conversation_id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 run_id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 covered_until_seq BIGINT NOT NULL,
 created_at DATETIME(6) NOT NULL,
 data JSON NOT NULL,
 PRIMARY KEY (tenant_id,id),
 UNIQUE KEY context_boundary (tenant_id,conversation_id,covered_until_seq),
 KEY compaction_list (tenant_id,conversation_id,created_at,id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;
CREATE TABLE IF NOT EXISTS operations (
 tenant_id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 conversation_id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 run_id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 created_at DATETIME(6) NOT NULL,
 data JSON NOT NULL,
 PRIMARY KEY (tenant_id,id),
 UNIQUE KEY operation_run (tenant_id,run_id),
 KEY operation_list (tenant_id,created_at,id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;
CREATE TABLE IF NOT EXISTS run_delivery_targets (
 tenant_id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 run_id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 data JSON NOT NULL,
 PRIMARY KEY (tenant_id,run_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;
CREATE TABLE IF NOT EXISTS deliveries (
 order_id BIGINT NOT NULL AUTO_INCREMENT,
 tenant_id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 conversation_id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 status VARCHAR(24) NOT NULL,
 next_attempt_at DATETIME(6) NULL,
 lease_owner VARCHAR(96) NULL,
 lease_until DATETIME(6) NULL,
 epoch BIGINT NOT NULL DEFAULT 0,
 created_at DATETIME(6) NOT NULL,
 data JSON NOT NULL,
 PRIMARY KEY (order_id),
 UNIQUE KEY delivery_identity (tenant_id,id),
 KEY delivery_claim (status,next_attempt_at,lease_until),
 KEY delivery_list (tenant_id,created_at,id),
 KEY delivery_conversation (tenant_id,conversation_id,order_id,status)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;
CREATE TABLE IF NOT EXISTS delivery_attempts (
 tenant_id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 delivery_id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 created_at DATETIME(6) NOT NULL,
 data JSON NOT NULL,
 PRIMARY KEY (tenant_id,id),
 KEY delivery_attempt_list (tenant_id,delivery_id,created_at,id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;
CREATE TABLE IF NOT EXISTS async_operations (
 tenant_id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 conversation_id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 created_at DATETIME(6) NOT NULL,
 data JSON NOT NULL,
 PRIMARY KEY (tenant_id,id),
 KEY async_operation_list (tenant_id,created_at,id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;

CREATE TABLE IF NOT EXISTS protocol_event_receipts (
 tenant_id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 binding_id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 event_hash BINARY(32) NOT NULL,
 payload_hash BINARY(32) NOT NULL,
 run_id VARCHAR(96) NOT NULL,
 PRIMARY KEY (tenant_id,binding_id,event_hash)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;
CREATE TABLE IF NOT EXISTS control_tenant_locks (
 tenant_id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin PRIMARY KEY
) ENGINE=InnoDB;
CREATE TABLE IF NOT EXISTS control_resources (
 tenant_id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 kind VARCHAR(48) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 version BIGINT NOT NULL,
 data JSON NOT NULL,
 private_value MEDIUMBLOB NULL,
 PRIMARY KEY(tenant_id,kind,id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;
CREATE TABLE IF NOT EXISTS control_revisions (
 tenant_id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 kind VARCHAR(48) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 resource_id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 version BIGINT NOT NULL,
 data JSON NOT NULL,
 private_value MEDIUMBLOB NULL,
 PRIMARY KEY(tenant_id,id), UNIQUE KEY resource_version(tenant_id,kind,resource_id,version)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;
CREATE TABLE IF NOT EXISTS access_credentials (
 tenant_id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 digest BINARY(32) NOT NULL,
 data JSON NOT NULL,
 private_value MEDIUMBLOB NULL,
 PRIMARY KEY(tenant_id,id), UNIQUE KEY credential_digest(digest)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;
CREATE TABLE IF NOT EXISTS secret_uses (
 order_id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
 tenant_id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 data JSON NOT NULL,
 KEY tenant_uses(tenant_id,order_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;
CREATE TABLE IF NOT EXISTS input_files (
 tenant_id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 content_id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 state VARCHAR(24) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 data JSON NOT NULL,
 PRIMARY KEY(tenant_id,id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;
CREATE TABLE IF NOT EXISTS input_file_refs (
 tenant_id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 file_id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 run_id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 conversation_id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 PRIMARY KEY(tenant_id,file_id,run_id),KEY conversation_inputs(tenant_id,conversation_id)
) ENGINE=InnoDB;
CREATE TABLE IF NOT EXISTS workspaces (
 tenant_id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 conversation_id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 agent_id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 binding_id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 data JSON NOT NULL,
 PRIMARY KEY(tenant_id,id), UNIQUE KEY conversation_workspace(tenant_id,conversation_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;
CREATE TABLE IF NOT EXISTS schedules (
 tenant_id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 enabled BOOLEAN NOT NULL,retired BOOLEAN NOT NULL DEFAULT FALSE,
 next_run_at DATETIME(6) NOT NULL,
 data JSON NOT NULL,
 PRIMARY KEY(tenant_id,id),KEY due_schedules(retired,enabled,next_run_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;
CREATE TABLE IF NOT EXISTS schedule_revisions (
 tenant_id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 schedule_id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 version BIGINT NOT NULL,data JSON NOT NULL,
 PRIMARY KEY(tenant_id,schedule_id,version)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;
CREATE TABLE IF NOT EXISTS schedule_firings (
 order_id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
 tenant_id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 schedule_id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 scheduled_for DATETIME(6) NULL,run_id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NULL,
 data JSON NOT NULL,
 UNIQUE KEY firing_identity(tenant_id,id),UNIQUE KEY scheduled_point(tenant_id,schedule_id,scheduled_for),KEY schedule_history(tenant_id,schedule_id,order_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;
CREATE TABLE IF NOT EXISTS schedule_file_refs (
 tenant_id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 schedule_id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 file_id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 PRIMARY KEY(tenant_id,schedule_id,file_id),KEY file_dependencies(tenant_id,file_id)
) ENGINE=InnoDB;
CREATE TABLE IF NOT EXISTS control_serialization (id TINYINT NOT NULL PRIMARY KEY) ENGINE=InnoDB;
CREATE TABLE IF NOT EXISTS tool_execution_attempts (
 order_id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
 tenant_id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 invocation_id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 run_id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 state VARCHAR(24) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 data JSON NOT NULL,private_snapshot JSON NOT NULL,
 UNIQUE KEY execution_identity(tenant_id,id),KEY invocation_attempts(tenant_id,invocation_id,order_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;
CREATE TABLE IF NOT EXISTS run_resolutions (
 order_id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
 tenant_id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 run_id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 data JSON NOT NULL,private_snapshot JSON NOT NULL,
 UNIQUE KEY resolution_identity(tenant_id,id),KEY run_dispositions(tenant_id,run_id,order_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;
CREATE TABLE IF NOT EXISTS runtime_admission (id TINYINT NOT NULL PRIMARY KEY) ENGINE=InnoDB;
CREATE TABLE IF NOT EXISTS check_jobs (
 tenant_id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 status VARCHAR(24) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 created_at DATETIME(6) NOT NULL,
 lease_owner VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NULL,
 lease_until DATETIME(6) NULL,epoch BIGINT NOT NULL DEFAULT 0,
 attempts INT NOT NULL DEFAULT 0,cancel_requested BOOLEAN NOT NULL DEFAULT FALSE,
 private_snapshot JSON NOT NULL,
 PRIMARY KEY(tenant_id,id),KEY pending_checks(status,lease_until,created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;
CREATE TABLE IF NOT EXISTS capability_cache (
 tenant_id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 kind VARCHAR(48) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 resource_id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 data JSON NOT NULL,
 PRIMARY KEY(tenant_id,kind,resource_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;

CREATE TABLE IF NOT EXISTS platform_resources (
 kind VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 version BIGINT NOT NULL,
 data JSON NOT NULL,
 private_value LONGBLOB NULL,
 PRIMARY KEY(kind,id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;
CREATE TABLE IF NOT EXISTS platform_revisions (
 id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 kind VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 resource_id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 version BIGINT NOT NULL,
 data JSON NOT NULL,
 private_value LONGBLOB NULL,
 PRIMARY KEY(id),
 KEY resource_versions(kind,resource_id,version)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;
CREATE TABLE IF NOT EXISTS platform_request_keys (
 subject_hash BINARY(32) NOT NULL,
 operation VARCHAR(160) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 request_hash BINARY(32) NOT NULL,
 payload_hash BINARY(32) NOT NULL,
 response JSON NULL,
 created_at DATETIME(6) NOT NULL,
 PRIMARY KEY(subject_hash,operation,request_hash)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;

CREATE TABLE IF NOT EXISTS management_jobs (
 tenant_id VARCHAR(128) NOT NULL,
 id VARCHAR(128) NOT NULL,
 status VARCHAR(32) NOT NULL,
 created_at DATETIME(6) NOT NULL,
 data JSON NOT NULL,
 request JSON NOT NULL,
 logs MEDIUMTEXT NOT NULL,
 lease_owner VARCHAR(128) NULL,
 lease_until DATETIME(6) NULL,
 epoch BIGINT NOT NULL DEFAULT 0,
 cancel_requested BOOLEAN NOT NULL DEFAULT FALSE,
 PRIMARY KEY (tenant_id,id),
 KEY management_pending (status,created_at,id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;

CREATE TABLE IF NOT EXISTS feishu_connections (
 app_hash BINARY(32) NOT NULL PRIMARY KEY,
 tenant_id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 binding_id VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 lease_owner VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 lease_until DATETIME(6) NOT NULL,
 epoch BIGINT NOT NULL,
 data JSON NOT NULL,
 KEY feishu_binding(tenant_id,binding_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;
