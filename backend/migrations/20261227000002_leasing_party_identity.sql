-- +goose Up
ALTER TABLE leasing_party
    ADD COLUMN identity_type text,
    ADD COLUMN identity_ciphertext bytea,
    ADD COLUMN identity_lookup bytea,
    ADD CONSTRAINT leasing_party_identity_complete CHECK (
        num_nonnulls(identity_type, identity_ciphertext, identity_lookup) IN (0, 3)
    ),
    ADD CONSTRAINT leasing_party_identity_category CHECK (
        identity_type IS NULL
        OR (category = 'person' AND identity_type IN ('national_id', 'resident_permit', 'passport'))
        OR (category = 'company' AND identity_type = 'business_id')
    ),
    ADD CONSTRAINT leasing_party_identity_lookup_key UNIQUE (identity_lookup);

COMMENT ON COLUMN leasing_party.identity_type IS '證號類別，個人可填身分證字號、居留證號或護照號碼，公司可填統一編號';
COMMENT ON COLUMN leasing_party.identity_ciphertext IS '正規化後的證號密文';
COMMENT ON COLUMN leasing_party.identity_lookup IS '證號類別與正規化證號的 HMAC-SHA256 比對值';

-- +goose Down
ALTER TABLE leasing_party
    DROP COLUMN identity_lookup,
    DROP COLUMN identity_ciphertext,
    DROP COLUMN identity_type;
