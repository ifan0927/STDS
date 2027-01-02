-- 資料庫結構
-- 本檔由 make generate 產生，請勿手動修改。來源：依序執行 backend/migrations/ 的所有 migration。
--
-- PostgreSQL database dump
--

\restrict stds


SET statement_timeout = 0;
SET lock_timeout = 0;
SET idle_in_transaction_session_timeout = 0;
SET transaction_timeout = 0;
SET client_encoding = 'UTF8';
SET standard_conforming_strings = on;
SELECT pg_catalog.set_config('search_path', '', false);
SET check_function_bodies = false;
SET xmloption = content;
SET client_min_messages = warning;
SET row_security = off;

--
-- Name: leasing_party_stroke; Type: COLLATION; Schema: public; Owner: -
--

CREATE COLLATION public.leasing_party_stroke (provider = icu, locale = 'zh-Hant-u-co-stroke');


--
-- Name: leasing_room_number; Type: COLLATION; Schema: public; Owner: -
--

CREATE COLLATION public.leasing_room_number (provider = icu, locale = 'und-u-kn');


--
-- Name: btree_gist; Type: EXTENSION; Schema: -; Owner: -
--

CREATE EXTENSION IF NOT EXISTS btree_gist WITH SCHEMA public;


--
-- Name: EXTENSION btree_gist; Type: COMMENT; Schema: -; Owner: -
--

COMMENT ON EXTENSION btree_gist IS 'support for indexing common datatypes in GiST';


--
-- Name: leasing_guard_charge_update(); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.leasing_guard_charge_update() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    IF OLD.kind = 'rent' AND OLD.superseded_by_change_id IS NULL AND NEW.superseded_by_change_id IS NOT NULL
        AND (to_jsonb(OLD) - 'superseded_by_change_id') = (to_jsonb(NEW) - 'superseded_by_change_id') THEN
        -- The receipt check after locking the lease relies on READ COMMITTED,
        -- where each statement gets a fresh snapshot. Do not supersede charges
        -- under REPEATABLE READ or SERIALIZABLE.
        PERFORM 1 FROM leasing_lease WHERE id = OLD.lease_id FOR NO KEY UPDATE;
        IF NOT EXISTS (
            SELECT 1 FROM leasing_receipt r
            WHERE r.charge_id = OLD.id
              AND NOT EXISTS (SELECT 1 FROM leasing_receipt_void v WHERE v.receipt_id = r.id)
        ) THEN
            RETURN NEW;
        END IF;
    END IF;
    RAISE EXCEPTION '% is not allowed on %', TG_OP, TG_TABLE_NAME
        USING CONSTRAINT = TG_NAME;
END;
$$;


--
-- Name: FUNCTION leasing_guard_charge_update(); Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON FUNCTION public.leasing_guard_charge_update() IS '觸發函式，只允許將沒有未作廢收款的租金期別標記為已取代一次';


--
-- Name: leasing_preserve_lease_void(); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.leasing_preserve_lease_void() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    IF OLD.voided_at IS NOT NULL AND (OLD.voided_by, OLD.voided_at, OLD.void_reason)
        IS DISTINCT FROM (NEW.voided_by, NEW.voided_at, NEW.void_reason) THEN
        RAISE EXCEPTION 'Cannot change a lease void' USING CONSTRAINT = TG_NAME;
    END IF;
    RETURN NEW;
END;
$$;


--
-- Name: FUNCTION leasing_preserve_lease_void(); Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON FUNCTION public.leasing_preserve_lease_void() IS '禁止取消租約作廢或改寫作廢紀錄';


--
-- Name: leasing_reject_payment_change(); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.leasing_reject_payment_change() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    RAISE EXCEPTION '% is not allowed on %', TG_OP, TG_TABLE_NAME
        USING CONSTRAINT = TG_NAME;
END;
$$;


--
-- Name: FUNCTION leasing_reject_payment_change(); Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON FUNCTION public.leasing_reject_payment_change() IS '觸發函式，拒絕更新、刪除或清空收款紀錄、收款作廢紀錄、應繳金額調整紀錄與租約異動紀錄';


--
-- Name: platform_reject_modification(); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.platform_reject_modification() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    RAISE EXCEPTION '% is append-only', TG_TABLE_NAME USING ERRCODE = 'restrict_violation';
END;
$$;


--
-- Name: FUNCTION platform_reject_modification(); Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON FUNCTION public.platform_reject_modification() IS '觸發函式：拒絕修改或刪除只新增的資料表';


SET default_tablespace = '';

SET default_table_access_method = heap;

--
-- Name: leasing_charge; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.leasing_charge (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    lease_id uuid NOT NULL,
    kind text NOT NULL,
    period_start_date date,
    period_end_date date,
    due_date date NOT NULL,
    amount bigint NOT NULL,
    source_system text,
    legacy_id text,
    cycle text,
    monthly_rent integer,
    billing_half_months integer,
    full_period_start_date date,
    superseded_by_change_id uuid,
    CONSTRAINT leasing_charge_amount_check CHECK ((amount >= 0)),
    CONSTRAINT leasing_charge_billing_half_months_check CHECK (((billing_half_months >= 1) AND (billing_half_months <=
CASE cycle
    WHEN 'annual'::text THEN 24
    WHEN 'semiannual'::text THEN 12
    WHEN 'quarterly'::text THEN 6
    WHEN 'monthly'::text THEN 2
    ELSE NULL::integer
END))),
    CONSTRAINT leasing_charge_cycle_check CHECK ((cycle = ANY (ARRAY['annual'::text, 'semiannual'::text, 'quarterly'::text, 'monthly'::text]))),
    CONSTRAINT leasing_charge_kind_check CHECK ((kind = ANY (ARRAY['rent'::text, 'deposit'::text]))),
    CONSTRAINT leasing_charge_monthly_rent_check CHECK ((monthly_rent > 0)),
    CONSTRAINT leasing_charge_period_check CHECK ((((kind = 'rent'::text) AND (period_start_date IS NOT NULL) AND (period_end_date IS NOT NULL) AND (period_end_date >= period_start_date)) OR ((kind = 'deposit'::text) AND (period_start_date IS NULL) AND (period_end_date IS NULL)))),
    CONSTRAINT leasing_charge_terms_check CHECK ((((kind = 'rent'::text) AND (cycle IS NOT NULL) AND (monthly_rent IS NOT NULL) AND (billing_half_months IS NOT NULL) AND (full_period_start_date IS NOT NULL)) OR ((kind = 'deposit'::text) AND (cycle IS NULL) AND (monthly_rent IS NULL) AND (billing_half_months IS NULL) AND (full_period_start_date IS NULL) AND (superseded_by_change_id IS NULL)))),
    CONSTRAINT leasing_charge_whole_yuan_check CHECK ((((monthly_rent % 2) = 0) OR ((billing_half_months % 2) = 0)))
);


--
-- Name: TABLE leasing_charge; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON TABLE public.leasing_charge IS '租約的收款項目，每期租金與押金分別記錄';


--
-- Name: COLUMN leasing_charge.id; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_charge.id IS '收款項目識別碼';


--
-- Name: COLUMN leasing_charge.lease_id; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_charge.lease_id IS '所屬租約識別碼';


--
-- Name: COLUMN leasing_charge.kind; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_charge.kind IS '收款項目種類，rent 為租金、deposit 為押金';


--
-- Name: COLUMN leasing_charge.period_start_date; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_charge.period_start_date IS '租金期別起日，含當天，押金為 NULL';


--
-- Name: COLUMN leasing_charge.period_end_date; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_charge.period_end_date IS '租金期別訖日，含當天，押金為 NULL';


--
-- Name: COLUMN leasing_charge.due_date; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_charge.due_date IS '應繳日';


--
-- Name: COLUMN leasing_charge.amount; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_charge.amount IS '應繳金額，整數元';


--
-- Name: COLUMN leasing_charge.source_system; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_charge.source_system IS '搬遷資料的來源系統';


--
-- Name: COLUMN leasing_charge.legacy_id; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_charge.legacy_id IS '收款項目在舊系統的編號';


--
-- Name: COLUMN leasing_charge.cycle; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_charge.cycle IS '本期的繳法，押金為 NULL';


--
-- Name: COLUMN leasing_charge.monthly_rent; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_charge.monthly_rent IS '本期的月租金，整數元，押金為 NULL';


--
-- Name: COLUMN leasing_charge.billing_half_months; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_charge.billing_half_months IS '本期的計費月數，單位半個月，押金為 NULL';


--
-- Name: COLUMN leasing_charge.full_period_start_date; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_charge.full_period_start_date IS '所屬完整一期的起日，押金為 NULL';


--
-- Name: COLUMN leasing_charge.superseded_by_change_id; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_charge.superseded_by_change_id IS '取代本期的租約異動識別碼，未取代或押金為 NULL';


--
-- Name: leasing_charge_adjustment; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.leasing_charge_adjustment (
    id bigint NOT NULL,
    charge_id uuid NOT NULL,
    previous_amount bigint NOT NULL,
    new_amount bigint NOT NULL,
    adjusted_by uuid NOT NULL,
    adjusted_at timestamp with time zone NOT NULL,
    source_system text,
    legacy_id text,
    CONSTRAINT leasing_charge_adjustment_amount_changed_check CHECK ((new_amount <> previous_amount)),
    CONSTRAINT leasing_charge_adjustment_new_amount_check CHECK ((new_amount >= 0)),
    CONSTRAINT leasing_charge_adjustment_previous_amount_check CHECK ((previous_amount >= 0))
);


--
-- Name: TABLE leasing_charge_adjustment; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON TABLE public.leasing_charge_adjustment IS '收款項目的應繳金額調整紀錄，只能新增';


--
-- Name: COLUMN leasing_charge_adjustment.id; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_charge_adjustment.id IS '調整紀錄的遞增序號，同一收款項目以序號最大者為最後一次調整';


--
-- Name: COLUMN leasing_charge_adjustment.charge_id; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_charge_adjustment.charge_id IS '調整的收款項目識別碼';


--
-- Name: COLUMN leasing_charge_adjustment.previous_amount; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_charge_adjustment.previous_amount IS '調整前的應繳金額，整數元';


--
-- Name: COLUMN leasing_charge_adjustment.new_amount; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_charge_adjustment.new_amount IS '調整後的應繳金額，整數元，0 表示該期不用收款';


--
-- Name: COLUMN leasing_charge_adjustment.adjusted_by; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_charge_adjustment.adjusted_by IS '調整人的使用者識別碼';


--
-- Name: COLUMN leasing_charge_adjustment.adjusted_at; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_charge_adjustment.adjusted_at IS '調整時間（UTC）';


--
-- Name: COLUMN leasing_charge_adjustment.source_system; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_charge_adjustment.source_system IS '搬遷資料的來源系統';


--
-- Name: COLUMN leasing_charge_adjustment.legacy_id; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_charge_adjustment.legacy_id IS '調整紀錄在舊系統的編號';


--
-- Name: leasing_charge_adjustment_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.leasing_charge_adjustment ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.leasing_charge_adjustment_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: leasing_receipt; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.leasing_receipt (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    charge_id uuid NOT NULL,
    amount bigint NOT NULL,
    received_date date NOT NULL,
    method text NOT NULL,
    handled_by uuid NOT NULL,
    recorded_at timestamp with time zone NOT NULL,
    source_system text,
    legacy_id text,
    is_settlement boolean DEFAULT false NOT NULL,
    CONSTRAINT leasing_receipt_amount_check CHECK ((amount > 0)),
    CONSTRAINT leasing_receipt_method_check CHECK ((method = ANY (ARRAY['transfer'::text, 'cash'::text])))
);


--
-- Name: TABLE leasing_receipt; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON TABLE public.leasing_receipt IS '租賃收款紀錄，只能新增';


--
-- Name: COLUMN leasing_receipt.id; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_receipt.id IS '收款紀錄識別碼';


--
-- Name: COLUMN leasing_receipt.charge_id; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_receipt.charge_id IS '對應的收款項目識別碼';


--
-- Name: COLUMN leasing_receipt.amount; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_receipt.amount IS '實收金額，整數元';


--
-- Name: COLUMN leasing_receipt.received_date; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_receipt.received_date IS '實際收款日期';


--
-- Name: COLUMN leasing_receipt.method; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_receipt.method IS '收款方式，transfer 為轉帳、cash 為現金';


--
-- Name: COLUMN leasing_receipt.handled_by; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_receipt.handled_by IS '收款經手人的使用者識別碼';


--
-- Name: COLUMN leasing_receipt.recorded_at; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_receipt.recorded_at IS '登記時間（UTC）';


--
-- Name: COLUMN leasing_receipt.source_system; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_receipt.source_system IS '搬遷資料的來源系統';


--
-- Name: COLUMN leasing_receipt.legacy_id; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_receipt.legacy_id IS '收款紀錄在舊系統的編號';


--
-- Name: COLUMN leasing_receipt.is_settlement; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_receipt.is_settlement IS '登記這筆收款時是否選擇以此金額結清';


--
-- Name: leasing_receipt_void; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.leasing_receipt_void (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    receipt_id uuid NOT NULL,
    voided_by uuid NOT NULL,
    voided_at timestamp with time zone NOT NULL,
    reason text NOT NULL,
    canceled_settlement_id uuid,
    source_system text,
    legacy_id text,
    CONSTRAINT leasing_receipt_void_reason_check CHECK (((char_length(regexp_replace(reason, '^[[:space:]　]+|[[:space:]　]+$'::text, ''::text, 'g'::text)) >= 1) AND (char_length(regexp_replace(reason, '^[[:space:]　]+|[[:space:]　]+$'::text, ''::text, 'g'::text)) <= 200)))
);


--
-- Name: TABLE leasing_receipt_void; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON TABLE public.leasing_receipt_void IS '收款作廢紀錄，每筆收款最多作廢一次，只能新增';


--
-- Name: COLUMN leasing_receipt_void.id; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_receipt_void.id IS '作廢紀錄識別碼';


--
-- Name: COLUMN leasing_receipt_void.receipt_id; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_receipt_void.receipt_id IS '被作廢的收款紀錄識別碼';


--
-- Name: COLUMN leasing_receipt_void.voided_by; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_receipt_void.voided_by IS '作廢人的使用者識別碼';


--
-- Name: COLUMN leasing_receipt_void.voided_at; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_receipt_void.voided_at IS '作廢時間（UTC）';


--
-- Name: COLUMN leasing_receipt_void.reason; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_receipt_void.reason IS '作廢原因，去掉首尾空白後為 1 到 200 字';


--
-- Name: COLUMN leasing_receipt_void.canceled_settlement_id; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_receipt_void.canceled_settlement_id IS '這次作廢取消結清的收款紀錄識別碼，沒有取消結清時為空';


--
-- Name: COLUMN leasing_receipt_void.source_system; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_receipt_void.source_system IS '搬遷資料的來源系統';


--
-- Name: COLUMN leasing_receipt_void.legacy_id; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_receipt_void.legacy_id IS '作廢紀錄在舊系統的編號';


--
-- Name: leasing_charge_balance; Type: VIEW; Schema: public; Owner: -
--

CREATE VIEW public.leasing_charge_balance AS
 WITH balances AS (
         SELECT c.id AS charge_id,
            COALESCE(latest.new_amount, c.amount) AS amount_due,
            COALESCE(payments.received, (0)::numeric) AS amount_received,
            COALESCE(payments.settled, false) AS is_settled
           FROM ((public.leasing_charge c
             LEFT JOIN LATERAL ( SELECT a.new_amount
                   FROM public.leasing_charge_adjustment a
                  WHERE (a.charge_id = c.id)
                  ORDER BY a.id DESC
                 LIMIT 1) latest ON (true))
             CROSS JOIN LATERAL ( SELECT sum(r.amount) AS received,
                    bool_or((r.is_settlement AND (NOT (EXISTS ( SELECT 1
                           FROM public.leasing_receipt_void v
                          WHERE (v.canceled_settlement_id = r.id)))))) AS settled
                   FROM public.leasing_receipt r
                  WHERE ((r.charge_id = c.id) AND (NOT (EXISTS ( SELECT 1
                           FROM public.leasing_receipt_void v
                          WHERE (v.receipt_id = r.id)))))) payments)
          WHERE (c.superseded_by_change_id IS NULL)
        )
 SELECT charge_id,
    amount_due,
    amount_received,
        CASE
            WHEN is_settled THEN (0)::numeric
            ELSE ((amount_due)::numeric - amount_received)
        END AS amount_outstanding,
    is_settled
   FROM balances;


--
-- Name: VIEW leasing_charge_balance; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON VIEW public.leasing_charge_balance IS '未被取代的收款項目之應繳、已收、未收與結清狀態';


--
-- Name: COLUMN leasing_charge_balance.charge_id; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_charge_balance.charge_id IS '收款項目識別碼';


--
-- Name: COLUMN leasing_charge_balance.amount_due; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_charge_balance.amount_due IS '最後一次調整後的應繳金額，未調整時為原金額，整數元';


--
-- Name: COLUMN leasing_charge_balance.amount_received; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_charge_balance.amount_received IS '未作廢收款的合計，整數元';


--
-- Name: COLUMN leasing_charge_balance.amount_outstanding; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_charge_balance.amount_outstanding IS '應繳減已收，已結清時為 0，整數元';


--
-- Name: COLUMN leasing_charge_balance.is_settled; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_charge_balance.is_settled IS '是否有仍生效的「以此金額結清」紀錄';


--
-- Name: leasing_facility; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.leasing_facility (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    category text NOT NULL,
    name text NOT NULL,
    status text DEFAULT 'active'::text NOT NULL,
    source_system text,
    legacy_id text,
    CONSTRAINT leasing_facility_category_check CHECK ((category = ANY (ARRAY['room'::text, 'public'::text]))),
    CONSTRAINT leasing_facility_name_check CHECK (((name = btrim(name, ' 　'::text)) AND ((char_length(name) >= 1) AND (char_length(name) <= 20)))),
    CONSTRAINT leasing_facility_status_check CHECK ((status = ANY (ARRAY['active'::text, 'inactive'::text])))
);


--
-- Name: TABLE leasing_facility; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON TABLE public.leasing_facility IS '設施項目，同一份清單內名稱唯一';


--
-- Name: COLUMN leasing_facility.id; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_facility.id IS '設施項目識別碼';


--
-- Name: COLUMN leasing_facility.category; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_facility.category IS '所屬清單，room 為房間設備，public 為公共設施';


--
-- Name: COLUMN leasing_facility.name; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_facility.name IS '項目名稱';


--
-- Name: COLUMN leasing_facility.status; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_facility.status IS '狀態，active 為使用中，inactive 為已停用';


--
-- Name: COLUMN leasing_facility.source_system; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_facility.source_system IS '搬遷資料的來源系統';


--
-- Name: COLUMN leasing_facility.legacy_id; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_facility.legacy_id IS '項目在舊系統的編號';


--
-- Name: leasing_lease; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.leasing_lease (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    room_id uuid NOT NULL,
    tenant_id uuid NOT NULL,
    start_date date NOT NULL,
    end_date date NOT NULL,
    cycle text NOT NULL,
    monthly_rent integer NOT NULL,
    billing_half_months integer NOT NULL,
    source_system text,
    legacy_id text,
    voided_by uuid,
    voided_at timestamp with time zone,
    void_reason text,
    CONSTRAINT leasing_lease_billing_half_months_check CHECK (((billing_half_months >= 1) AND (billing_half_months <=
CASE cycle
    WHEN 'annual'::text THEN 24
    WHEN 'semiannual'::text THEN 12
    WHEN 'quarterly'::text THEN 6
    WHEN 'monthly'::text THEN 2
    ELSE NULL::integer
END))),
    CONSTRAINT leasing_lease_cycle_check CHECK ((cycle = ANY (ARRAY['annual'::text, 'semiannual'::text, 'quarterly'::text, 'monthly'::text]))),
    CONSTRAINT leasing_lease_dates_check CHECK ((end_date >= start_date)),
    CONSTRAINT leasing_lease_monthly_rent_check CHECK ((monthly_rent > 0)),
    CONSTRAINT leasing_lease_void_check CHECK ((((voided_by IS NULL) AND (voided_at IS NULL) AND (void_reason IS NULL)) OR ((voided_by IS NOT NULL) AND (voided_at IS NOT NULL) AND (void_reason IS NOT NULL) AND ((char_length(regexp_replace(void_reason, '^[[:space:]　]+|[[:space:]　]+$'::text, ''::text, 'g'::text)) >= 1) AND (char_length(regexp_replace(void_reason, '^[[:space:]　]+|[[:space:]　]+$'::text, ''::text, 'g'::text)) <= 200))))),
    CONSTRAINT leasing_lease_whole_yuan_check CHECK ((((monthly_rent % 2) = 0) OR ((billing_half_months % 2) = 0)))
);


--
-- Name: TABLE leasing_lease; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON TABLE public.leasing_lease IS '房間租約，保留簽約時的租金與繳法';


--
-- Name: COLUMN leasing_lease.id; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_lease.id IS '租約識別碼';


--
-- Name: COLUMN leasing_lease.room_id; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_lease.room_id IS '承租的房間識別碼';


--
-- Name: COLUMN leasing_lease.tenant_id; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_lease.tenant_id IS '房客的客戶識別碼';


--
-- Name: COLUMN leasing_lease.start_date; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_lease.start_date IS '起租日，當天計入租期';


--
-- Name: COLUMN leasing_lease.end_date; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_lease.end_date IS '到期日，當天仍在租期內';


--
-- Name: COLUMN leasing_lease.cycle; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_lease.cycle IS '繳法，annual 為年繳、semiannual 為半年繳、quarterly 為季繳、monthly 為月繳';


--
-- Name: COLUMN leasing_lease.monthly_rent; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_lease.monthly_rent IS '月租金，整數元';


--
-- Name: COLUMN leasing_lease.billing_half_months; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_lease.billing_half_months IS '計費月數，單位半個月，不超過該繳法的 12、6、3、1 個月';


--
-- Name: COLUMN leasing_lease.source_system; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_lease.source_system IS '搬遷資料的來源系統';


--
-- Name: COLUMN leasing_lease.legacy_id; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_lease.legacy_id IS '租約在舊系統的編號';


--
-- Name: COLUMN leasing_lease.voided_by; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_lease.voided_by IS '作廢人的使用者識別碼';


--
-- Name: COLUMN leasing_lease.voided_at; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_lease.voided_at IS '作廢時間（UTC），未作廢時為 NULL';


--
-- Name: COLUMN leasing_lease.void_reason; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_lease.void_reason IS '作廢原因，去掉首尾空白後為 1 到 200 字';


--
-- Name: leasing_lease_change; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.leasing_lease_change (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    lease_id uuid NOT NULL,
    kind text NOT NULL,
    effective_period_start_date date NOT NULL,
    previous_end_date date NOT NULL,
    new_end_date date NOT NULL,
    previous_monthly_rent integer NOT NULL,
    new_monthly_rent integer NOT NULL,
    changed_by uuid NOT NULL,
    changed_at timestamp with time zone NOT NULL,
    source_system text,
    legacy_id text,
    CONSTRAINT leasing_lease_change_kind_check CHECK ((kind = ANY (ARRAY['rent'::text, 'renewal'::text]))),
    CONSTRAINT leasing_lease_change_new_monthly_rent_check CHECK ((new_monthly_rent > 0)),
    CONSTRAINT leasing_lease_change_previous_monthly_rent_check CHECK ((previous_monthly_rent > 0))
);


--
-- Name: TABLE leasing_lease_change; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON TABLE public.leasing_lease_change IS '租約的租金調整與續約紀錄，只能新增';


--
-- Name: COLUMN leasing_lease_change.id; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_lease_change.id IS '租約異動識別碼';


--
-- Name: COLUMN leasing_lease_change.lease_id; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_lease_change.lease_id IS '異動的租約識別碼';


--
-- Name: COLUMN leasing_lease_change.kind; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_lease_change.kind IS '異動種類，rent 為調整租金，renewal 為續約';


--
-- Name: COLUMN leasing_lease_change.effective_period_start_date; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_lease_change.effective_period_start_date IS '異動生效的期別起日';


--
-- Name: COLUMN leasing_lease_change.previous_end_date; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_lease_change.previous_end_date IS '異動前的租約到期日';


--
-- Name: COLUMN leasing_lease_change.new_end_date; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_lease_change.new_end_date IS '異動後的租約到期日';


--
-- Name: COLUMN leasing_lease_change.previous_monthly_rent; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_lease_change.previous_monthly_rent IS '異動前的月租金，整數元';


--
-- Name: COLUMN leasing_lease_change.new_monthly_rent; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_lease_change.new_monthly_rent IS '異動後的月租金，整數元';


--
-- Name: COLUMN leasing_lease_change.changed_by; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_lease_change.changed_by IS '異動人的使用者識別碼';


--
-- Name: COLUMN leasing_lease_change.changed_at; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_lease_change.changed_at IS '異動時間（UTC）';


--
-- Name: COLUMN leasing_lease_change.source_system; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_lease_change.source_system IS '搬遷資料的來源系統';


--
-- Name: COLUMN leasing_lease_change.legacy_id; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_lease_change.legacy_id IS '租約異動在舊系統的編號';


--
-- Name: leasing_party; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.leasing_party (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    category text NOT NULL,
    name text NOT NULL COLLATE public.leasing_party_stroke,
    source_system text,
    legacy_id text,
    identity_type text,
    identity_ciphertext bytea,
    identity_lookup bytea,
    birth_date date,
    registered_address text,
    occupation text,
    emergency_contact text,
    CONSTRAINT leasing_party_category_check CHECK ((category = ANY (ARRAY['person'::text, 'company'::text]))),
    CONSTRAINT leasing_party_emergency_contact_check CHECK (((emergency_contact = btrim(emergency_contact, ' 　'::text)) AND ((char_length(emergency_contact) >= 1) AND (char_length(emergency_contact) <= 100)))),
    CONSTRAINT leasing_party_identity_category CHECK (((identity_type IS NULL) OR ((category = 'person'::text) AND (identity_type = ANY (ARRAY['national_id'::text, 'resident_permit'::text, 'passport'::text]))) OR ((category = 'company'::text) AND (identity_type = 'business_id'::text)))),
    CONSTRAINT leasing_party_identity_complete CHECK ((num_nonnulls(identity_type, identity_ciphertext, identity_lookup) = ANY (ARRAY[0, 3]))),
    CONSTRAINT leasing_party_name_check CHECK (((name = btrim(name, ' 　'::text)) AND ((char_length(name) >= 1) AND (char_length(name) <= 50)))),
    CONSTRAINT leasing_party_occupation_check CHECK (((occupation = btrim(occupation, ' 　'::text)) AND ((char_length(occupation) >= 1) AND (char_length(occupation) <= 50)))),
    CONSTRAINT leasing_party_person_details CHECK (((category = 'person'::text) OR ((birth_date IS NULL) AND (registered_address IS NULL) AND (occupation IS NULL)))),
    CONSTRAINT leasing_party_registered_address_check CHECK (((registered_address = btrim(registered_address, ' 　'::text)) AND ((char_length(registered_address) >= 1) AND (char_length(registered_address) <= 100))))
);


--
-- Name: TABLE leasing_party; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON TABLE public.leasing_party IS '租賃客戶，允許同名';


--
-- Name: COLUMN leasing_party.id; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_party.id IS '客戶識別碼';


--
-- Name: COLUMN leasing_party.category; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_party.category IS '客戶類別，person 為個人，company 為公司';


--
-- Name: COLUMN leasing_party.name; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_party.name IS '客戶名稱，依繁體中文筆畫排序';


--
-- Name: COLUMN leasing_party.source_system; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_party.source_system IS '搬遷資料的來源系統';


--
-- Name: COLUMN leasing_party.legacy_id; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_party.legacy_id IS '客戶在舊系統的編號';


--
-- Name: COLUMN leasing_party.identity_type; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_party.identity_type IS '證號類別，個人可填身分證字號、居留證號或護照號碼，公司可填統一編號';


--
-- Name: COLUMN leasing_party.identity_ciphertext; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_party.identity_ciphertext IS '正規化後的證號密文';


--
-- Name: COLUMN leasing_party.identity_lookup; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_party.identity_lookup IS '證號類別與正規化證號的 HMAC-SHA256 比對值';


--
-- Name: COLUMN leasing_party.birth_date; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_party.birth_date IS '個人客戶的生日';


--
-- Name: COLUMN leasing_party.registered_address; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_party.registered_address IS '個人客戶的戶籍地址';


--
-- Name: COLUMN leasing_party.occupation; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_party.occupation IS '個人客戶的職業';


--
-- Name: COLUMN leasing_party.emergency_contact; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_party.emergency_contact IS '個人或公司客戶的緊急聯絡人';


--
-- Name: leasing_party_phone; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.leasing_party_phone (
    party_id uuid NOT NULL,
    "position" smallint NOT NULL,
    number text NOT NULL,
    source_system text,
    legacy_id text,
    CONSTRAINT leasing_party_phone_number_check CHECK ((number ~ '^[0123456789#-]{1,20}$'::text)),
    CONSTRAINT leasing_party_phone_position_check CHECK ((("position" >= 1) AND ("position" <= 5)))
);


--
-- Name: TABLE leasing_party_phone; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON TABLE public.leasing_party_phone IS '租賃客戶的電話';


--
-- Name: COLUMN leasing_party_phone.party_id; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_party_phone.party_id IS '所屬客戶識別碼';


--
-- Name: COLUMN leasing_party_phone."position"; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_party_phone."position" IS '電話順序，從 1 到 5';


--
-- Name: COLUMN leasing_party_phone.number; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_party_phone.number IS '電話號碼，保留連字號與分機符號';


--
-- Name: COLUMN leasing_party_phone.source_system; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_party_phone.source_system IS '搬遷資料的來源系統';


--
-- Name: COLUMN leasing_party_phone.legacy_id; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_party_phone.legacy_id IS '電話在舊系統的編號';


--
-- Name: leasing_property; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.leasing_property (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    name text NOT NULL,
    short_name text,
    address text NOT NULL,
    landlord_id uuid NOT NULL,
    contact_id uuid,
    facility_notes text,
    notes text,
    status text DEFAULT 'managed'::text NOT NULL,
    source_system text,
    legacy_id text,
    CONSTRAINT leasing_property_address_check CHECK (((address = btrim(address, ' 　'::text)) AND ((char_length(address) >= 1) AND (char_length(address) <= 100)))),
    CONSTRAINT leasing_property_check CHECK ((contact_id <> landlord_id)),
    CONSTRAINT leasing_property_facility_notes_check CHECK (((char_length(facility_notes) >= 1) AND (char_length(facility_notes) <= 2000))),
    CONSTRAINT leasing_property_name_check CHECK (((name = btrim(name, ' 　'::text)) AND ((char_length(name) >= 1) AND (char_length(name) <= 50)))),
    CONSTRAINT leasing_property_notes_check CHECK (((char_length(notes) >= 1) AND (char_length(notes) <= 2000))),
    CONSTRAINT leasing_property_short_name_check CHECK (((short_name = btrim(short_name, ' 　'::text)) AND ((char_length(short_name) >= 1) AND (char_length(short_name) <= 10)))),
    CONSTRAINT leasing_property_status_check CHECK ((status = ANY (ARRAY['managed'::text, 'ended'::text])))
);


--
-- Name: TABLE leasing_property; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON TABLE public.leasing_property IS '租賃物業';


--
-- Name: COLUMN leasing_property.id; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_property.id IS '物業識別碼';


--
-- Name: COLUMN leasing_property.name; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_property.name IS '物業名稱';


--
-- Name: COLUMN leasing_property.short_name; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_property.short_name IS '物業簡稱，未填時以名稱顯示';


--
-- Name: COLUMN leasing_property.address; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_property.address IS '物業地址';


--
-- Name: COLUMN leasing_property.landlord_id; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_property.landlord_id IS '房東的客戶識別碼';


--
-- Name: COLUMN leasing_property.contact_id; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_property.contact_id IS '聯絡人的客戶識別碼，未填時由房東擔任';


--
-- Name: COLUMN leasing_property.facility_notes; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_property.facility_notes IS '設施備註';


--
-- Name: COLUMN leasing_property.notes; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_property.notes IS '物業備註';


--
-- Name: COLUMN leasing_property.status; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_property.status IS '代管狀態，managed 為代管中，ended 為已結束代管';


--
-- Name: COLUMN leasing_property.source_system; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_property.source_system IS '搬遷資料的來源系統';


--
-- Name: COLUMN leasing_property.legacy_id; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_property.legacy_id IS '物業在舊系統的編號';


--
-- Name: leasing_property_facility; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.leasing_property_facility (
    property_id uuid NOT NULL,
    facility_id uuid NOT NULL,
    source_system text,
    legacy_id text
);


--
-- Name: TABLE leasing_property_facility; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON TABLE public.leasing_property_facility IS '物業勾選的公共設施';


--
-- Name: COLUMN leasing_property_facility.property_id; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_property_facility.property_id IS '物業識別碼';


--
-- Name: COLUMN leasing_property_facility.facility_id; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_property_facility.facility_id IS '公共設施識別碼';


--
-- Name: COLUMN leasing_property_facility.source_system; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_property_facility.source_system IS '搬遷資料的來源系統';


--
-- Name: COLUMN leasing_property_facility.legacy_id; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_property_facility.legacy_id IS '對照資料在舊系統的編號';


--
-- Name: leasing_room; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.leasing_room (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    property_id uuid NOT NULL,
    number text NOT NULL,
    type text NOT NULL,
    floor text,
    area_hundredths integer,
    status text DEFAULT 'rentable'::text NOT NULL,
    source_system text,
    legacy_id text,
    notes text,
    has_meter boolean DEFAULT true NOT NULL,
    CONSTRAINT leasing_room_area_hundredths_check CHECK ((area_hundredths > 0)),
    CONSTRAINT leasing_room_floor_check CHECK (((floor = btrim(floor, ' 　'::text)) AND ((char_length(floor) >= 1) AND (char_length(floor) <= 10)))),
    CONSTRAINT leasing_room_notes_check CHECK (((char_length(notes) >= 1) AND (char_length(notes) <= 2000))),
    CONSTRAINT leasing_room_number_check CHECK (((number = btrim(number, ' 　'::text)) AND ((char_length(number) >= 1) AND (char_length(number) <= 20)))),
    CONSTRAINT leasing_room_status_check CHECK ((status = ANY (ARRAY['rentable'::text, 'inactive'::text]))),
    CONSTRAINT leasing_room_type_check CHECK ((type = ANY (ARRAY['suite'::text, 'shared'::text, 'apartment'::text, 'house'::text, 'parking'::text])))
);


--
-- Name: TABLE leasing_room; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON TABLE public.leasing_room IS '租賃房間';


--
-- Name: COLUMN leasing_room.id; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_room.id IS '房間識別碼';


--
-- Name: COLUMN leasing_room.property_id; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_room.property_id IS '所屬物業的識別碼';


--
-- Name: COLUMN leasing_room.number; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_room.number IS '房號，同一物業內不分大小寫不可重複';


--
-- Name: COLUMN leasing_room.type; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_room.type IS '房型，suite 為套房、shared 為雅房、apartment 為公寓、house 為透天、parking 為車位';


--
-- Name: COLUMN leasing_room.floor; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_room.floor IS '樓層，未填為 NULL';


--
-- Name: COLUMN leasing_room.area_hundredths; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_room.area_hundredths IS '坪數，單位 0.01 坪，未填為 NULL';


--
-- Name: COLUMN leasing_room.status; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_room.status IS '房間狀態，rentable 為可出租，inactive 為已停用';


--
-- Name: COLUMN leasing_room.source_system; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_room.source_system IS '搬遷資料的來源系統';


--
-- Name: COLUMN leasing_room.legacy_id; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_room.legacy_id IS '房間在舊系統的編號';


--
-- Name: COLUMN leasing_room.notes; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_room.notes IS '房間備註，未填為 NULL';


--
-- Name: COLUMN leasing_room.has_meter; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_room.has_meter IS '房間是否設有電表';


--
-- Name: leasing_room_facility; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.leasing_room_facility (
    room_id uuid NOT NULL,
    facility_id uuid NOT NULL,
    source_system text,
    legacy_id text
);


--
-- Name: TABLE leasing_room_facility; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON TABLE public.leasing_room_facility IS '房間勾選的設備';


--
-- Name: COLUMN leasing_room_facility.room_id; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_room_facility.room_id IS '房間識別碼';


--
-- Name: COLUMN leasing_room_facility.facility_id; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_room_facility.facility_id IS '設備識別碼';


--
-- Name: COLUMN leasing_room_facility.source_system; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_room_facility.source_system IS '搬遷資料的來源系統';


--
-- Name: COLUMN leasing_room_facility.legacy_id; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_room_facility.legacy_id IS '對照資料在舊系統的編號';


--
-- Name: leasing_room_rent; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.leasing_room_rent (
    room_id uuid NOT NULL,
    cycle text NOT NULL,
    monthly_rent integer NOT NULL,
    billing_half_months integer NOT NULL,
    source_system text,
    legacy_id text,
    CONSTRAINT leasing_room_rent_billing_half_months_check CHECK (((billing_half_months >= 1) AND (billing_half_months <=
CASE cycle
    WHEN 'annual'::text THEN 24
    WHEN 'semiannual'::text THEN 12
    WHEN 'quarterly'::text THEN 6
    WHEN 'monthly'::text THEN 2
    ELSE NULL::integer
END))),
    CONSTRAINT leasing_room_rent_cycle_check CHECK ((cycle = ANY (ARRAY['annual'::text, 'semiannual'::text, 'quarterly'::text, 'monthly'::text]))),
    CONSTRAINT leasing_room_rent_monthly_rent_check CHECK ((monthly_rent > 0)),
    CONSTRAINT leasing_room_rent_whole_yuan_check CHECK ((((monthly_rent % 2) = 0) OR ((billing_half_months % 2) = 0)))
);


--
-- Name: TABLE leasing_room_rent; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON TABLE public.leasing_room_rent IS '房間的繳法，一個房間每種繳法最多一列';


--
-- Name: COLUMN leasing_room_rent.room_id; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_room_rent.room_id IS '房間識別碼';


--
-- Name: COLUMN leasing_room_rent.cycle; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_room_rent.cycle IS '繳法，annual 為年繳、semiannual 為半年繳、quarterly 為季繳、monthly 為月繳';


--
-- Name: COLUMN leasing_room_rent.monthly_rent; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_room_rent.monthly_rent IS '月租金，整數元';


--
-- Name: COLUMN leasing_room_rent.billing_half_months; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_room_rent.billing_half_months IS '計費月數，單位半個月，不超過該繳法的 12、6、3、1 個月';


--
-- Name: COLUMN leasing_room_rent.source_system; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_room_rent.source_system IS '搬遷資料的來源系統';


--
-- Name: COLUMN leasing_room_rent.legacy_id; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.leasing_room_rent.legacy_id IS '對照資料在舊系統的編號';


--
-- Name: platform_admin_bootstrap; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.platform_admin_bootstrap (
    singleton boolean DEFAULT true NOT NULL,
    user_id uuid NOT NULL,
    completed_at timestamp with time zone NOT NULL,
    CONSTRAINT platform_admin_bootstrap_singleton_check CHECK (singleton)
);


--
-- Name: TABLE platform_admin_bootstrap; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON TABLE public.platform_admin_bootstrap IS '初始管理員機制的完成紀錄，最多一列。有這一列之後，BOOTSTRAP_ADMIN_EMAILS 不再授予任何角色，即使所有管理員都已停用或移除';


--
-- Name: COLUMN platform_admin_bootstrap.singleton; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.platform_admin_bootstrap.singleton IS '固定為 true，讓這張表最多只有一列';


--
-- Name: COLUMN platform_admin_bootstrap.user_id; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.platform_admin_bootstrap.user_id IS '經由初始管理員機制成為管理員的使用者';


--
-- Name: COLUMN platform_admin_bootstrap.completed_at; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.platform_admin_bootstrap.completed_at IS '授予管理員的時間（UTC）';


--
-- Name: platform_audit_log; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.platform_audit_log (
    id bigint NOT NULL,
    occurred_at timestamp with time zone NOT NULL,
    actor_id text NOT NULL,
    action text NOT NULL,
    target_type text DEFAULT ''::text NOT NULL,
    target_id text DEFAULT ''::text NOT NULL,
    CONSTRAINT platform_audit_log_action_check CHECK ((action <> ''::text)),
    CONSTRAINT platform_audit_log_actor_id_check CHECK ((actor_id <> ''::text))
);


--
-- Name: TABLE platform_audit_log; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON TABLE public.platform_audit_log IS '稽核紀錄：帳務與狀態變更的 use case 每次成功執行寫一筆。只新增，不可修改或刪除。';


--
-- Name: COLUMN platform_audit_log.id; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.platform_audit_log.id IS '稽核紀錄流水號，由資料庫產生，依寫入順序遞增';


--
-- Name: COLUMN platform_audit_log.occurred_at; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.platform_audit_log.occurred_at IS '執行時間（UTC）';


--
-- Name: COLUMN platform_audit_log.actor_id; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.platform_audit_log.actor_id IS '執行者：使用者識別碼；由系統自動執行時為 system:<來源>，例如初始管理員授權為 system:bootstrap';


--
-- Name: COLUMN platform_audit_log.action; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.platform_audit_log.action IS '操作名稱，格式 <模組>.<資源>.<動作>：use case 寫入權限矩陣中的操作（例如 billing.invoice.void）；use case 以外的系統操作另有定義（例如初始管理員授權 platform.admin.bootstrap）';


--
-- Name: COLUMN platform_audit_log.target_type; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.platform_audit_log.target_type IS '受影響資料的種類，例如 invoice';


--
-- Name: COLUMN platform_audit_log.target_id; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.platform_audit_log.target_id IS '受影響資料的識別碼';


--
-- Name: platform_audit_log_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.platform_audit_log ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.platform_audit_log_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: platform_email_outbox; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.platform_email_outbox (
    id bigint NOT NULL,
    kind text NOT NULL,
    user_id uuid NOT NULL,
    created_at timestamp with time zone NOT NULL,
    sent_at timestamp with time zone,
    CONSTRAINT platform_email_outbox_check CHECK (((sent_at IS NULL) OR (sent_at >= created_at))),
    CONSTRAINT platform_email_outbox_kind_check CHECK ((kind = 'user_first_login'::text))
);


--
-- Name: TABLE platform_email_outbox; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON TABLE public.platform_email_outbox IS '待寄送的 email 通知，每個事件一列，與事件在同一個交易寫入。目前還沒有寄送程式，資料只會累積、不會寄出；日後的寄送程式讀取尚未寄出的列，寄出後填入 sent_at。收件人在寄送時才決定（當時仍有效的管理員），因此不存收件人。這不是業務資料，沒有 source_system／legacy_id';


--
-- Name: COLUMN platform_email_outbox.id; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.platform_email_outbox.id IS '流水號，由資料庫產生，依寫入順序遞增';


--
-- Name: COLUMN platform_email_outbox.kind; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.platform_email_outbox.kind IS '通知種類：user_first_login 為管理員預先建立的人員第一次登入，通知管理員';


--
-- Name: COLUMN platform_email_outbox.user_id; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.platform_email_outbox.user_id IS '通知所說的人員';


--
-- Name: COLUMN platform_email_outbox.created_at; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.platform_email_outbox.created_at IS '事件發生時間（UTC）';


--
-- Name: COLUMN platform_email_outbox.sent_at; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.platform_email_outbox.sent_at IS '寄出時間（UTC）；NULL 表示尚未寄出';


--
-- Name: platform_email_outbox_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.platform_email_outbox ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.platform_email_outbox_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: platform_google_token; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.platform_google_token (
    user_id uuid NOT NULL,
    refresh_token_encrypted bytea NOT NULL,
    updated_at timestamp with time zone NOT NULL
);


--
-- Name: TABLE platform_google_token; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON TABLE public.platform_google_token IS 'Google refresh token，用來定期確認 Google 帳號仍有效（帳號停用後登入狀態隨之失效）';


--
-- Name: COLUMN platform_google_token.user_id; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.platform_google_token.user_id IS '使用者';


--
-- Name: COLUMN platform_google_token.refresh_token_encrypted; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.platform_google_token.refresh_token_encrypted IS 'AES-256-GCM 加密後的 refresh token；金鑰不在資料庫';


--
-- Name: COLUMN platform_google_token.updated_at; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.platform_google_token.updated_at IS '最後更新時間（UTC）';


--
-- Name: platform_idempotency_key; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.platform_idempotency_key (
    actor_id text NOT NULL,
    key text NOT NULL,
    action text NOT NULL,
    request_hash text,
    result jsonb,
    created_at timestamp with time zone NOT NULL,
    refused boolean DEFAULT false NOT NULL,
    CONSTRAINT idempotency_outcome CHECK (((refused = (request_hash IS NULL)) AND (refused = (result IS NULL)))),
    CONSTRAINT platform_idempotency_key_action_check CHECK ((action <> ''::text)),
    CONSTRAINT platform_idempotency_key_actor_id_check CHECK ((actor_id <> ''::text)),
    CONSTRAINT platform_idempotency_key_key_check CHECK (((length(key) >= 1) AND (length(key) <= 200))),
    CONSTRAINT platform_idempotency_key_request_hash_check CHECK ((request_hash <> ''::text))
);


--
-- Name: TABLE platform_idempotency_key; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON TABLE public.platform_idempotency_key IS '冪等鍵：保存成功結果或業務拒絕標記';


--
-- Name: COLUMN platform_idempotency_key.actor_id; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.platform_idempotency_key.actor_id IS '執行者的使用者識別碼；同一個鍵只在同一位使用者內有效';


--
-- Name: COLUMN platform_idempotency_key.key; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.platform_idempotency_key.key IS '用戶端產生的冪等鍵（Idempotency-Key 標頭值）';


--
-- Name: COLUMN platform_idempotency_key.action; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.platform_idempotency_key.action IS '執行的 use case，權限矩陣中的操作名稱';


--
-- Name: COLUMN platform_idempotency_key.request_hash; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.platform_idempotency_key.request_hash IS '操作名稱與輸入內容的 SHA-256，用來偵測同一個鍵被拿去送不同的請求';


--
-- Name: COLUMN platform_idempotency_key.result; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.platform_idempotency_key.result IS 'use case 的執行結果（JSON），重送時原樣回傳';


--
-- Name: COLUMN platform_idempotency_key.created_at; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.platform_idempotency_key.created_at IS '保存成功結果或拒絕標記的時間（UTC）';


--
-- Name: COLUMN platform_idempotency_key.refused; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.platform_idempotency_key.refused IS '操作遭拒後鍵已作廢，不保存輸入雜湊與結果';


--
-- Name: platform_session; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.platform_session (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    token_hash bytea NOT NULL,
    user_id uuid NOT NULL,
    provider text NOT NULL,
    created_at timestamp with time zone NOT NULL,
    expires_at timestamp with time zone NOT NULL,
    last_seen_at timestamp with time zone NOT NULL,
    verified_at timestamp with time zone NOT NULL,
    revoked_at timestamp with time zone,
    CONSTRAINT platform_session_max_age CHECK (((expires_at > created_at) AND (expires_at <= (created_at + '08:00:00'::interval)))),
    CONSTRAINT platform_session_provider_check CHECK ((provider = ANY (ARRAY['google'::text, 'test'::text]))),
    CONSTRAINT platform_session_token_hash_check CHECK ((length(token_hash) = 32))
);


--
-- Name: TABLE platform_session; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON TABLE public.platform_session IS '登入狀態。瀏覽器 cookie 存隨機 token，資料庫只存它的雜湊';


--
-- Name: COLUMN platform_session.id; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.platform_session.id IS 'session 識別碼（UUID），由資料庫產生；不是 cookie 中的 token';


--
-- Name: COLUMN platform_session.token_hash; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.platform_session.token_hash IS 'cookie token 的 SHA-256';


--
-- Name: COLUMN platform_session.user_id; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.platform_session.user_id IS '使用者';


--
-- Name: COLUMN platform_session.provider; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.platform_session.provider IS '登入方式：google，或只在測試環境存在的 test（測試用登入替身）';


--
-- Name: COLUMN platform_session.created_at; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.platform_session.created_at IS '登入時間（UTC）';


--
-- Name: COLUMN platform_session.expires_at; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.platform_session.expires_at IS '絕對到期時間（UTC），登入後 8 小時';


--
-- Name: COLUMN platform_session.last_seen_at; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.platform_session.last_seen_at IS '最後一次使用時間（UTC）；閒置超過 1 小時即失效';


--
-- Name: COLUMN platform_session.verified_at; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.platform_session.verified_at IS '最後一次向 Google 確認帳號仍有效的時間（UTC）；每 15 分鐘確認一次';


--
-- Name: COLUMN platform_session.revoked_at; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.platform_session.revoked_at IS '登出或被撤銷的時間（UTC）；NULL 表示仍有效';


--
-- Name: platform_user; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.platform_user (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    email text NOT NULL,
    google_subject text,
    display_name text DEFAULT ''::text NOT NULL,
    is_active boolean DEFAULT true NOT NULL,
    created_at timestamp with time zone NOT NULL,
    updated_at timestamp with time zone NOT NULL,
    source_system text,
    legacy_id text,
    CONSTRAINT platform_user_check CHECK (((source_system IS NULL) = (legacy_id IS NULL))),
    CONSTRAINT platform_user_email_check CHECK (((email = lower(email)) AND (email ~~ '%_@_%'::text)))
);


--
-- Name: TABLE platform_user; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON TABLE public.platform_user IS '使用者：公司內部人員。以 Google Workspace 帳號登入，權限由角色決定';


--
-- Name: COLUMN platform_user.id; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.platform_user.id IS '使用者識別碼（UUID），由資料庫產生';


--
-- Name: COLUMN platform_user.email; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.platform_user.email IS '公司 Google Workspace 的 email，一律小寫';


--
-- Name: COLUMN platform_user.google_subject; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.platform_user.google_subject IS 'Google 帳號的固定識別碼（ID token 的 sub）；第一次登入時寫入，之後以它比對同一個人';


--
-- Name: COLUMN platform_user.display_name; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.platform_user.display_name IS '顯示名稱，由管理員設定與修改。第一次登入時自動建立的使用者取 Google 帳號的名稱；管理員預先建立的使用者保留管理員設定的名稱。之後登入不會覆寫';


--
-- Name: COLUMN platform_user.is_active; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.platform_user.is_active IS '停用後無法登入，既有登入狀態立即失效';


--
-- Name: COLUMN platform_user.created_at; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.platform_user.created_at IS '建立時間（UTC）';


--
-- Name: COLUMN platform_user.updated_at; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.platform_user.updated_at IS '最後修改時間（UTC）';


--
-- Name: COLUMN platform_user.source_system; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.platform_user.source_system IS '搬遷來源系統；系統內建立的資料為 NULL';


--
-- Name: COLUMN platform_user.legacy_id; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.platform_user.legacy_id IS '來源系統中的編號；系統內建立的資料為 NULL';


--
-- Name: platform_user_role; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.platform_user_role (
    user_id uuid NOT NULL,
    role text NOT NULL,
    granted_at timestamp with time zone NOT NULL,
    CONSTRAINT platform_user_role_role_check CHECK ((role ~ '^[a-z][a-z_]*$'::text))
);


--
-- Name: TABLE platform_user_role; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON TABLE public.platform_user_role IS '角色指派：誰擔任什麼角色。角色能做什麼由程式中的權限矩陣決定';


--
-- Name: COLUMN platform_user_role.user_id; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.platform_user_role.user_id IS '使用者';


--
-- Name: COLUMN platform_user_role.role; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.platform_user_role.role IS '角色代碼，例如 admin';


--
-- Name: COLUMN platform_user_role.granted_at; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.platform_user_role.granted_at IS '指派時間（UTC）';


--
-- Name: leasing_charge_adjustment leasing_charge_adjustment_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.leasing_charge_adjustment
    ADD CONSTRAINT leasing_charge_adjustment_pkey PRIMARY KEY (id);


--
-- Name: leasing_charge leasing_charge_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.leasing_charge
    ADD CONSTRAINT leasing_charge_pkey PRIMARY KEY (id);


--
-- Name: leasing_charge leasing_charge_rent_period_excl; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.leasing_charge
    ADD CONSTRAINT leasing_charge_rent_period_excl EXCLUDE USING gist (lease_id WITH =, daterange(period_start_date, period_end_date, '[]'::text) WITH &&) WHERE (((kind = 'rent'::text) AND (superseded_by_change_id IS NULL)));


--
-- Name: leasing_facility leasing_facility_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.leasing_facility
    ADD CONSTRAINT leasing_facility_pkey PRIMARY KEY (id);


--
-- Name: leasing_lease_change leasing_lease_change_lease_id_id_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.leasing_lease_change
    ADD CONSTRAINT leasing_lease_change_lease_id_id_key UNIQUE (lease_id, id);


--
-- Name: leasing_lease_change leasing_lease_change_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.leasing_lease_change
    ADD CONSTRAINT leasing_lease_change_pkey PRIMARY KEY (id);


--
-- Name: leasing_lease leasing_lease_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.leasing_lease
    ADD CONSTRAINT leasing_lease_pkey PRIMARY KEY (id);


--
-- Name: leasing_lease leasing_lease_room_period_excl; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.leasing_lease
    ADD CONSTRAINT leasing_lease_room_period_excl EXCLUDE USING gist (room_id WITH =, daterange(start_date, end_date, '[]'::text) WITH &&) WHERE ((voided_at IS NULL));


--
-- Name: leasing_party leasing_party_identity_lookup_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.leasing_party
    ADD CONSTRAINT leasing_party_identity_lookup_key UNIQUE (identity_lookup);


--
-- Name: leasing_party_phone leasing_party_phone_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.leasing_party_phone
    ADD CONSTRAINT leasing_party_phone_pkey PRIMARY KEY (party_id, "position");


--
-- Name: leasing_party leasing_party_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.leasing_party
    ADD CONSTRAINT leasing_party_pkey PRIMARY KEY (id);


--
-- Name: leasing_property_facility leasing_property_facility_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.leasing_property_facility
    ADD CONSTRAINT leasing_property_facility_pkey PRIMARY KEY (property_id, facility_id);


--
-- Name: leasing_property leasing_property_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.leasing_property
    ADD CONSTRAINT leasing_property_pkey PRIMARY KEY (id);


--
-- Name: leasing_receipt leasing_receipt_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.leasing_receipt
    ADD CONSTRAINT leasing_receipt_pkey PRIMARY KEY (id);


--
-- Name: leasing_receipt_void leasing_receipt_void_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.leasing_receipt_void
    ADD CONSTRAINT leasing_receipt_void_pkey PRIMARY KEY (id);


--
-- Name: leasing_receipt_void leasing_receipt_void_receipt_id_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.leasing_receipt_void
    ADD CONSTRAINT leasing_receipt_void_receipt_id_key UNIQUE (receipt_id);


--
-- Name: leasing_room_facility leasing_room_facility_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.leasing_room_facility
    ADD CONSTRAINT leasing_room_facility_pkey PRIMARY KEY (room_id, facility_id);


--
-- Name: leasing_room leasing_room_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.leasing_room
    ADD CONSTRAINT leasing_room_pkey PRIMARY KEY (id);


--
-- Name: leasing_room_rent leasing_room_rent_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.leasing_room_rent
    ADD CONSTRAINT leasing_room_rent_pkey PRIMARY KEY (room_id, cycle);


--
-- Name: platform_admin_bootstrap platform_admin_bootstrap_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.platform_admin_bootstrap
    ADD CONSTRAINT platform_admin_bootstrap_pkey PRIMARY KEY (singleton);


--
-- Name: platform_audit_log platform_audit_log_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.platform_audit_log
    ADD CONSTRAINT platform_audit_log_pkey PRIMARY KEY (id);


--
-- Name: platform_email_outbox platform_email_outbox_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.platform_email_outbox
    ADD CONSTRAINT platform_email_outbox_pkey PRIMARY KEY (id);


--
-- Name: platform_google_token platform_google_token_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.platform_google_token
    ADD CONSTRAINT platform_google_token_pkey PRIMARY KEY (user_id);


--
-- Name: platform_idempotency_key platform_idempotency_key_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.platform_idempotency_key
    ADD CONSTRAINT platform_idempotency_key_pkey PRIMARY KEY (actor_id, key);


--
-- Name: platform_session platform_session_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.platform_session
    ADD CONSTRAINT platform_session_pkey PRIMARY KEY (id);


--
-- Name: platform_session platform_session_token_hash_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.platform_session
    ADD CONSTRAINT platform_session_token_hash_key UNIQUE (token_hash);


--
-- Name: platform_user platform_user_email_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.platform_user
    ADD CONSTRAINT platform_user_email_key UNIQUE (email);


--
-- Name: platform_user platform_user_google_subject_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.platform_user
    ADD CONSTRAINT platform_user_google_subject_key UNIQUE (google_subject);


--
-- Name: platform_user platform_user_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.platform_user
    ADD CONSTRAINT platform_user_pkey PRIMARY KEY (id);


--
-- Name: platform_user_role platform_user_role_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.platform_user_role
    ADD CONSTRAINT platform_user_role_pkey PRIMARY KEY (user_id, role);


--
-- Name: platform_user platform_user_source_system_legacy_id_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.platform_user
    ADD CONSTRAINT platform_user_source_system_legacy_id_key UNIQUE (source_system, legacy_id);


--
-- Name: leasing_charge_adjustment_adjusted_by_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX leasing_charge_adjustment_adjusted_by_idx ON public.leasing_charge_adjustment USING btree (adjusted_by);


--
-- Name: leasing_charge_adjustment_latest_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX leasing_charge_adjustment_latest_idx ON public.leasing_charge_adjustment USING btree (charge_id, id DESC);


--
-- Name: leasing_charge_lease_id_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX leasing_charge_lease_id_idx ON public.leasing_charge USING btree (lease_id);


--
-- Name: leasing_charge_one_deposit_key; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX leasing_charge_one_deposit_key ON public.leasing_charge USING btree (lease_id) WHERE (kind = 'deposit'::text);


--
-- Name: leasing_charge_superseded_by_change_id_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX leasing_charge_superseded_by_change_id_idx ON public.leasing_charge USING btree (superseded_by_change_id) WHERE (superseded_by_change_id IS NOT NULL);


--
-- Name: leasing_facility_category_lower_name_key; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX leasing_facility_category_lower_name_key ON public.leasing_facility USING btree (category, lower(name));


--
-- Name: leasing_lease_change_changed_by_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX leasing_lease_change_changed_by_idx ON public.leasing_lease_change USING btree (changed_by);


--
-- Name: leasing_lease_room_voided_at_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX leasing_lease_room_voided_at_idx ON public.leasing_lease USING btree (room_id, voided_at DESC, id) WHERE (voided_at IS NOT NULL);


--
-- Name: leasing_lease_tenant_id_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX leasing_lease_tenant_id_idx ON public.leasing_lease USING btree (tenant_id);


--
-- Name: leasing_lease_voided_by_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX leasing_lease_voided_by_idx ON public.leasing_lease USING btree (voided_by) WHERE (voided_by IS NOT NULL);


--
-- Name: leasing_property_contact_id_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX leasing_property_contact_id_idx ON public.leasing_property USING btree (contact_id);


--
-- Name: leasing_property_facility_facility_id_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX leasing_property_facility_facility_id_idx ON public.leasing_property_facility USING btree (facility_id);


--
-- Name: leasing_property_landlord_id_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX leasing_property_landlord_id_idx ON public.leasing_property USING btree (landlord_id);


--
-- Name: leasing_property_lower_name_key; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX leasing_property_lower_name_key ON public.leasing_property USING btree (lower(name));


--
-- Name: leasing_property_lower_short_name_key; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX leasing_property_lower_short_name_key ON public.leasing_property USING btree (lower(short_name));


--
-- Name: leasing_receipt_charge_id_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX leasing_receipt_charge_id_idx ON public.leasing_receipt USING btree (charge_id);


--
-- Name: leasing_receipt_handled_by_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX leasing_receipt_handled_by_idx ON public.leasing_receipt USING btree (handled_by);


--
-- Name: leasing_receipt_void_canceled_settlement_id_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX leasing_receipt_void_canceled_settlement_id_idx ON public.leasing_receipt_void USING btree (canceled_settlement_id);


--
-- Name: leasing_receipt_void_voided_by_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX leasing_receipt_void_voided_by_idx ON public.leasing_receipt_void USING btree (voided_by);


--
-- Name: leasing_room_facility_facility_id_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX leasing_room_facility_facility_id_idx ON public.leasing_room_facility USING btree (facility_id);


--
-- Name: leasing_room_property_id_lower_number_key; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX leasing_room_property_id_lower_number_key ON public.leasing_room USING btree (property_id, lower(number));


--
-- Name: platform_audit_log_target_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX platform_audit_log_target_idx ON public.platform_audit_log USING btree (target_type, target_id);


--
-- Name: platform_email_outbox_unsent_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX platform_email_outbox_unsent_idx ON public.platform_email_outbox USING btree (id) WHERE (sent_at IS NULL);


--
-- Name: platform_session_user_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX platform_session_user_idx ON public.platform_session USING btree (user_id) WHERE (revoked_at IS NULL);


--
-- Name: leasing_charge_adjustment leasing_charge_adjustment_append_only; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER leasing_charge_adjustment_append_only BEFORE DELETE OR UPDATE OR TRUNCATE ON public.leasing_charge_adjustment FOR EACH STATEMENT EXECUTE FUNCTION public.leasing_reject_payment_change();


--
-- Name: leasing_charge leasing_charge_no_update; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER leasing_charge_no_update BEFORE UPDATE ON public.leasing_charge FOR EACH ROW EXECUTE FUNCTION public.leasing_guard_charge_update();


--
-- Name: leasing_lease_change leasing_lease_change_append_only; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER leasing_lease_change_append_only BEFORE DELETE OR UPDATE OR TRUNCATE ON public.leasing_lease_change FOR EACH STATEMENT EXECUTE FUNCTION public.leasing_reject_payment_change();


--
-- Name: leasing_lease leasing_lease_void_immutable; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER leasing_lease_void_immutable BEFORE UPDATE ON public.leasing_lease FOR EACH ROW EXECUTE FUNCTION public.leasing_preserve_lease_void();


--
-- Name: leasing_receipt leasing_receipt_append_only; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER leasing_receipt_append_only BEFORE DELETE OR UPDATE OR TRUNCATE ON public.leasing_receipt FOR EACH STATEMENT EXECUTE FUNCTION public.leasing_reject_payment_change();


--
-- Name: leasing_receipt_void leasing_receipt_void_append_only; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER leasing_receipt_void_append_only BEFORE DELETE OR UPDATE OR TRUNCATE ON public.leasing_receipt_void FOR EACH STATEMENT EXECUTE FUNCTION public.leasing_reject_payment_change();


--
-- Name: platform_audit_log platform_audit_log_no_truncate; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER platform_audit_log_no_truncate BEFORE TRUNCATE ON public.platform_audit_log FOR EACH STATEMENT EXECUTE FUNCTION public.platform_reject_modification();


--
-- Name: platform_audit_log platform_audit_log_no_update_delete; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER platform_audit_log_no_update_delete BEFORE DELETE OR UPDATE ON public.platform_audit_log FOR EACH ROW EXECUTE FUNCTION public.platform_reject_modification();


--
-- Name: leasing_charge_adjustment leasing_charge_adjustment_adjusted_by_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.leasing_charge_adjustment
    ADD CONSTRAINT leasing_charge_adjustment_adjusted_by_fkey FOREIGN KEY (adjusted_by) REFERENCES public.platform_user(id);


--
-- Name: leasing_charge_adjustment leasing_charge_adjustment_charge_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.leasing_charge_adjustment
    ADD CONSTRAINT leasing_charge_adjustment_charge_id_fkey FOREIGN KEY (charge_id) REFERENCES public.leasing_charge(id);


--
-- Name: leasing_charge leasing_charge_lease_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.leasing_charge
    ADD CONSTRAINT leasing_charge_lease_id_fkey FOREIGN KEY (lease_id) REFERENCES public.leasing_lease(id);


--
-- Name: leasing_charge leasing_charge_superseded_by_change_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.leasing_charge
    ADD CONSTRAINT leasing_charge_superseded_by_change_id_fkey FOREIGN KEY (lease_id, superseded_by_change_id) REFERENCES public.leasing_lease_change(lease_id, id);


--
-- Name: leasing_lease_change leasing_lease_change_changed_by_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.leasing_lease_change
    ADD CONSTRAINT leasing_lease_change_changed_by_fkey FOREIGN KEY (changed_by) REFERENCES public.platform_user(id);


--
-- Name: leasing_lease_change leasing_lease_change_lease_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.leasing_lease_change
    ADD CONSTRAINT leasing_lease_change_lease_id_fkey FOREIGN KEY (lease_id) REFERENCES public.leasing_lease(id);


--
-- Name: leasing_lease leasing_lease_room_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.leasing_lease
    ADD CONSTRAINT leasing_lease_room_id_fkey FOREIGN KEY (room_id) REFERENCES public.leasing_room(id);


--
-- Name: leasing_lease leasing_lease_tenant_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.leasing_lease
    ADD CONSTRAINT leasing_lease_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.leasing_party(id);


--
-- Name: leasing_lease leasing_lease_voided_by_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.leasing_lease
    ADD CONSTRAINT leasing_lease_voided_by_fkey FOREIGN KEY (voided_by) REFERENCES public.platform_user(id);


--
-- Name: leasing_party_phone leasing_party_phone_party_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.leasing_party_phone
    ADD CONSTRAINT leasing_party_phone_party_id_fkey FOREIGN KEY (party_id) REFERENCES public.leasing_party(id) ON DELETE CASCADE;


--
-- Name: leasing_property leasing_property_contact_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.leasing_property
    ADD CONSTRAINT leasing_property_contact_id_fkey FOREIGN KEY (contact_id) REFERENCES public.leasing_party(id) ON DELETE RESTRICT;


--
-- Name: leasing_property_facility leasing_property_facility_facility_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.leasing_property_facility
    ADD CONSTRAINT leasing_property_facility_facility_id_fkey FOREIGN KEY (facility_id) REFERENCES public.leasing_facility(id);


--
-- Name: leasing_property_facility leasing_property_facility_property_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.leasing_property_facility
    ADD CONSTRAINT leasing_property_facility_property_id_fkey FOREIGN KEY (property_id) REFERENCES public.leasing_property(id) ON DELETE CASCADE;


--
-- Name: leasing_property leasing_property_landlord_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.leasing_property
    ADD CONSTRAINT leasing_property_landlord_id_fkey FOREIGN KEY (landlord_id) REFERENCES public.leasing_party(id) ON DELETE RESTRICT;


--
-- Name: leasing_receipt leasing_receipt_charge_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.leasing_receipt
    ADD CONSTRAINT leasing_receipt_charge_id_fkey FOREIGN KEY (charge_id) REFERENCES public.leasing_charge(id);


--
-- Name: leasing_receipt leasing_receipt_handled_by_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.leasing_receipt
    ADD CONSTRAINT leasing_receipt_handled_by_fkey FOREIGN KEY (handled_by) REFERENCES public.platform_user(id);


--
-- Name: leasing_receipt_void leasing_receipt_void_canceled_settlement_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.leasing_receipt_void
    ADD CONSTRAINT leasing_receipt_void_canceled_settlement_id_fkey FOREIGN KEY (canceled_settlement_id) REFERENCES public.leasing_receipt(id);


--
-- Name: leasing_receipt_void leasing_receipt_void_receipt_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.leasing_receipt_void
    ADD CONSTRAINT leasing_receipt_void_receipt_id_fkey FOREIGN KEY (receipt_id) REFERENCES public.leasing_receipt(id);


--
-- Name: leasing_receipt_void leasing_receipt_void_voided_by_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.leasing_receipt_void
    ADD CONSTRAINT leasing_receipt_void_voided_by_fkey FOREIGN KEY (voided_by) REFERENCES public.platform_user(id);


--
-- Name: leasing_room_facility leasing_room_facility_facility_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.leasing_room_facility
    ADD CONSTRAINT leasing_room_facility_facility_id_fkey FOREIGN KEY (facility_id) REFERENCES public.leasing_facility(id);


--
-- Name: leasing_room_facility leasing_room_facility_room_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.leasing_room_facility
    ADD CONSTRAINT leasing_room_facility_room_id_fkey FOREIGN KEY (room_id) REFERENCES public.leasing_room(id) ON DELETE CASCADE;


--
-- Name: leasing_room leasing_room_property_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.leasing_room
    ADD CONSTRAINT leasing_room_property_id_fkey FOREIGN KEY (property_id) REFERENCES public.leasing_property(id) ON DELETE RESTRICT;


--
-- Name: leasing_room_rent leasing_room_rent_room_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.leasing_room_rent
    ADD CONSTRAINT leasing_room_rent_room_id_fkey FOREIGN KEY (room_id) REFERENCES public.leasing_room(id) ON DELETE CASCADE;


--
-- Name: platform_admin_bootstrap platform_admin_bootstrap_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.platform_admin_bootstrap
    ADD CONSTRAINT platform_admin_bootstrap_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.platform_user(id);


--
-- Name: platform_email_outbox platform_email_outbox_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.platform_email_outbox
    ADD CONSTRAINT platform_email_outbox_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.platform_user(id);


--
-- Name: platform_google_token platform_google_token_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.platform_google_token
    ADD CONSTRAINT platform_google_token_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.platform_user(id);


--
-- Name: platform_session platform_session_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.platform_session
    ADD CONSTRAINT platform_session_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.platform_user(id);


--
-- Name: platform_user_role platform_user_role_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.platform_user_role
    ADD CONSTRAINT platform_user_role_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.platform_user(id);


--
-- PostgreSQL database dump complete
--

\unrestrict stds

