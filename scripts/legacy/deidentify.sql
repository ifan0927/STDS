-- De-identifies the business tables of the legacy database (STDS #62).
--
-- RUN THIS ONLY ON A RESTORED COPY, NEVER ON THE LIVE DATABASE.
-- The tables are MyISAM: there are no transactions and nothing here can be
-- undone. If it stops part-way, import the dump again, run
-- `DROP DATABASE deid_work`, and start over.
--
--   mysql --default-character-set=utf8mb4 -u root -p COPY < deidentify.sql
--   mysql --default-character-set=utf8mb4 -u root -p COPY < deidentify-check.sql
--
-- It first copies the original tables to the database deid_work, which the
-- check compares with and then drops. Export only COPY, never deid_work.
-- CREATE DATABASE fails when deid_work exists, so a second run by mistake
-- stops before it changes anything.
--
-- Personal values become fake ones of the same length and kind of
-- characters (fake). Free text is masked (mask). Equal originals get equal
-- fakes in every table. The fakes depend on a random salt that lives only in
-- this session, so DB-R022 (an ID of the legacy inventory) has to be handled
-- in this same run.

SET NAMES utf8mb4;
-- The data has zero dates and invalid enum values that strict mode refuses.
SET SESSION sql_mode = 'NO_ENGINE_SUBSTITUTION';
SET @deid_salt = SHA2(CONCAT_WS('|', UUID(), RAND(), RAND(), NOW(6), CONNECTION_ID(), UUID()), 512);

CREATE DATABASE deid_work CHARACTER SET utf8 COLLATE utf8_general_ci;

DELIMITER //

CREATE PROCEDURE deid_work.snapshot(source VARCHAR(64))
BEGIN
  FOR t IN (SELECT table_name AS name FROM information_schema.tables WHERE table_schema = source
            AND table_name REGEXP '^xx_((accounting|case|estate|income)(_|$)|users$)') DO
    EXECUTE IMMEDIATE CONCAT('CREATE TABLE deid_work.`', t.name, '` LIKE `', source, '`.`', t.name, '`');
    EXECUTE IMMEDIATE CONCAT('INSERT INTO deid_work.`', t.name, '` SELECT * FROM `', source, '`.`', t.name, '`');
  END FOR;
END//

-- mask hides letters and digits: ASCII ones become *, others ○. Spaces, line
-- breaks, punctuation, HTML tags and &nbsp; stay. keep_digits keeps digits.
-- Something in angle brackets that is not shaped like a tag, such as
-- <name@example.com>, is text.
CREATE FUNCTION deid_work.mask(v MEDIUMTEXT CHARSET utf8, keep_digits BOOL) RETURNS MEDIUMTEXT CHARSET utf8
DETERMINISTIC NO SQL
BEGIN
  DECLARE skip VARCHAR(100) DEFAULT '(?:</?[A-Za-z][A-Za-z0-9:]*(?:\\s[^<>]*)?/?>|&nbsp;)(*SKIP)(*FAIL)|';
  SET v = REGEXP_REPLACE(v, CONCAT(skip, IF(keep_digits, '[A-Za-z]', '[A-Za-z0-9]')), '*');
  RETURN REGEXP_REPLACE(v, CONCAT(skip, IF(keep_digits, '[\\p{L}\\p{M}]', '[\\p{L}\\p{M}\\p{N}]')), '○');
END//

-- mask_file masks a file name and keeps its extension.
CREATE FUNCTION deid_work.mask_file(v MEDIUMTEXT CHARSET utf8) RETURNS MEDIUMTEXT CHARSET utf8
DETERMINISTIC NO SQL
BEGIN
  DECLARE ext VARCHAR(10) CHARSET utf8 DEFAULT REGEXP_SUBSTR(v, '\\.[A-Za-z][A-Za-z0-9]{1,4}$');
  RETURN CONCAT(deid_work.mask(LEFT(v, CHAR_LENGTH(v) - CHAR_LENGTH(ext)), FALSE), ext);
END//

-- fake replaces every digit, letter and Chinese character by another of the
-- same kind, never by itself, so a malformed value stays malformed. The
-- choice depends on the value without its punctuation, spaces and case:
-- 0912-345-678 and 0912345678 get the same digits.
-- Kept, in values longer than 4 characters: the start of a number that
-- begins with 0 (09, 02), and the second character of an ID number (kind
-- 'pid'). Kind 'addr' keeps the words an address is built from.
CREATE FUNCTION deid_work.fake(v MEDIUMTEXT CHARSET utf8, kind VARCHAR(4)) RETURNS MEDIUMTEXT CHARSET utf8
DETERMINISTIC NO SQL
BEGIN
  DECLARE pool VARCHAR(255) CHARSET utf8 DEFAULT '安柏辰承恩宇翔冠廷宏偉志明俊傑家豪建成國華文雄金龍春生秋月美玲淑芬雅婷怡君佳穎詩涵欣妤子晴雨桐思齊品睿柔萱若曦靜香玉蘭梅竹菊松青山海川江河湖星光晨曉東西南北中正平和信義仁愛忠孝禮智勇林陳黃張李王吳劉蔡楊許鄭謝郭洪邱曾廖賴徐周葉蘇莊呂何羅高蕭潘簡朱鍾彭游詹胡施沈余趙盧梁顏柯翁魏孫戴范方宋鄧杜傅侯曹溫薛丁馬蔣唐卓藍馮姚石董紀歐程連古汪湯姜田康鄒白涂尤巫韓龔嚴袁黎';
  DECLARE seed, result MEDIUMTEXT CHARSET utf8 DEFAULT '';
  DECLARE c, previous CHAR(1) CHARSET utf8 DEFAULT '';
  DECLARE i, n, a, kept INT DEFAULT 0; -- n: characters replaced or kept on purpose so far
  DECLARE r BIGINT;
  IF v IS NULL THEN RETURN NULL; END IF;
  SET seed = UPPER(REGEXP_REPLACE(v, '[^\\p{L}\\p{N}]', ''));
  WHILE i < CHAR_LENGTH(v) DO
    SET i = i + 1, c = SUBSTRING(v, i, 1), a = ASCII(c);
    IF c NOT REGEXP '[\\p{L}\\p{N}]' THEN
      SET result = CONCAT(result, SUBSTRING(v, i, 1)), kept = 0, previous = '';
    ELSE
      SET n = n + 1, r = CONV(LEFT(SHA2(CONCAT_WS('|', @deid_salt, n, seed), 256), 12), 16, 10);
      IF a BETWEEN 48 AND 57 THEN
        -- kept: 1 right after a leading 0, so that the next digit stays too.
        IF CHAR_LENGTH(seed) > 4 AND (kept = 1 OR (c = '0' AND previous NOT REGEXP '[0-9]') OR (kind = 'pid' AND n = 2)) THEN
          SET kept = IF(kept = 0 AND c = '0' AND previous NOT REGEXP '[0-9]', 1, 0);
        ELSEIF previous NOT REGEXP '[0-9]' AND c <> '0' THEN
          SET kept = 0, c = 1 + (a - 48 + r % 8) % 9; -- a number never starts with a new 0
        ELSE
          SET kept = 0, c = (a - 48 + 1 + r % 9) % 10;
        END IF;
      ELSEIF a BETWEEN 65 AND 90 THEN
        SET kept = 0, c = CHAR(65 + (a - 65 + 1 + r % 25) % 26);
      ELSEIF a BETWEEN 97 AND 122 THEN
        SET kept = 0, c = CHAR(97 + (a - 97 + 1 + r % 25) % 26);
      ELSEIF kind = 'addr' AND LOCATE(c, '縣市鄉鎮區村里鄰路街段巷弄號樓之') > 0 THEN
        SET kept = 0;
      ELSE
        SET kept = 0, r = r % (CHAR_LENGTH(pool) - 1);
        SET c = IF(SUBSTRING(pool, r + 1, 1) = c, SUBSTRING(pool, r + 2, 1), SUBSTRING(pool, r + 1, 1));
      END IF;
      SET result = CONCAT(result, c), previous = c;
    END IF;
  END WHILE;
  RETURN result;
END//

-- fake_day keeps the year and changes the month and day. Zero parts stay.
CREATE FUNCTION deid_work.fake_day(d DATE) RETURNS DATE
DETERMINISTIC NO SQL
BEGIN
  DECLARE h CHAR(64) DEFAULT SHA2(CONCAT_WS('|', @deid_salt, d), 256);
  DECLARE m, day_ INT;
  SET m = IF(MONTH(d) = 0, 0, 1 + CONV(LEFT(h, 8), 16, 10) % 12);
  SET day_ = IF(DAY(d) = 0, 0, 1 + CONV(RIGHT(h, 8), 16, 10) % 27);
  IF day_ > 0 AND day_ >= DAY(d) THEN SET day_ = day_ + 1; END IF; -- never the same day
  RETURN CONCAT_WS('-', LPAD(YEAR(d), 4, '0'), LPAD(m, 2, '0'), LPAD(day_, 2, '0'));
END//

DELIMITER ;

CALL deid_work.snapshot(DATABASE());

-- People and places.
UPDATE xx_estate_user SET
  estate_user_name     = deid_work.fake(estate_user_name, ''),
  estate_user_pid      = deid_work.fake(estate_user_pid, 'pid'),
  estate_user_birthday = deid_work.fake_day(estate_user_birthday),
  estate_user_addr     = deid_work.fake(estate_user_addr, 'addr'),
  estate_user_tel      = deid_work.fake(estate_user_tel, ''),
  estate_user_job      = deid_work.fake(estate_user_job, ''),
  estate_user_contact  = deid_work.fake(estate_user_contact, ''),
  estate_user_email    = deid_work.fake(estate_user_email, ''),
  estate_user_note     = deid_work.mask(estate_user_note, FALSE);

UPDATE xx_estate SET
  estate_name  = deid_work.fake(estate_name, ''),
  estate_addr  = deid_work.fake(estate_addr, 'addr'),
  estate_tel   = deid_work.fake(estate_tel, ''), -- DB-R022
  estate_email = deid_work.mask(estate_email, FALSE),
  estate_note  = deid_work.mask(estate_note, FALSE);

UPDATE xx_estate_data_center SET data_value = deid_work.fake(data_value, '')
WHERE data_name IN ('聯絡人', '聯絡電話');

UPDATE xx_estate_room SET estate_room_note = deid_work.mask(estate_room_note, FALSE);

-- estate_rent_stop is JSON or empty; only the tenant's name in it changes.
UPDATE xx_estate_rent SET
  estate_rent_note = deid_work.mask(estate_rent_note, FALSE),
  estate_rent_pet  = deid_work.mask(estate_rent_pet, FALSE),
  estate_rent_stop = CASE
    WHEN JSON_TYPE(estate_rent_stop) <=> 'OBJECT' THEN JSON_COMPACT(JSON_REPLACE(estate_rent_stop,
      '$.estate_user_name', deid_work.fake(JSON_VALUE(estate_rent_stop, '$.estate_user_name'), '')))
    ELSE deid_work.mask(estate_rent_stop, FALSE) END;

-- The carried-over code is 營收結轉-{case_id}-{name}@{subject}. case_id has
-- dashes itself, so it is looked up in xx_case; when no case has it, the
-- leading groups of digits are kept. Other codes hold no names.
UPDATE xx_accounting a SET
  a.accounting_title = deid_work.mask(a.accounting_title, FALSE),
  a.accounting_who   = deid_work.mask(a.accounting_who, FALSE);
UPDATE xx_accounting a JOIN (
  SELECT x.accounting_id, COALESCE(
    (SELECT MAX(CHAR_LENGTH(c.case_id)) FROM xx_case c
     WHERE c.case_id <> '' AND LOCATE(CONCAT('營收結轉-', c.case_id, '-'), x.accounting_code) = 1) + CHAR_LENGTH('營收結轉--'),
    CHAR_LENGTH(REGEXP_SUBSTR(x.accounting_code, '^營收結轉-(?:[0-9 ]*-)*'))) AS n
  FROM xx_accounting x WHERE x.accounting_code LIKE '營收結轉-%'
) p ON p.accounting_id = a.accounting_id
SET a.accounting_code = CONCAT(LEFT(a.accounting_code, p.n), deid_work.mask(SUBSTRING(a.accounting_code, p.n + 1), FALSE));

-- case_people is {"rights", "obligation", "related"}, all names.
UPDATE xx_case SET
  case_title   = deid_work.mask(case_title, TRUE),
  case_content = deid_work.mask(case_content, FALSE),
  case_from    = deid_work.mask(case_from, FALSE),
  case_people  = CASE
    WHEN JSON_TYPE(case_people) <=> 'OBJECT' THEN JSON_COMPACT(JSON_REPLACE(case_people,
      '$.rights', deid_work.fake(JSON_VALUE(case_people, '$.rights'), ''),
      '$.obligation', deid_work.fake(JSON_VALUE(case_people, '$.obligation'), ''),
      '$.related', deid_work.fake(JSON_VALUE(case_people, '$.related'), '')))
    ELSE deid_work.mask(case_people, FALSE) END;

-- Contents and notes.
UPDATE xx_case_schedule SET case_schedule_content = deid_work.mask(case_schedule_content, FALSE);
UPDATE xx_case_schedule_reply SET reply_content = deid_work.mask(reply_content, FALSE);
UPDATE xx_estate_schedule SET estate_schedule_content = deid_work.mask(estate_schedule_content, FALSE);
UPDATE xx_estate_reply SET estate_reply_content = deid_work.mask(estate_reply_content, FALSE);
UPDATE xx_income SET income_content = deid_work.mask(income_content, FALSE);
UPDATE xx_income_schedule SET income_schedule_content = deid_work.mask(income_schedule_content, FALSE);
UPDATE xx_income_schedule_reply SET reply_content = deid_work.mask(reply_content, FALSE);

-- Uploaded files: file_name is a generated name and stays.
UPDATE xx_case_files_center SET original_filename = deid_work.mask_file(original_filename), description = deid_work.mask_file(description);
UPDATE xx_estate_files_center SET original_filename = deid_work.mask_file(original_filename), description = deid_work.mask_file(description);
UPDATE xx_income_files_center SET original_filename = deid_work.mask_file(original_filename), description = deid_work.mask_file(description);

SET @deid_salt = NULL;
