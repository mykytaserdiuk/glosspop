-- Migrate category_filter and cefr_level from single string to JSON array.

-- Convert category_filter from string to array.
UPDATE settings SET value = '["' || REPLACE(TRIM(value, '"'), '"', '') || '"]'
  WHERE key = 'category_filter' AND TRIM(value, '"') != '';
DELETE FROM settings WHERE key = 'category_filter' AND (value = '""' OR value = '');

-- Rename cefr_level to cefr_levels and convert to array.
INSERT OR REPLACE INTO settings (key, value)
  SELECT 'cefr_levels', '["' || REPLACE(TRIM(value, '"'), '"', '') || '"]'
  FROM settings WHERE key = 'cefr_level' AND TRIM(value, '"') != '';
DELETE FROM settings WHERE key = 'cefr_level';
