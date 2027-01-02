-- 删表和权限清理不可逆。恢复升级前整库备份、配套密钥及旧版应用，禁止仅撤销登记。
SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT='000067 requires restoring the pre-upgrade database backup and matching application';
