-- 退回 000058 配套版本前停写并备份。保留 SQL 原有索引、级联外键及全部数据。
-- 撤销登记后使用旧版 server migrate 按旧模型恢复其索引和外键，避免再次升级时跳过清理。
DELETE FROM migrations WHERE name = '000059_deduplicate_indexes_and_foreign_keys.up.sql';
