-- Checks what deidentify.sql did, against the original tables it copied to
-- deid_work, then drops deid_work when everything passed. Prints counts
-- only, never values. Run it on the same database, right after
-- deidentify.sql. DB-R and DB-Q are the IDs of the legacy inventory.

SET NAMES utf8mb4;
SET SESSION sql_mode = 'NO_ENGINE_SUBSTITUTION';
SET SESSION group_concat_max_len = 1000000;
SET @target = CONCAT('`', DATABASE(), '`');
USE deid_work;

DROP TABLE IF EXISTS changed, kept, same, results;
-- Personal values: expr of no row may be equal before and after, unless it
-- has no letter or digit outside HTML tags. {t} is the table.
CREATE TABLE changed (tbl VARCHAR(64), col VARCHAR(64), expr TEXT);
-- Parts of changed columns that no row may lose.
CREATE TABLE kept (tbl VARCHAR(64), part VARCHAR(64), expr TEXT);
-- Queries whose result is equal before and after. {db} is the database.
CREATE TABLE same (id VARCHAR(40), query TEXT);
CREATE TABLE results (n INT AUTO_INCREMENT PRIMARY KEY, item VARCHAR(100), expected VARCHAR(100), actual VARCHAR(100), note VARCHAR(100));

INSERT INTO changed (tbl, col) VALUES
  ('xx_estate_user', 'estate_user_name'), ('xx_estate_user', 'estate_user_pid'), ('xx_estate_user', 'estate_user_birthday'),
  ('xx_estate_user', 'estate_user_addr'), ('xx_estate_user', 'estate_user_tel'), ('xx_estate_user', 'estate_user_job'),
  ('xx_estate_user', 'estate_user_contact'), ('xx_estate_user', 'estate_user_email'), ('xx_estate_user', 'estate_user_note'),
  ('xx_estate', 'estate_name'), ('xx_estate', 'estate_addr'), ('xx_estate', 'estate_tel'), ('xx_estate', 'estate_email'), ('xx_estate', 'estate_note'),
  ('xx_estate_room', 'estate_room_note'), ('xx_estate_rent', 'estate_rent_note'), ('xx_estate_rent', 'estate_rent_pet'),
  ('xx_accounting', 'accounting_title'), ('xx_accounting', 'accounting_who'),
  ('xx_case', 'case_content'), ('xx_case', 'case_from'), ('xx_case_schedule', 'case_schedule_content'), ('xx_case_schedule_reply', 'reply_content'),
  ('xx_estate_schedule', 'estate_schedule_content'), ('xx_estate_reply', 'estate_reply_content'),
  ('xx_income', 'income_content'), ('xx_income_schedule', 'income_schedule_content'), ('xx_income_schedule_reply', 'reply_content');
UPDATE changed SET expr = CONCAT('{t}.', col);
UPDATE changed SET expr = "IF(MONTH({t}.estate_user_birthday) = 0, '', SUBSTRING({t}.estate_user_birthday, 5))" WHERE col = 'estate_user_birthday';
INSERT INTO changed VALUES
  ('xx_estate_data_center', 'data_value', "IF({t}.data_name IN ('聯絡人', '聯絡電話'), {t}.data_value, '')"),
  ('xx_estate_rent', 'estate_rent_stop', "JSON_VALUE({t}.estate_rent_stop, '$.estate_user_name')"),
  ('xx_case', 'case_title', "REGEXP_REPLACE({t}.case_title, '[0-9]', '')"),
  ('xx_case', 'case_people', "IF(JSON_TYPE({t}.case_people) <=> 'OBJECT', '', {t}.case_people)"),
  ('xx_case', 'case_people', "JSON_VALUE({t}.case_people, '$.rights')"),
  ('xx_case', 'case_people', "JSON_VALUE({t}.case_people, '$.obligation')"),
  ('xx_case', 'case_people', "JSON_VALUE({t}.case_people, '$.related')"),
  ('xx_accounting', 'accounting_code', "IF({t}.accounting_code LIKE '營收結轉-%', REGEXP_REPLACE({t}.accounting_code, '^營收結轉-(?:[0-9A-Za-z ]*-)*', ''), '')");
INSERT INTO changed
  SELECT t.tbl, c.col, CONCAT("REGEXP_REPLACE({t}.", c.col, ", '\\\\.[A-Za-z][A-Za-z0-9]{1,4}$', '')")
  FROM (SELECT 'xx_case_files_center' AS tbl UNION SELECT 'xx_estate_files_center' UNION SELECT 'xx_income_files_center') t
  JOIN (SELECT 'original_filename' AS col UNION SELECT 'description') c;

INSERT INTO kept VALUES
  ('xx_estate_user', 'birthday year', 'YEAR({t}.estate_user_birthday)'),
  ('xx_estate_data_center', 'data_value of other rows', "IF({t}.data_name IN ('聯絡人', '聯絡電話'), '', {t}.data_value)"),
  ('xx_estate_rent', 'estate_rent_stop other keys', "JSON_REMOVE({t}.estate_rent_stop, '$.estate_user_name')"),
  ('xx_case', 'case_people other keys', "JSON_REMOVE({t}.case_people, '$.rights', '$.obligation', '$.related')"),
  ('xx_case', 'case_title digits and marks', "REGEXP_REPLACE({t}.case_title, '[^-0-9#@]', '.')"),
  ('xx_accounting', 'other accounting_code', "IF({t}.accounting_code LIKE '營收結轉-%', '', {t}.accounting_code)");

-- Relations: rows with a match / rows without.
INSERT INTO same
  SELECT id, CONCAT('SELECT CONCAT(SUM(p.', pcol, ' IS NOT NULL), "/", SUM(p.', pcol, ' IS NULL)) FROM {db}.xx_', child,
                    ' c LEFT JOIN {db}.xx_', parent, ' p ON p.', pcol, ' = CAST(', ccol, ' AS UNSIGNED) WHERE ', cond)
  FROM (
    SELECT '' AS id, '' AS child, '' AS ccol, '' AS cond, '' AS parent, '' AS pcol
    UNION ALL VALUES
    ('DB-R040', 'accounting', 'c.accounting_col_sn', 'c.accounting_table = "case_schedule"', 'case_schedule', 'case_schedule_sn'),
    ('DB-R041', 'accounting', 'c.accounting_col_sn', 'c.accounting_table = "estate_rent"', 'estate_rent', 'estate_rent_id'),
    ('DB-R042', 'accounting', 'c.accounting_col_sn', 'c.accounting_table = "income_schedule"', 'income_schedule', 'income_schedule_sn'),
    ('DB-R043', 'accounting', 'c.accounting_col_sn', 'c.accounting_table = "estate_schedule"', 'estate_schedule', 'estate_schedule_id'),
    ('DB-R044', 'accounting', 'c.accounting_main_sn', 'c.accounting_main_col = "estate_id"', 'estate', 'estate_id'),
    ('DB-R045', 'accounting', 'c.accounting_main_sn', 'c.accounting_main_col = "case_sn"', 'case', 'case_sn'),
    ('DB-R046', 'accounting', 'c.accounting_main_sn', 'c.accounting_main_col = "income_sn"', 'income', 'income_sn'),
    ('DB-R050', 'accounting', 'c.accounting_uid', 'TRUE', 'users', 'uid'),
    ('DB-R052', 'accounting', 'SUBSTRING_INDEX(c.accounting_code, "-", 1)', 'c.accounting_code LIKE "%-electric"', 'estate_rent', 'estate_rent_id'),
    ('DB-R053', 'accounting', 'SUBSTRING_INDEX(c.accounting_tag, "-", 1)', 'c.accounting_tag LIKE "%-退租"', 'estate_rent', 'estate_rent_id'),
    ('DB-R064', 'estate_files_center', 'c.col_sn', 'c.col_name = "estate_id"', 'estate', 'estate_id'),
    ('DB-R065', 'estate_files_center', 'c.col_sn', 'c.col_name = "estate_rent_id"', 'estate_rent', 'estate_rent_id'),
    ('DB-R066', 'estate_files_center', 'c.col_sn', 'c.col_name = "estate_reply_id"', 'estate_reply', 'estate_reply_id'),
    ('DB-R067', 'estate_files_center', 'c.col_sn', 'c.col_name = "estate_room_id"', 'estate_room', 'estate_room_id'),
    ('DB-R068', 'estate_files_center', 'c.col_sn', 'c.col_name = "estate_schedule_id"', 'estate_schedule', 'estate_schedule_id'),
    ('DB-R069', 'estate_files_center', 'c.col_sn', 'c.col_name NOT LIKE "estate%"', 'estate', 'estate_id'),
    ('DB-R070', 'case_files_center', 'c.col_sn', 'c.col_name = "case_sn"', 'case', 'case_sn'),
    ('DB-R071', 'case_files_center', 'c.col_sn', 'c.col_name = "case_schedule_sn"', 'case_schedule', 'case_schedule_sn'),
    ('DB-R072', 'case_files_center', 'c.col_sn', 'c.col_name = "reply_sn"', 'case_schedule_reply', 'reply_sn'),
    ('DB-R073', 'income_files_center', 'c.col_sn', 'c.col_name = "income_schedule_sn"', 'income_schedule', 'income_schedule_sn'),
    ('DB-R074', 'income_files_center', 'c.col_sn', 'c.col_name = "reply_sn"', 'income_schedule_reply', 'reply_sn')
  ) r WHERE id <> '';
INSERT INTO same VALUES
  ('DB-R019', 'SELECT CONCAT(SUM(x), "/", SUM(NOT x)) FROM (SELECT EXISTS (SELECT 1 FROM {db}.xx_estate_data_center d WHERE d.col_name = s.estate_schedule_facility AND d.col_sn = s.estate_id) AS x FROM {db}.xx_estate_schedule s WHERE s.estate_schedule_facility <> "") q'),
  ('DB-R020', 'SELECT CONCAT((SELECT COUNT(*) FROM {db}.xx_users u JOIN {db}.xx_estate e ON FIND_IN_SET(e.estate_id, REPLACE(u.actkey, ";", ","))), "/", (SELECT SUM(1 + CHAR_LENGTH(actkey) - CHAR_LENGTH(REPLACE(actkey, ";", ""))) FROM {db}.xx_users WHERE actkey <> ""))'),
  ('DB-R047', 'SELECT CONCAT(SUM(r.estate_id = a.accounting_main_sn), "/", SUM(r.estate_id <> a.accounting_main_sn)) FROM {db}.xx_accounting a JOIN {db}.xx_estate_rent t ON t.estate_rent_id = CAST(a.accounting_col_sn AS UNSIGNED) JOIN {db}.xx_estate_room r USING (estate_room_id) WHERE a.accounting_table = "estate_rent"'),
  ('DB-R048', 'SELECT CONCAT(SUM(s.estate_id = a.accounting_main_sn), "/", SUM(s.estate_id <> a.accounting_main_sn)) FROM {db}.xx_accounting a JOIN {db}.xx_estate_schedule s ON s.estate_schedule_id = CAST(a.accounting_col_sn AS UNSIGNED) WHERE a.accounting_table = "estate_schedule"'),
  ('DB-R049', 'SELECT CONCAT(SUM(x), "/", SUM(NOT x)) FROM (SELECT a.accounting_tid IN (SELECT accounting_title_id FROM {db}.xx_accounting_title) AS x FROM {db}.xx_accounting a WHERE a.accounting_tid <> 0) q'),
  ('DB-R051', 'SELECT CONCAT(SUM(x), "/", SUM(NOT x)) FROM (SELECT EXISTS (SELECT 1 FROM {db}.xx_case k WHERE k.case_id <> "" AND LOCATE(CONCAT("營收結轉-", k.case_id, "-"), a.accounting_code) = 1) AS x FROM {db}.xx_accounting a WHERE a.accounting_code LIKE "營收結轉-%") q'),
  ('DB-Q024', 'SELECT COUNT(*) FROM {db}.xx_accounting WHERE accounting_date = 0'),
  ('DB-Q025', 'SELECT COUNT(*) FROM {db}.xx_case WHERE case_create_date = 0'),
  ('DB-Q026', 'SELECT COUNT(*) FROM {db}.xx_income WHERE income_create_date = 0'),
  ('DB-Q027', 'SELECT COUNT(*) FROM {db}.xx_estate_schedule WHERE estate_schedule_date = 0'),
  ('DB-Q028', 'SELECT CONCAT(SUM(estate_rent_early = 0), "/", SUM(estate_rent_early IS NULL)) FROM {db}.xx_estate_rent'),
  ('DB-Q029', 'SELECT COUNT(*) FROM {db}.xx_estate_user WHERE estate_user_birthday = 0'),
  ('DB-Q034', 'SELECT CONCAT(SUM(estate_user_tel REGEXP "^09[0-9]{8}$"), "/", SUM(estate_user_tel LIKE "%-%"), "/", SUM(estate_user_tel = "")) FROM {db}.xx_estate_user'),
  ('DB-Q035', 'SELECT COUNT(*) FROM {db}.xx_estate_user WHERE BINARY estate_user_pid NOT REGEXP "^[A-Z][12][0-9]{8}$"'),
  ('DB-Q035 lower case', 'SELECT COUNT(*) FROM {db}.xx_estate_user WHERE BINARY estate_user_pid REGEXP "[a-z]"'),
  ('DB-Q035 outer spaces', 'SELECT COUNT(*) FROM {db}.xx_estate_user WHERE estate_user_pid REGEXP "^[[:space:]]|[[:space:]]$"'),
  ('DB-Q036', 'SELECT CONCAT(COUNT(*), "/", SUM(n)) FROM (SELECT COUNT(*) AS n FROM {db}.xx_estate_user WHERE estate_user_pid <> "" GROUP BY estate_user_pid HAVING n > 1) q'),
  ('DB-Q036 with name', 'SELECT CONCAT(COUNT(*), "/", SUM(n)) FROM (SELECT COUNT(*) AS n FROM {db}.xx_estate_user WHERE estate_user_pid <> "" GROUP BY estate_user_name, estate_user_pid HAVING n > 1) q'),
  ('DB-Q037', 'SELECT COUNT(*) FROM {db}.xx_estate_user WHERE estate_user_email <> "" AND estate_user_email NOT REGEXP "^[^@ ]+@[^@ ]+[.][^@ ]+$"'),
  ('DB-Q042', 'SELECT CONCAT_WS("/", SUM(accounting_title REGEXP "^[[:space:]]|[[:space:]]$"), SUM(LOCATE(CHAR(13), accounting_title) > 0), SUM(LOCATE(CHAR(9), accounting_title) > 0), SUM(accounting_title REGEXP "<[a-z/][^>]*>"), SUM(accounting_title LIKE "%&nbsp;%")) FROM {db}.xx_accounting'),
  ('DB-Q048', 'SELECT COUNT(*) FROM {db}.xx_accounting WHERE accounting_who REGEXP "^[[:space:]]|[[:space:]]$"'),
  ('DB-Q051', 'SELECT CONCAT_WS("/", (SELECT COUNT(*) FROM {db}.xx_case_mem_link WHERE case_mem_level + 0 = 0), (SELECT COUNT(*) FROM {db}.xx_income_mem_link WHERE income_mem_level + 0 = 0), (SELECT COUNT(*) FROM {db}.xx_case_mem_link_old WHERE case_mem_level + 0 = 0))'),
  ('DB-Q052', 'SELECT GROUP_CONCAT(n ORDER BY v SEPARATOR "/") FROM (SELECT estate_rent_continue + 0 AS v, COUNT(*) AS n FROM {db}.xx_estate_rent GROUP BY v) q'),
  ('DB-Q053', 'SELECT COUNT(*) FROM {db}.xx_estate WHERE estate_facility = "null"'),
  ('DB-Q059', 'SELECT CONCAT(SUM(CHAR_LENGTH(d) = 10), "/", SUM(CHAR_LENGTH(d) = 19)) FROM (SELECT JSON_VALUE(estate_rent_stop, "$.date") AS d FROM {db}.xx_estate_rent WHERE estate_rent_stop <> "") q'),
  ('DB-Q061', 'SELECT CONCAT(COUNT(DISTINCT p), "/", SUM(p = "")) FROM (SELECT REGEXP_REPLACE(REGEXP_REPLACE(case_id, "[0-9]", "9"), "[A-Za-z]", "A") AS p FROM {db}.xx_case) q'),
  ('JSON_VALID case_people', 'SELECT CONCAT(SUM(JSON_VALID(case_people)), "/", SUM(case_people = "")) FROM {db}.xx_case'),
  ('JSON_VALID estate_rent_stop', 'SELECT CONCAT(SUM(JSON_VALID(estate_rent_stop)), "/", SUM(estate_rent_stop = "")) FROM {db}.xx_estate_rent');

DELIMITER //
CREATE OR REPLACE PROCEDURE run_checks(target VARCHAR(64))
BEGIN
  CREATE OR REPLACE TEMPORARY TABLE pairs AS -- each table joined with its original, b before and a after
    SELECT table_name AS tbl, CONCAT('deid_work.', table_name, ' b JOIN ', target, '.', table_name, ' a ON ',
      GROUP_CONCAT('a.', column_name, ' = b.', column_name SEPARATOR ' AND ')) AS pair
    FROM information_schema.key_column_usage WHERE table_schema = 'deid_work' AND table_name LIKE 'xx\_%' AND constraint_name = 'PRIMARY' GROUP BY table_name;

  FOR x IN (SELECT * FROM changed JOIN pairs USING (tbl) ORDER BY tbl, col) DO
    EXECUTE IMMEDIATE CONCAT('INSERT INTO results (item, expected, actual, note) SELECT "', x.tbl, '.', x.col, ' unchanged", 0, COALESCE(SUM(has_text AND same_), 0),
        CONCAT(COALESCE(SUM(v <> ""), 0), " not empty, ", COALESCE(SUM(v <> "" AND NOT has_text), 0), " without text") FROM (
        SELECT v, BINARY v = BINARY w AS same_, REGEXP_REPLACE(v, "</?[A-Za-z][A-Za-z0-9:]*(?:\\\\s[^<>]*)?/?>|&nbsp;", "") REGEXP "[\\\\p{L}\\\\p{N}]" AS has_text
        FROM (SELECT ', REPLACE(x.expr, '{t}', 'b'), ' AS v, ', REPLACE(x.expr, '{t}', 'a'), ' AS w FROM ', x.pair, ') p) q');
    -- Length, spaces, line breaks and tags stay where they were.
    IF x.expr = CONCAT('{t}.', x.col) THEN
      EXECUTE IMMEDIATE CONCAT('INSERT INTO results (item, expected, actual) SELECT "', x.tbl, '.', x.col, ' shape changed", 0, COUNT(*) FROM ', x.pair, ' WHERE CHAR_LENGTH(a.', x.col, ') <> CHAR_LENGTH(b.', x.col, ') OR REGEXP_REPLACE(a.', x.col, ', "[^<>[:space:]]", "") <> REGEXP_REPLACE(b.', x.col, ', "[^<>[:space:]]", "")');
    END IF;
  END FOR;

  FOR x IN (SELECT * FROM kept JOIN pairs USING (tbl)) DO
    EXECUTE IMMEDIATE CONCAT('INSERT INTO results (item, expected, actual) SELECT "', x.tbl, ' ', x.part, ' changed", 0, COUNT(*) FROM ', x.pair,
      ' WHERE NOT (BINARY ', REPLACE(x.expr, '{t}', 'a'), ' <=> BINARY ', REPLACE(x.expr, '{t}', 'b'), ')');
  END FOR;

  -- Every other column of every table, and the rows themselves, stay.
  FOR x IN (SELECT tbl, pair, GROUP_CONCAT('NOT (BINARY a.', column_name, ' <=> BINARY b.', column_name, ')' SEPARATOR ' OR ') AS differs
            FROM pairs JOIN information_schema.columns ON table_schema = 'deid_work' AND table_name = tbl
            WHERE (tbl, column_name) NOT IN (SELECT tbl, col FROM changed) GROUP BY tbl, pair) DO
    EXECUTE IMMEDIATE CONCAT('INSERT INTO results (item, expected, actual) SELECT "', x.tbl, ' other columns changed", 0, COUNT(*) FROM ', x.pair, ' WHERE ', x.differs);
    EXECUTE IMMEDIATE CONCAT('INSERT INTO results (item, expected, actual) SELECT "', x.tbl, ' rows", (SELECT COUNT(*) FROM deid_work.', x.tbl, '), (SELECT COUNT(*) FROM ', target, '.', x.tbl, ')');
  END FOR;

  FOR x IN (SELECT id, query FROM same ORDER BY id) DO
    EXECUTE IMMEDIATE CONCAT('INSERT INTO results (item, expected, actual) SELECT "', x.id, '", (', REPLACE(x.query, '{db}', 'deid_work'), '), (', REPLACE(x.query, '{db}', target), ')');
  END FOR;
END//
DELIMITER ;

CALL run_checks(@target);
SELECT IF(expected <=> actual, 'ok', 'FAILED') AS result, item, expected, actual, note FROM results ORDER BY expected <=> actual, n;
SELECT COUNT(*), SUM(NOT (expected <=> actual)) INTO @checks, @failed FROM results;
SELECT IF(@failed = 0, 'PASSED', 'FAILED') AS result, @checks AS checks, @failed AS failed;
-- After a failure deid_work stays, to look into it. Drop it afterwards.
EXECUTE IMMEDIATE IF(@failed = 0, 'DROP DATABASE deid_work', 'DO 0');
