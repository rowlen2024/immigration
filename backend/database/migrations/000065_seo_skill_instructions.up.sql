-- 原编辑指令只附在已有版本上，保留原始规则、版本、发布人、草稿和历史凭证。
-- 新发布的 Markdown 已是完整技能，不再附加指令。重试不会修改已迁移的版本。
SET NAMES utf8mb4;
DROP TEMPORARY TABLE IF EXISTS seo_instruction_check;
CREATE TEMPORARY TABLE seo_instruction_check (valid_definition TINYINT NOT NULL, CONSTRAINT ck_000065_known_definition CHECK(valid_definition=1));
INSERT INTO seo_instruction_check
SELECT NOT EXISTS (SELECT 1 FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=DATABASE()
    AND TABLE_NAME='ai_skill_versions' AND COLUMN_NAME='legacy_instructions'
    AND (COLUMN_TYPE<>'text' OR IS_NULLABLE<>'YES' OR COLUMN_DEFAULT IS NOT NULL OR EXTRA<>''));

SET @seo_ddl = IF(EXISTS(SELECT 1 FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=DATABASE()
    AND TABLE_NAME='ai_skill_versions' AND COLUMN_NAME='legacy_instructions'), 'DO 0',
    'ALTER TABLE ai_skill_versions ADD COLUMN legacy_instructions TEXT NULL');
PREPARE seo_stmt FROM @seo_ddl;
EXECUTE seo_stmt;
DEALLOCATE PREPARE seo_stmt;
DROP TEMPORARY TABLE seo_instruction_check;

UPDATE ai_skill_versions SET legacy_instructions='## 事实和措辞

区分正文、跳转提示、警示和引语，辨别政策、实务建议和个人经历。保留适用对象、时点、否定和例外。不要把否定、反例或个案当成卖点。
不能从旧标题、描述或示例推导新的政策事实。不要添加材料没有提供的品牌、年份、费用、排名或获批承诺。'
WHERE skill_key='writing-common' AND suite_version<5 AND legacy_instructions IS NULL;

UPDATE ai_skill_versions SET legacy_instructions='## 搜索意图与标题、描述

先通读本页，选择一个读者最关心、材料能回答的问题。标题点明事项，描述补充读者能核对的条件、证件、方法或差异，避免重复标题。新闻也可能是问答，不要一律写成新政。不要用缺少直接依据的“最新、最低、首次、排名、成功率、免费、获批”等词吸引点击。

## 按材料处理疑点

- 正文为空时只润色现有文案。原文已合适可保留。只有资料不足以给出有意义的标题和描述时，才请求补充一项关键材料。
- 遇到相互矛盾的说法、数值不确定、多列表格、同一行多个时长或年龄时点不明，选择不依赖疑点的具体概括，在 warnings 点明疑点。仍有可靠信息时给出可用的优化方案。
- 比较时使用完整类别名，区分类别名称和类别数量。类目项目只用于举例比较，不据此推算金额、数量、国籍或共同权利。资料不完整时尤其避免概括整个类目。涉及签证代码时，文案和引文保留完整项目名。'
WHERE skill_key='writing-seo' AND suite_version<5 AND legacy_instructions IS NULL;
