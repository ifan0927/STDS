-- +goose Up
ALTER TABLE leasing_party
    ADD COLUMN birth_date date,
    ADD COLUMN registered_address text
        CHECK (registered_address = btrim(registered_address, ' 　') AND char_length(registered_address) BETWEEN 1 AND 100),
    ADD COLUMN occupation text
        CHECK (occupation = btrim(occupation, ' 　') AND char_length(occupation) BETWEEN 1 AND 50),
    ADD COLUMN emergency_contact text
        CHECK (emergency_contact = btrim(emergency_contact, ' 　') AND char_length(emergency_contact) BETWEEN 1 AND 100),
    ADD CONSTRAINT leasing_party_person_details CHECK (
        category = 'person' OR (birth_date IS NULL AND registered_address IS NULL AND occupation IS NULL)
    );

COMMENT ON COLUMN leasing_party.birth_date IS '個人客戶的生日';
COMMENT ON COLUMN leasing_party.registered_address IS '個人客戶的戶籍地址';
COMMENT ON COLUMN leasing_party.occupation IS '個人客戶的職業';
COMMENT ON COLUMN leasing_party.emergency_contact IS '個人或公司客戶的緊急聯絡人';

-- +goose Down
ALTER TABLE leasing_party
    DROP CONSTRAINT leasing_party_person_details,
    DROP COLUMN birth_date,
    DROP COLUMN registered_address,
    DROP COLUMN occupation,
    DROP COLUMN emergency_contact;
