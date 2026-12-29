-- 这些结构在旧应用中已存在。兼容回退仅撤销登记，保留约束、索引与字段精度，避免截断数据。
DELETE FROM migrations WHERE name = '000060_align_legacy_schema.up.sql';
