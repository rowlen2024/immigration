-- 只撤销数据迁移登记，沿用 000062 的 Markdown 格式，保留团队当前草稿与版本。
DELETE FROM migrations WHERE name='000063_policy_full_text_draft.up.sql';
