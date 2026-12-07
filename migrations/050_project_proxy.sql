-- 050: 项目代理密文列（projects.proxy_ciphertext）
--
-- 说明：
-- - proxyUrl 可能含账号密码，单独以 AES-GCM 封存，见 internal/repo/projects.go；
--   proxyNoProxy 无敏感信息，直接随 Project 结构序列化进 projects.payload。
-- - gorm 增量迁移（autoMigrateIncremental）同样会补建本列。
-- - Optional additive DDL. Startup adds the column if it is missing.

SET @project_proxy_ddl = IF(
 (SELECT COUNT(*) FROM information_schema.tables
  WHERE table_schema=DATABASE() AND table_name='projects') > 0
 AND (SELECT COUNT(*) FROM information_schema.columns
  WHERE table_schema=DATABASE() AND table_name='projects' AND column_name='proxy_ciphertext') = 0,
 'ALTER TABLE projects ADD COLUMN proxy_ciphertext MEDIUMBLOB NULL',
 'SELECT 1');
PREPARE project_proxy_stmt FROM @project_proxy_ddl;
EXECUTE project_proxy_stmt;
DEALLOCATE PREPARE project_proxy_stmt;
