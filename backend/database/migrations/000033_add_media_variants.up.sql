-- 旧库可能已由 AutoMigrate 或历史脚本建列，必须保留已存的变体。
SET @add_media_variants = IF(
    EXISTS (
        SELECT 1 FROM information_schema.COLUMNS
        WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'media' AND COLUMN_NAME = 'variants'
    ),
    'SELECT 1',
    'ALTER TABLE `media` ADD COLUMN `variants` JSON NULL AFTER `size_bytes`'
);
PREPARE add_media_variants FROM @add_media_variants;
EXECUTE add_media_variants;
DEALLOCATE PREPARE add_media_variants;
