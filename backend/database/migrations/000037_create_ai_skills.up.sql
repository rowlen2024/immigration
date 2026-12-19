SET NAMES utf8mb4;

CREATE TABLE IF NOT EXISTS ai_skills (
    skill_key VARCHAR(32) NOT NULL PRIMARY KEY,
    active_version BIGINT UNSIGNED NOT NULL DEFAULT 1,
    draft_revision BIGINT UNSIGNED NOT NULL DEFAULT 0,
    base_version BIGINT UNSIGNED NOT NULL DEFAULT 1,
    draft JSON,
    draft_by BIGINT UNSIGNED NOT NULL DEFAULT 0,
    tests JSON,
    updated_by BIGINT UNSIGNED NOT NULL DEFAULT 0,
    updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS ai_skill_versions (
    skill_key VARCHAR(32) NOT NULL,
    version BIGINT UNSIGNED NOT NULL,
    rules JSON NOT NULL,
    note VARCHAR(200) NOT NULL,
    edited_by BIGINT UNSIGNED NOT NULL DEFAULT 0,
    published_by BIGINT UNSIGNED NOT NULL DEFAULT 0,
    published_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    rollback_from BIGINT UNSIGNED NOT NULL DEFAULT 0,
    dependencies JSON NOT NULL,
    model_settings_version BIGINT UNSIGNED NOT NULL DEFAULT 0,
    suite_version INT UNSIGNED NOT NULL DEFAULT 1,
    tests JSON,
    PRIMARY KEY (skill_key, version)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

INSERT IGNORE INTO ai_skill_versions (skill_key, version, note, dependencies, rules) VALUES
('seo-common', 1, '初始共用规范', JSON_OBJECT('seo-page',1,'seo-news',1,'seo-category',1), JSON_OBJECT(
 'steps', '以这页实际内容为准。先找出中文读者最想解决的一个问题，按对象、条件、阶段和例外整理证据。原稿准确完整就保留，缺材料只问最关键的一点，资料冲突提示核实。',
 'requirements', '标题自然点明主题，描述补充读者能得到的具体信息。不重复站点名，不堆砌同义词，不追逐热点。保留原有品牌占位符。金额、日期、时长及限定必须有原文依据，不能承诺获批或排名。',
 'positive_example', '标题说明材料类型，描述补充核对步骤。',
 'negative_example', '避免“最新、最全、必过”等没有依据的说法。')),
('seo-page', 1, '初始普通页面技能', JSON_OBJECT('seo-common',1), JSON_OBJECT(
 'steps', '从正文主旨确定读者、需要完成的任务和本页提供的办法。区分正文、例子、导航、外链和背景介绍。',
 'requirements', '将核心任务写进标题。描述具体说明能查到哪些步骤、材料或核对项。不得把其他页面的内容写成本页答案。',
 'positive_example', '正文只有证明核对方法时，标题聚焦如何核对证明。',
 'negative_example', '费用另见专题，不代表正文给出费用明细。')),
('seo-news', 1, '初始新闻技能', JSON_OBJECT('seo-common',1), JSON_OBJECT(
 'steps', '先判断哪项业务发生了变化、影响谁、什么保持不变。区分公告日、生效日和截止日，逐句把日期与办理环节配对。留意仅、仍、除外、尚未公布等限定。',
 'requirements', '标题写出具体变化。描述保留适用对象、关键时间和例外。区分登记、正式申请、初审和最终批准，未给出新日期时不推断。',
 'positive_example', '只调整缴费安排时，说明其他办理环节是否按原计划进行。',
 'negative_example', '不能把初审开始日写成获批日。')),
('seo-category', 1, '初始项目类目技能', JSON_OBJECT('seo-common',1), JSON_OBJECT(
 'steps', '识别这组项目的共同主题、读者和简介实际给出的比较维度。区分单个项目举例与全类目的共性。',
 'requirements', '标题简洁概括类目，描述帮助读者按原文维度比较。不得补充项目数量、最低金额、排名或统一准入条件。',
 'positive_example', '概括可以比较的申请流程与材料要求。',
 'negative_example', '不能把一个项目的门槛写成全部项目的统一门槛。'));

INSERT IGNORE INTO ai_skills (skill_key) VALUES ('seo-common'), ('seo-page'), ('seo-news'), ('seo-category');
