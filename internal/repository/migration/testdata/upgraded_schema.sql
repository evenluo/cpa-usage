-- Schema of an existing database upgraded through every pre-baseline
-- migration, from the oldest supported (keeper-era) shape. Generated on
-- 2026-12-05 from the squashed migrations; model_price_settings and the two
-- keeper-era usage_events indexes come from the original AutoMigrate.
-- Real deployments sit between this shape and baseline_fresh_schema.sql (for example,
-- boolean vs numeric columns and quoted defaults differ), so every new
-- migration is run against both. Do not regenerate: it records history.
CREATE TABLE cpa_instance_bindings (
		id INTEGER PRIMARY KEY,
		server_id TEXT NOT NULL,
		bound_at DATETIME NOT NULL
	);
CREATE TABLE `key_aliases` (`id` integer PRIMARY KEY AUTOINCREMENT,`auth_type` integer,`identity` text NOT NULL,`alias` text NOT NULL,`created_at` datetime,`updated_at` datetime);
CREATE TABLE quota_observations (
		identity_id INTEGER PRIMARY KEY,
		observed_at DATETIME NOT NULL,
		quota TEXT NOT NULL,
		CONSTRAINT fk_quota_observations_identity
			FOREIGN KEY (identity_id) REFERENCES usage_identities(id)
			ON UPDATE CASCADE ON DELETE CASCADE
	);
CREATE TABLE redis_usage_inboxes (
			id integer PRIMARY KEY AUTOINCREMENT,
			queue_key text NOT NULL DEFAULT '',
			message_hash text NOT NULL DEFAULT '',
			raw_message text NOT NULL DEFAULT '',
			status text NOT NULL DEFAULT '',
			attempt_count integer NOT NULL DEFAULT 0,
			last_error text,
			usage_event_key text,
			popped_at datetime NOT NULL DEFAULT '1970-01-01 00:00:00',
			processed_at datetime,
			created_at datetime,
			updated_at datetime
		);
CREATE TABLE usage_events (
			id integer PRIMARY KEY AUTOINCREMENT,
			event_key text,
			api_group_key text,
			model text,
			timestamp datetime,
			source text,
			auth_index text,
			failed numeric,
			latency_ms integer,
			input_tokens integer,
			output_tokens integer,
			reasoning_tokens integer,
			cached_tokens integer,
			total_tokens integer,
			created_at datetime
		, provider TEXT, endpoint TEXT, auth_type TEXT, request_id TEXT, model_alias TEXT, ttft_ms INTEGER, status_code INTEGER NOT NULL DEFAULT 0, executor_type TEXT NOT NULL DEFAULT '', reasoning_effort TEXT NOT NULL DEFAULT '', service_tier TEXT NOT NULL DEFAULT '', cache_read_tokens INTEGER, cache_creation_tokens INTEGER, accounting_state TEXT NOT NULL DEFAULT 'absent', token_quality TEXT, canonical_total_tokens INTEGER, canonical_input_tokens INTEGER, canonical_uncached_tokens INTEGER, canonical_cache_read_tokens INTEGER, canonical_cache_write_tokens INTEGER, canonical_output_tokens INTEGER, canonical_non_reasoning_tokens INTEGER, canonical_reasoning_tokens INTEGER, canonical_unclassified_tokens INTEGER, generate numeric, stream numeric, response_service_tier TEXT, effective_service_tier TEXT, upstream_service_tier TEXT, response_model TEXT, cache_write_5m_tokens INTEGER, cache_write_1h_tokens INTEGER, upstream_cost_usd REAL, upstream_cost_is_byok NUMERIC, upstream_inference_cost_usd REAL);
CREATE TABLE "usage_identities" (
			id integer PRIMARY KEY AUTOINCREMENT,
			name text,
			auth_type integer,
			auth_type_name text,
			identity text,
			type text,
			provider text,
			lookup_key text,
			total_requests integer,
			success_count integer,
			failure_count integer,
			input_tokens integer,
			output_tokens integer,
			reasoning_tokens integer,
			cached_tokens integer,
			total_tokens integer,
			last_aggregated_usage_event_id integer,
			first_used_at datetime,
			last_used_at datetime,
			stats_updated_at datetime,
			is_deleted numeric,
			created_at datetime,
			updated_at datetime,
			deleted_at datetime
		, prefix TEXT, account_id TEXT, active_start DATETIME, active_until DATETIME, plan_type TEXT, project_id TEXT, base_url TEXT, disabled BOOLEAN NOT NULL DEFAULT 0, auth_file_status TEXT, unavailable BOOLEAN, last_refresh DATETIME, next_retry_after DATETIME, metadata_observed_at DATETIME, passive_quota TEXT, passive_model_quotas TEXT, auth_renewal TEXT, credential_error TEXT);
CREATE TABLE `usage_rollup_backfill_states` (`name` text,`status` text NOT NULL,`target_bucket_start` datetime,`covered_bucket_start` datetime,`started_at` datetime,`completed_at` datetime,`failed_at` datetime,`last_error` text,`created_at` datetime,`updated_at` datetime,PRIMARY KEY (`name`));
CREATE TABLE `usage_rollups_hourly` (`id` integer PRIMARY KEY AUTOINCREMENT,`bucket_start` datetime NOT NULL,`provider` text NOT NULL,`model` text NOT NULL,`auth_type` text NOT NULL,`auth_index` text NOT NULL,`api_key_identity` text NOT NULL,`pricing_tier` text NOT NULL DEFAULT "",`request_count` integer NOT NULL,`success_count` integer NOT NULL,`failure_count` integer NOT NULL,`accounting_absent_attempts` integer NOT NULL,`accounting_valid_attempts` integer NOT NULL,`accounting_valid_complete_attempts` integer NOT NULL,`accounting_valid_inconsistent_attempts` integer NOT NULL,`accounting_valid_unclassified_attempts` integer NOT NULL,`canonical_complete_zero_attempts` integer NOT NULL,`canonical_complete_prompt_tokens` integer NOT NULL,`canonical_complete_cache_read_tokens` integer NOT NULL,`canonical_complete_output_tokens` integer NOT NULL,`canonical_complete_cache_write_tokens` integer NOT NULL DEFAULT 0,`canonical_complete_cache_write_1h_tokens` integer NOT NULL DEFAULT 0,`canonical_total_tokens` integer NOT NULL,`canonical_input_tokens` integer NOT NULL,`canonical_uncached_tokens` integer NOT NULL,`canonical_cache_read_tokens` integer NOT NULL,`canonical_cache_write_tokens` integer NOT NULL,`canonical_output_tokens` integer NOT NULL,`canonical_non_reasoning_tokens` integer NOT NULL,`canonical_reasoning_tokens` integer NOT NULL,`canonical_unclassified_tokens` integer NOT NULL,`upstream_cost_usd` real NOT NULL DEFAULT 0,`upstream_cost_attempts` integer NOT NULL DEFAULT 0,`total_latency_ms` integer NOT NULL,`latency_sample_count` integer NOT NULL,`last_event_at` datetime NOT NULL,`created_at` datetime,`updated_at` datetime);
CREATE INDEX `idx_key_aliases_auth_type` ON `key_aliases`(`auth_type`);
CREATE INDEX idx_redis_usage_inboxes_processable_id
		ON redis_usage_inboxes(id)
		WHERE status = 'pending' OR status = 'process_failed'
	;
CREATE INDEX idx_redis_usage_inboxes_status_id ON redis_usage_inboxes(status, id);
CREATE INDEX idx_redis_usage_inboxes_status_processed_at ON redis_usage_inboxes(status, processed_at);
CREATE INDEX idx_redis_usage_inboxes_status_updated_at ON redis_usage_inboxes(status, updated_at);
CREATE INDEX idx_redis_usage_inboxes_status_usage_event_key ON redis_usage_inboxes(status, usage_event_key);
CREATE INDEX idx_usage_events_auth_type_auth_index_id ON usage_events(auth_type, auth_index, id);
CREATE INDEX idx_usage_events_auth_type_source_id ON usage_events(auth_type, source, id);
CREATE INDEX idx_usage_events_timestamp_id ON usage_events(timestamp DESC, id DESC);
CREATE INDEX idx_usage_events_trim_api_group_key ON usage_events(TRIM(api_group_key));
CREATE INDEX idx_usage_events_trim_auth_index ON usage_events(TRIM(auth_index));
CREATE INDEX idx_usage_events_trim_auth_type ON usage_events(TRIM(auth_type));
CREATE INDEX idx_usage_events_trim_model ON usage_events(TRIM(model));
CREATE INDEX idx_usage_events_trim_provider ON usage_events(TRIM(provider));
CREATE INDEX idx_usage_events_trim_source ON usage_events(TRIM(source));
CREATE INDEX idx_usage_identities_auth_type_name_id ON usage_identities(auth_type, name, id);
CREATE INDEX idx_usage_identities_auth_type_type ON usage_identities(auth_type, type);
CREATE INDEX `idx_usage_rollup_backfill_states_covered_bucket_start` ON `usage_rollup_backfill_states`(`covered_bucket_start`);
CREATE INDEX `idx_usage_rollup_backfill_states_status` ON `usage_rollup_backfill_states`(`status`);
CREATE INDEX `idx_usage_rollup_backfill_states_target_bucket_start` ON `usage_rollup_backfill_states`(`target_bucket_start`);
CREATE INDEX `idx_usage_rollups_hourly_bucket_provider` ON `usage_rollups_hourly`(`bucket_start`,`provider`);
CREATE UNIQUE INDEX `uniq_key_aliases_auth_type_identity` ON `key_aliases`(`auth_type`,`identity`);
CREATE UNIQUE INDEX uniq_usage_events_event_key ON usage_events(event_key);
CREATE UNIQUE INDEX uniq_usage_identities_type_identity ON usage_identities(auth_type, identity);
CREATE UNIQUE INDEX uniq_usage_rollups_hourly_dimensions ON usage_rollups_hourly
		(bucket_start, provider, model, auth_type, auth_index, api_key_identity, pricing_tier);
CREATE TABLE `model_price_settings` (`id` integer PRIMARY KEY AUTOINCREMENT,`model` text,`prompt_price_per1_m` real,`completion_price_per1_m` real,`cache_price_per1_m` real,`cache_write_price_per1_m` real,`cache_write_1h_price_per1_m` real,`priority_prompt_price_per1_m` real,`priority_completion_price_per1_m` real,`priority_cache_price_per1_m` real,`priority_cache_write_price_per1_m` real,`flex_prompt_price_per1_m` real,`flex_completion_price_per1_m` real,`flex_cache_price_per1_m` real,`flex_cache_write_price_per1_m` real,`created_at` datetime,`updated_at` datetime);
CREATE INDEX `idx_usage_events_failed` ON `usage_events`(`failed`);
CREATE INDEX `idx_usage_events_model` ON `usage_events`(`model`);
CREATE UNIQUE INDEX `uniq_model_price_settings_model` ON `model_price_settings`(`model`);
