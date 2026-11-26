-- Google Play 全球 SKU 精准查价系统 - MySQL 8.0 完整初始化脚本（含 V1~V4 迁移）
CREATE DATABASE IF NOT EXISTS gp_sku_price DEFAULT CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
USE gp_sku_price;

CREATE TABLE IF NOT EXISTS sys_user (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  username VARCHAR(64) NOT NULL UNIQUE,
  email VARCHAR(128) UNIQUE,
  password_hash VARCHAR(255) NOT NULL,
  nickname VARCHAR(64),
  status TINYINT NOT NULL DEFAULT 1 COMMENT '1=正常, 0=冻结',
  daily_quota INT NOT NULL DEFAULT 100,
  allowed_countries VARCHAR(512) DEFAULT '*',
  expire_at DATETIME NULL,
  api_key VARCHAR(64) UNIQUE NULL,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS sys_role (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  role_code VARCHAR(64) NOT NULL UNIQUE,
  role_name VARCHAR(64) NOT NULL,
  data_scope TINYINT NOT NULL DEFAULT 2 COMMENT '1=全局, 2=仅本人',
  status TINYINT NOT NULL DEFAULT 1,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS sys_menu (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  parent_id BIGINT NOT NULL DEFAULT 0,
  menu_type CHAR(1) NOT NULL COMMENT 'M=目录, C=页面, F=按钮',
  title VARCHAR(64) NOT NULL,
  path VARCHAR(128),
  component VARCHAR(128),
  perm_code VARCHAR(128),
  sort_order INT NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS sys_user_role (
  user_id BIGINT NOT NULL,
  role_id BIGINT NOT NULL,
  PRIMARY KEY (user_id, role_id)
);

CREATE TABLE IF NOT EXISTS sys_role_menu (
  role_id BIGINT NOT NULL,
  menu_id BIGINT NOT NULL,
  PRIMARY KEY (role_id, menu_id)
);

CREATE TABLE IF NOT EXISTS sys_audit_log (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  user_id BIGINT,
  username VARCHAR(64),
  action VARCHAR(64) NOT NULL,
  target VARCHAR(128),
  detail TEXT,
  ip VARCHAR(64),
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  INDEX idx_audit_time (created_at)
);

CREATE TABLE IF NOT EXISTS proxy_pool (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  country_code VARCHAR(8) NOT NULL,
  proxy_url VARCHAR(255) NOT NULL,
  status TINYINT NOT NULL DEFAULT 1,
  latency_ms INT DEFAULT 0,
  last_checked_at DATETIME NULL
);

CREATE TABLE IF NOT EXISTS gp_account_pool (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  country_code VARCHAR(8) NOT NULL,
  label VARCHAR(64),
  email VARCHAR(128),
  gsf_id VARCHAR(64) DEFAULT '',
  aas_token_enc TEXT,
  auth_token_enc TEXT,
  token_expires_at DATETIME NULL,
  accept_language VARCHAR(16) NOT NULL DEFAULT 'en-US',
  proxy_id BIGINT NULL,
  enabled TINYINT NOT NULL DEFAULT 1,
  fail_count INT NOT NULL DEFAULT 0,
  last_error VARCHAR(512),
  last_used_at DATETIME NULL,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  INDEX idx_gp_country_enabled (country_code, enabled)
);

CREATE TABLE IF NOT EXISTS sku_games (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  game_name VARCHAR(128) NOT NULL UNIQUE,
  package_name VARCHAR(128) NULL,
  sort_order INT NOT NULL DEFAULT 0,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS sku_catalog (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  package_name VARCHAR(128) NOT NULL,
  sku_id VARCHAR(128) NOT NULL,
  product_type VARCHAR(16) NOT NULL DEFAULT 'INAPP',
  sku_name VARCHAR(255),
  app_title VARCHAR(128),
  game_id BIGINT NULL,
  UNIQUE KEY uk_pkg_sku_type (package_name, sku_id, product_type),
  INDEX idx_sku_id (sku_id)
);

CREATE TABLE IF NOT EXISTS sku_price_snapshots (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  user_id BIGINT NULL,
  package_name VARCHAR(128) NOT NULL,
  sku_id VARCHAR(128) NOT NULL,
  product_type VARCHAR(16) NOT NULL,
  country_code VARCHAR(8) NOT NULL,
  purchasable TINYINT NOT NULL,
  price DECIMAL(18, 6) NULL,
  price_amount_micros BIGINT NULL,
  currency_code VARCHAR(16) NULL,
  formatted_price VARCHAR(64) NULL,
  title VARCHAR(255) NULL,
  subscription_phases_json TEXT NULL,
  source VARCHAR(32) NOT NULL,
  error VARCHAR(512) NULL,
  fetched_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  INDEX idx_snap_lookup (package_name, sku_id, product_type, country_code, fetched_at)
);

CREATE TABLE IF NOT EXISTS batch_query_task (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  user_id BIGINT NOT NULL,
  task_name VARCHAR(128),
  total_count INT NOT NULL DEFAULT 0,
  success_count INT NOT NULL DEFAULT 0,
  fail_count INT NOT NULL DEFAULT 0,
  status VARCHAR(16) NOT NULL DEFAULT 'PENDING',
  result_json LONGTEXT NULL,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS sys_config (
  config_key VARCHAR(64) PRIMARY KEY,
  config_value VARCHAR(512) NOT NULL,
  description VARCHAR(255)
);
