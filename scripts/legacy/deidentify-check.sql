-- Checks what deidentify.sql did, against the original tables it copied to
-- deid_work, then drops deid_work when everything passed. Prints counts
-- only, never values. Run it on the same database, right after
-- deidentify.sql. DB-R and DB-Q are the IDs of the legacy inventory.

SET NAMES utf8mb4;
SET SESSION sql_mode = 'NO_ENGINE_SUBSTITUTION';
SET SESSION group_concat_max_len = 1000000;
SET @target = CONCAT('`', DATABASE(), '`');
USE deid_work;

DROP TABLE IF EXISTS business, changed, cleared, kept, same, results;
CREATE TABLE business AS SELECT mid FROM xx_modules WHERE dirname IN ('estate', 'case', 'income', 'accounting');
-- Personal values: expr of no row may be equal before and after, unless it
-- has no letter or digit outside HTML tags. {t} is the table. Columns
-- without an expr are in cleared.
CREATE TABLE changed (tbl VARCHAR(64), col VARCHAR(64), expr TEXT);
-- No row may match left_over afterwards. Settings are judged here without
-- cleared_settings, so that a gap in it shows.
CREATE TABLE cleared (tbl VARCHAR(64), part VARCHAR(64), left_over TEXT);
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
INSERT INTO changed (tbl, col) VALUES ('xx_users', 'name'), ('xx_users', 'email'), ('xx_users', 'user_yim'),
  ('xx_case_mems', 'case_mem_unit'), ('xx_estate_mems', 'estate_mem_unit'), ('xx_income_mems', 'income_mem_unit');
UPDATE changed SET expr = CONCAT('{t}.', col);
INSERT INTO changed (tbl, col) VALUES ('xx_config', 'conf_value'), ('xx_newblocks', 'content'), ('xx_newblocks', 'title'), ('xx_groups', 'description'),
  ('xx_users', 'pass'), ('xx_users', 'last_login'), ('xx_users', 'user_avatar'), ('xx_users', 'url'), ('xx_users', 'user_icq'), ('xx_users', 'user_from'),
  ('xx_users', 'user_aim'), ('xx_users', 'user_msnm'), ('xx_users', 'user_occ'), ('xx_users', 'user_intrest'), ('xx_users', 'user_sig'), ('xx_users', 'bio');
INSERT INTO cleared VALUES
  ('xx_users', 'pass', 'pass <> ""'),
  ('xx_users', 'personal columns', 'CONCAT_WS("", url, user_icq, user_from, user_aim, user_msnm, user_occ, user_intrest, user_sig, bio) <> "" OR last_login <> 0 OR user_avatar <> "blank.gif"'),
  ('xx_newblocks', 'content', 'content <> ""'),
  ('xx_config', 'keys and mail settings', 'conf_modid NOT IN (SELECT mid FROM business) AND ((conf_modid = 0 AND conf_catid = 6) OR (conf_name REGEXP "secret|token|key|pass" AND conf_name NOT REGEXP "keyword|bypass" AND conf_valuetype <> "int")) AND conf_value NOT IN ("", "mail", \'a:1:{i:0;s:0:"";}\')'),
  ('xx_config', 'typed text of other modules', 'conf_modid > 0 AND conf_modid NOT IN (SELECT mid FROM business) AND conf_formtype IN ("textbox", "textarea", "password", "hidden") AND conf_valuetype <> "int" AND conf_value NOT IN ("", "mail", \'a:1:{i:0;s:0:"";}\')'),
  ('xx_config', 'email addresses', 'conf_modid NOT IN (SELECT mid FROM business) AND (REGEXP_REPLACE(conf_value, "(?<![A-Za-z0-9._+-])x@x(?![A-Za-z0-9._+-])", "") REGEXP "[A-Za-z0-9._+-]@[A-Za-z0-9]" OR (conf_valuetype = "array" AND conf_value LIKE "%@%"))'),
  ('xx_groups', 'email addresses', 'REGEXP_REPLACE(description, "(?<![A-Za-z0-9._+-])x@x(?![A-Za-z0-9._+-])", "") REGEXP "[A-Za-z0-9._+-]@[A-Za-z0-9]"'),
  ('xx_newblocks', 'email addresses', 'REGEXP_REPLACE(title, "(?<![A-Za-z0-9._+-])x@x(?![A-Za-z0-9._+-])", "") REGEXP "[A-Za-z0-9._+-]@[A-Za-z0-9]"');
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
  ('xx_config', 'settings of business modules', "IF({t}.conf_modid IN (SELECT mid FROM business), {t}.conf_value, '')"),
  ('xx_groups', 'rest of description', "REGEXP_REPLACE({t}.description, '[A-Za-z0-9._+-]+@[A-Za-z0-9._+-]+', '')"),
  ('xx_newblocks', 'rest of title', "REGEXP_REPLACE({t}.title, '[A-Za-z0-9._+-]+@[A-Za-z0-9._+-]+', '')"),
  ('xx_config', 'other settings', "IF({t}.conf_id IN (SELECT conf_id FROM cleared_settings), '', IF({t}.conf_valuetype = 'array', {t}.conf_value, REGEXP_REPLACE({t}.conf_value, '[A-Za-z0-9._+-]+@[A-Za-z0-9._+-]+', '')))"),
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
    ('DB-R009', 'estate', 'c.estate_uid', 'TRUE', 'users', 'uid'),
    ('DB-R010', 'estate_mem_link', 'c.estate_id', 'TRUE', 'estate', 'estate_id'),
    ('DB-R011', 'estate_mem_link', 'c.estate_mem_uid', 'TRUE', 'users', 'uid'),
    ('DB-R012', 'estate_mems', 'c.estate_mem_uid', 'TRUE', 'users', 'uid'),
    ('DB-R013', 'estate_schedule', 'c.estate_schedule_uid', 'TRUE', 'users', 'uid'),
    ('DB-R014', 'estate_schedule', 'c.estate_schedule_assist', 'c.estate_schedule_assist > 0', 'users', 'uid'),
    ('DB-R015', 'estate_reply', 'c.estate_reply_uid', 'TRUE', 'users', 'uid'),
    ('DB-R016', 'estate_electric', 'c.estate_electric_uid', 'TRUE', 'users', 'uid'),
    ('DB-R076', 'groups_users_link', 'c.uid', 'TRUE', 'users', 'uid'),
    ('DB-R077', 'groups_users_link', 'c.groupid', 'TRUE', 'groups', 'groupid'),
    ('DB-R078', 'group_permission', 'c.gperm_groupid', 'TRUE', 'groups', 'groupid'),
    ('DB-R079', 'group_permission', 'c.gperm_modid', 'TRUE', 'modules', 'mid'),
    ('DB-R080', 'group_permission', 'c.gperm_itemid', 'c.gperm_name IN ("module_read", "module_admin")', 'modules', 'mid'),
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
  ('DB-R020', 'SELECT CONCAT(SUM(e.estate_id IS NOT NULL), "/", SUM(e.estate_id IS NULL)) FROM {db}.xx_users u JOIN seq_1_to_80 s ON s.seq <= 1 + CHAR_LENGTH(u.actkey) - CHAR_LENGTH(REPLACE(u.actkey, ";", "")) LEFT JOIN {db}.xx_estate e ON e.estate_id = CAST(SUBSTRING_INDEX(SUBSTRING_INDEX(u.actkey, ";", s.seq), ";", -1) AS UNSIGNED) WHERE u.actkey <> ""'),
  ('DB-R021', 'SELECT CONCAT(SUM(x), "/", SUM(NOT x)) FROM (SELECT FIND_IN_SET(e.estate_id, REPLACE(u.actkey, ";", ",")) > 0 AS x FROM {db}.xx_estate e JOIN {db}.xx_users u ON u.uid = e.estate_uid) q'),
  ('DB-R022', 'SELECT CONCAT(SUM(u.user_yim = e.estate_tel), "/", SUM(u.user_yim <> e.estate_tel)) FROM {db}.xx_estate e JOIN {db}.xx_users u ON u.uid = e.estate_uid'),
  ('DB-R023', 'SELECT COUNT(*) FROM {db}.xx_groups WHERE name = "業主"'),
  ('DB-R024', 'SELECT COUNT(*) FROM {db}.xx_groups WHERE name = "專案群組"'),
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

  FOR x IN (SELECT * FROM changed JOIN pairs USING (tbl) WHERE expr IS NOT NULL ORDER BY tbl, col) DO
    EXECUTE IMMEDIATE CONCAT('INSERT INTO results (item, expected, actual, note) SELECT "', x.tbl, '.', x.col, ' unchanged", 0, COALESCE(SUM(has_text AND same_), 0),
        CONCAT(COALESCE(SUM(v <> ""), 0), " not empty, ", COALESCE(SUM(v <> "" AND NOT has_text), 0), " without text") FROM (
        SELECT v, BINARY v = BINARY w AS same_, REGEXP_REPLACE(v, "</?[A-Za-z][A-Za-z0-9:]*(?:\\\\s[^<>]*)?/?>|&nbsp;", "") REGEXP "[\\\\p{L}\\\\p{N}]" AS has_text
        FROM (SELECT ', REPLACE(x.expr, '{t}', 'b'), ' AS v, ', REPLACE(x.expr, '{t}', 'a'), ' AS w FROM ', x.pair, ') p) q');
    -- Length, spaces, line breaks and tags stay where they were.
    IF x.expr = CONCAT('{t}.', x.col) THEN
      EXECUTE IMMEDIATE CONCAT('INSERT INTO results (item, expected, actual) SELECT "', x.tbl, '.', x.col, ' shape changed", 0, COUNT(*) FROM ', x.pair, ' WHERE CHAR_LENGTH(a.', x.col, ') <> CHAR_LENGTH(b.', x.col, ') OR REGEXP_REPLACE(a.', x.col, ', "[^<>[:space:]]", "") <> REGEXP_REPLACE(b.', x.col, ', "[^<>[:space:]]", "")');
    END IF;
  END FOR;

  FOR x IN (SELECT * FROM cleared) DO
    EXECUTE IMMEDIATE CONCAT('INSERT INTO results (item, expected, actual) SELECT "', x.tbl, ' ', x.part, ' left", 0, COUNT(*) FROM ', target, '.', x.tbl, ' WHERE ', x.left_over);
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
  END FOR;

  -- The comparisons above join on the primary key, so a row whose key changed
  -- would drop out of them. A table without a key compares its contents.
  FOR x IN (SELECT t.table_name AS tbl, pair, (SELECT GROUP_CONCAT('QUOTE(', column_name, ')') FROM information_schema.columns c WHERE c.table_schema = 'deid_work' AND c.table_name = t.table_name) AS cols
            FROM information_schema.tables t LEFT JOIN pairs ON tbl = t.table_name WHERE t.table_schema = 'deid_work' AND t.table_name LIKE 'xx\_%') DO
    SET @counted = IF(x.pair IS NULL, CONCAT('(SELECT CONCAT(COUNT(*), "/", COALESCE(SUM(CRC32(CONCAT_WS(",", ', x.cols, '))), 0)) FROM {db}.', x.tbl, ')'),
      CONCAT('CONCAT((SELECT COUNT(*) FROM {db}.', x.tbl, '), "/", (SELECT COUNT(*) FROM {pair}))'));
    EXECUTE IMMEDIATE CONCAT('INSERT INTO results (item, expected, actual) SELECT "', x.tbl, IF(x.pair IS NULL, ' rows/checksum", ', ' rows/same key", '),
      REPLACE(REPLACE(@counted, '{db}', 'deid_work'), '{pair}', CONCAT('deid_work.', x.tbl)), ', ', REPLACE(REPLACE(@counted, '{db}', target), '{pair}', COALESCE(x.pair, '')));
  END FOR;
  -- A member's name that was the same as the account's, byte for byte, still is.
  FOR x IN (SELECT 'case' AS t UNION SELECT 'estate' UNION SELECT 'income') DO
    EXECUTE IMMEDIATE REPLACE(REPLACE('INSERT INTO results (item, expected, actual) SELECT "xx_#_mems names like the account", COUNT(*), COALESCE(SUM(BINARY m.#_mem_unit = BINARY u.name), 0)
      FROM deid_work.xx_#_mems bm JOIN deid_work.xx_users bu ON bu.uid = bm.#_mem_uid AND BINARY bu.name = BINARY bm.#_mem_unit
      LEFT JOIN {db}.xx_#_mems m ON m.#_mem_uid = bm.#_mem_uid LEFT JOIN {db}.xx_users u ON u.uid = bu.uid', '#', x.t), '{db}', target);
  END FOR;
  INSERT INTO results (item, expected, actual) SELECT 'kept tables found', (SELECT COUNT(*) FROM keep_tables), COUNT(*)
    FROM information_schema.tables JOIN keep_tables ON name = table_name WHERE table_schema = REPLACE(target, '`', '');
  -- The kept tables once more, so that a slip in keep_tables shows.
  INSERT INTO results (item, expected, actual) SELECT 'tables kept or emptied by mistake', 0, COUNT(*)
    FROM information_schema.tables WHERE table_schema = REPLACE(target, '`', '') AND (table_name IN (SELECT name FROM keep_tables)) <> (table_name REGEXP
      '^xx_((accounting|case|estate|income)(_.*)?|users|modules|groups|groups_users_link|group_permission|config|configcategory|configoption|newblocks|block_module_link|tplset|tplfile|tplsource|tadtools_setup|tad_themes|tad_themes_blocks)$');
  SELECT CONCAT('INSERT INTO results (item, expected, actual) SELECT "rows in the ', COUNT(*), ' other tables", 0, ',
      GROUP_CONCAT('(SELECT COUNT(*) FROM ', target, '.`', table_name, '`)' SEPARATOR ' + ')) INTO @others
    FROM information_schema.tables WHERE table_schema = REPLACE(target, '`', '') AND table_type = 'BASE TABLE' AND table_name NOT IN (SELECT name FROM keep_tables);
  EXECUTE IMMEDIATE @others;

  FOR x IN (SELECT id, query FROM same ORDER BY id) DO
    EXECUTE IMMEDIATE CONCAT('INSERT INTO results (item, expected, actual) SELECT "', x.id, '", (', REPLACE(x.query, '{db}', 'deid_work'), '), (', REPLACE(x.query, '{db}', target), ')');
  END FOR;
END//
DELIMITER ;

CALL run_checks(@target);
SELECT IF(expected <=> actual, 'ok', 'FAILED') AS result, item, expected, actual, note FROM results ORDER BY expected <=> actual, n;
SELECT COUNT(*), SUM(NOT (expected <=> actual)) INTO @checks, @failed FROM results;
-- Raise the version with every change to the checks: the steps for running
-- this on the real copy accept no other.
SELECT IF(@failed = 0, 'PASSED', 'FAILED') AS result, @checks AS checks, @failed AS failed, 'check-v3' AS version;
-- After a failure deid_work stays, to look into it. Drop it afterwards.
EXECUTE IMMEDIATE IF(@failed = 0, 'DROP DATABASE deid_work', 'DO 0');
