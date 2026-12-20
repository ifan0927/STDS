-- Made-up rows for trying deidentify.sql on MariaDB 10.5: every special
-- structure and kind of dirty value it has to survive. No real data. Load
-- the structure-only export of the legacy database first
-- (inventory/ in the private repository stds_old):
--
--   docker run -d --name deid-test -e MARIADB_ROOT_PASSWORD=test mariadb:10.5
--   docker exec deid-test mysql -ptest -e 'CREATE DATABASE legacy CHARACTER SET utf8'
--   for f in SCHEMA.sql deidentify-testdata.sql deidentify.sql deidentify-check.sql; do
--     docker exec -i deid-test mysql -ptest --default-character-set=utf8mb4 -t legacy < $f || break
--   done

SET NAMES utf8mb4;
SET SESSION sql_mode = 'NO_ENGINE_SUBSTITUTION,NO_AUTO_VALUE_ON_ZERO';

-- Accounts (DB-R022: one pair of each kind), groups and settings.
INSERT INTO xx_users (uid, uname, name, email, url, user_avatar, user_from, user_sig, actkey, user_yim, user_msnm, pass, last_login, user_occ, bio, user_intrest, user_icq, user_aim) VALUES
  (0, 'acct_0', '', '', '', 'blank.gif', '', '', '', '', '', 'x', 0, '', '', '', '', ''),
  (1, 'acct_a', 'Amy 甲', 'amy@example.com', '', 'blank.gif', '', NULL, '', '', '', 'x', 1764384121, '', NULL, '', '', ''),
  (2, 'acct_b', '王小明', 'ming@example.com', 'http://x.example', 'avatars/x.png', '台北', '簽名', '1;6;99', 'K7-204', 'msn', 'y', 1, '工', '自介', '書', '12345', 'aim'),
  (3, 'acct_c', '', '', '', 'blank.gif', '', '', 'abc', '-', '', 'x', 0, '', '', '', '', ''), (4, 'acct_c', 'Jose', 'bad', '', 'blank.gif', '', '', '6;6', '7', '', 'x', 0, '', '', '', '', '');
INSERT INTO xx_groups (groupid, name, description, group_type) VALUES (1, '群組甲', '聯絡 a_@example.com 分機 12', 'x'), (4, '業主', NULL, ''), (5, '專案群組', '', '');
INSERT INTO xx_groups_users_link (linkid, groupid, uid) VALUES (1, 1, 1), (2, 1, 2), (3, 1, 999), (4, 1, 0);
INSERT INTO xx_modules (mid, name, dirname) VALUES (1, '系統', 'system'), (9, '消息', 'tadnews'), (24, '物業管理', 'estate');
INSERT INTO xx_group_permission (gperm_id, gperm_groupid, gperm_itemid, gperm_modid, gperm_name) VALUES (1, 1, 24, 1, 'module_read'), (2, 1, 7, 1, 'block_read');
INSERT INTO xx_config (conf_id, conf_modid, conf_catid, conf_name, conf_value, conf_formtype, conf_valuetype) VALUES
  (12, 9, 0, 'any_name', '王小明', 'textbox', 'text'), (13, 99, 0, 'module_removed', 'x', 'textarea', 'text'), (14, 9, 0, 'show_num', '10', 'textbox', 'int'), (15, 9, 0, 'use_key', '1', 'yesno', 'int'),
  (16, 24, 0, 'log_type', '修繕;a@b;清潔', 'textbox', 'text'), (20, 24, 0, 'sort_key', 'facility', 'textbox', 'text'), (17, 24, 0, 'mem_group', 'a:1:{i:0;s:1:"1";}', 'group_multi', 'array'), (19, 0, 7, 'ldap_manager_pass', 'x', 'password', 'text'), (18, 0, 2, 'bad_emails', 'a:1:{i:0;s:14:"a_@example.com";}', 'textarea', 'array');
INSERT INTO xx_config (conf_id, conf_modid, conf_catid, conf_name, conf_value, conf_valuetype) VALUES
  (1, 0, 1, 'sitename', '測試站', 'text'), (2, 0, 1, 'adminmail', 'boss@example.com', 'text'), (3, 0, 2, 'minpass', '8', 'int'), (4, 0, 3, 'meta_keywords', 'a, b', 'textarea'),
  (5, 0, 3, 'footer', '<b>聯絡 boss@example.com、a_@example.com、nobody@example.invalid</b>', 'textarea'), (6, 0, 6, 'mailmethod', 'smtp', 'text'), (7, 0, 6, 'smtphost', 'a:1:{i:0;s:9:"mail.test";}', 'array'),
  (8, 0, 6, 'smtppass', 'x', 'password'), (9, 0, 2, 'bad_emails', 'a:1:{i:0;s:10:"xoops.org$";}', 'array'), (10, 9, 0, 'google_secret', 'x', 'text'), (11, 9, 0, 'google_api_key', 'x', 'text');
INSERT INTO xx_newblocks (bid, title, content, block_type) VALUES (1, '公告 boss@example.com', '<p>王小明 0912345678</p>', 'C'), (2, '登入', '', 'S'),
  (3, CONCAT(REPEAT('長', 244), ' a@b.co End'), '', 'S'); -- as long as the column allows
INSERT INTO xx_tplsource (tpl_id, tpl_source) VALUES (1, '<div></div>');
-- Tables that must end up empty, with and without the prefix.
INSERT INTO xx_session (sess_id, sess_data) VALUES ('a', 'x'); INSERT INTO xx_tad_news (news_title) VALUES ('王小明'); INSERT INTO test_table (id) VALUES (1);
INSERT INTO xx_tad_themes_config2 (theme_id, name, type, value) VALUES (1, 'x_block', 'text', '{"content":"王小明 0912345678"}');

-- The same person twice, also with other spacing and case; malformed IDs.
INSERT INTO xx_estate_user (estate_user_id, estate_user_name, estate_user_birthday, estate_user_pid, estate_user_addr, estate_user_tel, estate_user_job, estate_user_contact, estate_user_email, estate_user_note) VALUES
  (1, '王小明', '1980-02-29', 'A123456789', '台北市中正區測試路1段2號3樓之4', '0912345678', '工', '王大明0987654321', 'ming@example.com', '<p>備註 ABC&nbsp;123</p>\r\n'),
  (2, '王小明', '1980-02-29', 'A123456789', '臺北市中正區測試路1段2號3樓之4', '0912-345-678', '工', '王大明 02-23456789', '12345', ''),
  (3, '王小明 ', '0000-00-00', 'a123456789', '', '02-23456789', '無', '', 'ming@', '<王小明> a < b'),
  (4, 'Tom test', '0091-05-03', '未寫', '高雄市', '', '', '無', '', '-'),
  (5, '李#1', '2025-12-31', ' B200000000', 'x', '無', 'IT', '0', '', '<br />'),
  (6, '陳', '1990-00-00', '未寫', '12號', '0', ' 工程師', '09', '', ''),
  (7, '林美', '1990-01-01', '', '', '9123456789', '', '', '', ''),
  (8, '周一', '1991-01-01', 'C212345678', '', '', '', '', '', ''), (9, '周二', '1992-05-00', 'D187654321', '', '', '', '', '', '');
-- Short IDs: different ones have to stay different (DB-Q036).
INSERT INTO xx_estate_user (estate_user_id, estate_user_name, estate_user_pid) SELECT 100 + seq, '測試', SUBSTRING('ABCDEFGHabxyz0123456789無未有王ㄅＡａあ', seq, 1) FROM seq_1_to_31;
INSERT INTO xx_estate_user (estate_user_id, estate_user_name, estate_user_pid) VALUES (201, '測試', '01'), (202, '測試', '10'), (203, '測試', '99'), (204, '測試', 'A1'), (205, '測試', 'a1'), (206, '測試', 'a 2'), (207, '測試', '1A'),
  (208, '測試', '未填'), (209, '測試', '王明'), (210, '測試', '王小明'), (211, '測試', '012'), (212, '測試', '1234'), (213, '測試', 'AB-12'), (214, '測試', '未提供1'), (215, '測試', '00000'), (216, '測試', '00001'), (217, '測試', '12345678');

INSERT INTO xx_estate (estate_id, estate_title, estate_uid, estate_addr, estate_tel, estate_name, estate_email, estate_note, estate_facility, electric_money, electric_month) VALUES
  (1, '測試大樓', 2, ' 台北市測試路1號', 'K7-204', '王小明', 'mail-x', '<p class="note">鑰匙在 101</p>', '["網路設備","電力照明"]', 5.5, '單月'),
  (7, '無帳號', 2301, '', '0223456789', '周', '', '', 'null', 0, '單月'),
  (6, 'test', 4, '', '119', '李', '123', '', 'null', 0, '雙月');
INSERT INTO xx_estate_data_center (mid, col_name, col_sn, data_name, data_value) VALUES
  (24, '電力照明', 1, '聯絡人', '林師傅'), (24, '電力照明', 1, '聯絡電話', '0912-345-678'), (24, '電力照明', 1, 'Memo-電力照明', '<p>每年檢查</p>'), (24, '', 6, '聯絡人', '');
INSERT INTO xx_estate_mems (estate_mem_uid, estate_mem_unit) VALUES (1, 'amy 甲'), (2, '王小明'), (99, 'Bob');
INSERT INTO xx_case_mems (case_mem_uid, case_mem_unit) VALUES (2, '王小明'), (4, '別名'); INSERT INTO xx_income_mems (income_mem_uid, income_mem_unit) VALUES (2, '王小明'), (3, ''), (4, 'José');
INSERT INTO xx_estate_mem_link (estate_mem_uid, estate_id, estate_mem_level) VALUES (1, 1, '1'), (99, 98, '1');
INSERT INTO xx_estate_electric (estate_room_id, estate_electric_year, estate_electric_month, estate_electric_uid) VALUES (1, 2020, 1, 1), (1, 2020, 2, 99);
INSERT INTO xx_estate_room (estate_room_id, estate_id, estate_room_title, estate_room_facility, estate_room_price, estate_room_note) VALUES
  (1, 1, 'A1', '{"床組":"1","衣櫥":"0"}', '{"月繳":{"money":"5000","month":"1","times":""}}', ''), (2, 2, '#11', '{}', '{}', '<p>漏水</p>\r\n');
-- estate_rent_stop: both date formats, escaped text, an empty name.
INSERT INTO xx_estate_rent (estate_rent_id, estate_room_id, estate_rent_start, estate_rent_end, estate_rent_early, estate_rent_continue, estate_rent_note, estate_rent_enable, estate_rent_pet, estate_rent_stop) VALUES
  (1, 1, '2020-01-01', '2021-01-01', '0000-00-00', '0', '', '1', '貓 0912345678', '{"reason":"搬家","date":"2020-12-31","money":{"a":"1","b":""},"uid":"1","estate_user_name":"王小明","refund_total":-100}'),
  (2, 1, '2020-01-01', '2021-01-01', NULL, '', '<p>續約</p>', '0', ' K1', '{"reason":"a\\/b\\n\\"c\\"","date":"2020-12-31 10:00:00","estate_user_name":"\\u738b\\u5c0f\\u660e\\/Tom"}'),
  (3, 9, '2020-01-01', '2021-01-01', '2020-06-01', '0', '', '0', '', ''),
  (4, 1, '2020-01-01', '2021-01-01', '0000-00-00', '0', '', '0', '', '{"date":"2020-12-31","estate_user_name":""}');
INSERT INTO xx_estate_schedule (estate_schedule_id, estate_room_id, estate_schedule_date, estate_schedule_facility, estate_schedule_content, estate_id, estate_schedule_uid, estate_schedule_assist) VALUES
  (1, 1, '0000-00-00 00:00:00', '電力照明', '<p>王小明 &nbsp; <a href="x">0912</a></p>\r\n\t', 1, 1, 2), (2, 0, '2026-12-31 10:10:00', '消防', '純文字，\n第二行', 1, 99, 99), (3, 0, '2020-01-01', '', '<p>&nbsp;</p>', 13, 1, -1);
INSERT INTO xx_estate_reply (estate_reply_id, estate_schedule_id, estate_reply_content, estate_reply_uid) VALUES (1, 1, ' 已處理 ', 1), (2, 99, '', 99);

INSERT INTO xx_case (case_sn, case_id, case_title, case_content, case_people, case_type, case_from, case_create_date) VALUES
  (1, '107-123456', '107-0102-03 王小明#李大華@買賣', '<p>委託人王小明 <王先生> <a@example.com></p>\r\n', '{"rights":"王小明","obligation":"李大華、Tom","related":""}', '重要;案(範)例', '林先生 02-2345-6789', '0000-00-00 00:00:00'),
  (2, '107-123456-1', '王小明#李大華@繼承', '<p>x</p>', '', '', '', '2020-01-01'),
  (3, 'A1-2 ', ' 123-4 ', '<p></p>', '王小明，沒有 JSON', '', ' ', '2020-01-01'),
  (4, '', '「贈與」', '', '{"rights":"\\u738b\\"\\u5c0f\\\\\\u660e","obligation":"","related":"12"}', '例行', '', '2020-01-01');
INSERT INTO xx_case_schedule (case_schedule_sn, case_sn, case_schedule_content) VALUES (1, 1, '<p>電洽王小明</p>'), (2, 1, '');
INSERT INTO xx_case_schedule_reply (reply_sn, case_schedule_sn, reply_content) VALUES (1, 1, '<p>好</p>');
INSERT INTO xx_case_mem_link (case_mem_uid, case_sn, case_mem_level) VALUES (1, 1, '1'), (1, 2, 'x');
INSERT INTO xx_case_mem_link_old (case_mem_uid, case_sn, case_mem_level) VALUES (1, 1, 'x'), (1, 99, '0');

INSERT INTO xx_income (income_sn, income_cate_sn, income_title, income_content, income_type, income_create_date) VALUES (1, 4, '2026 零用金\t', '<p>說明</p>', '例行;置頂', '0000-00-00'), (2, 1, 'x', '', '', '2020-01-01');
INSERT INTO xx_income_schedule (income_schedule_sn, income_sn, income_schedule_content) VALUES (1, 1, '<p>收款 王小明</p>'), (2, 0, '');
INSERT INTO xx_income_schedule_reply (reply_sn, income_schedule_sn, reply_content) VALUES (1, 1, '<p>OK</p>');
INSERT INTO xx_income_mem_link (income_mem_uid, income_sn, income_mem_level) VALUES (1, 1, 'x'), (1, 2, '1');

-- Every form of accounting_code; 12 and 13 name no existing case.
INSERT INTO xx_accounting_title (accounting_id, accounting_title_id, accounting_title) VALUES (1, 4302, '房租');
INSERT INTO xx_accounting (accounting_id, accounting_tid, accounting_title, accounting_income, accounting_uid, accounting_date, accounting_table, accounting_col_name, accounting_col_sn, accounting_tag, accounting_code, accounting_main_col, accounting_main_sn, accounting_who, accounting_bank) VALUES
  (1, 4302, '租金 王小明\r\n', 5000, 1, '2020-01-01', 'estate_rent', 'estate_rent_id', '1', '租金', '1-2020-01-01', 'estate_id', '1', ' 王小明', '0'),
  (2, 0, '<b>電費</b>&nbsp;12度\t', -5, 1, '0000-00-00', 'estate_rent', 'estate_rent_id', '1', '電費', '1-2020-01-01-electric', 'estate_id', '6', '', ''),
  (3, 4302, '', 5, 1, '2020-01-01', 'estate_rent', 'estate_rent_id', '99', '2-退租', '1-押金', 'estate_id', '1', '○○公司', '54'),
  (4, 4302, '-', 5, 1, '2020-01-01', 'estate_schedule', 'estate_schedule_id', '1', '', '12345', 'estate_id', '1', '', ''),
  (5, 4302, '1', 5, 1, '2020-01-01', 'estate_schedule', 'estate_schedule_id', '2', '', '99-2020-01-01-electric', 'estate_id', '6', '', ''),
  (10, 4302, 'a', 5, 1, '2020-01-01', 'case_schedule', 'case_schedule_sn', '1', '營收', '營收結轉-107-123456-王小明@買賣2', 'case_sn', '1', '', ''),
  (11, 4302, 'a', 5, 1, '2020-01-01', 'case_schedule', 'case_schedule_sn', '2', '營收', '營收結轉-107-123456-1-王小明#李-Tom@繼承', 'case_sn', '1', '', ''),
  (12, 4302, 'a', 5, 1, '2020-01-01', 'case_schedule', 'case_schedule_sn', '99', '營收', '營收結轉-108-9-王小明@買賣', 'case_sn', '99', '', ''),
  (13, 4302, 'a', 5, 1, '2020-01-01', 'income_schedule', 'income_schedule_sn', '1', '營收', '營收結轉--王小明', 'income_sn', '1', '', ''),
  (14, 4302, 'a', 5, 1, '2020-01-01', 'income_schedule', 'income_schedule_sn', '9', '營收', '營收結轉-A1-2 -王小明', 'income_sn', '0', '', '');

INSERT INTO xx_case_files_center (files_sn, col_name, col_sn, file_name, original_filename, description) VALUES
  (1, 'case_sn', 1, 'case_sn_1_1.pdf', '王小明 身分證.pdf', ''), (2, 'case_schedule_sn', 1, 'x.jpg', '.jpg', '王小明.final.JPG'), (3, 'case_schedule_sn', 99, 'x', '無副檔名', '約 10.5'), (4, 'reply_sn', 9, 'x', 'a.docx', '');
INSERT INTO xx_estate_files_center (files_sn, col_name, col_sn, original_filename) VALUES
  (1, 'estate_id', 1, 'a.png'), (2, 'estate_rent_id', 9, '合約.pdf'), (3, 'estate_reply_id', 1, 'a.png'), (4, 'estate_room_id', 1, 'a.png'), (5, 'estate_schedule_id', 1, 'a.png'), (6, '電力照明', 1, 'a.png');
INSERT INTO xx_income_files_center (files_sn, col_name, col_sn, original_filename) VALUES (1, 'income_schedule_sn', 1, '收據.jpeg'), (2, 'reply_sn', 9, 'a.png');
