-- +goose Up
-- The trim set contains U+0020 and U+3000.
ALTER TABLE leasing_facility
    DROP CONSTRAINT leasing_facility_category_name_key,
    DROP CONSTRAINT leasing_facility_name_check,
    ADD CONSTRAINT leasing_facility_name_check
        CHECK (name = btrim(name, ' 　') AND char_length(name) BETWEEN 1 AND 20);

CREATE UNIQUE INDEX leasing_facility_category_lower_name_key
    ON leasing_facility (category, lower(name));

-- +goose Down
DROP INDEX leasing_facility_category_lower_name_key;
ALTER TABLE leasing_facility
    DROP CONSTRAINT leasing_facility_name_check,
    ADD CONSTRAINT leasing_facility_name_check
        CHECK (name = btrim(name) AND char_length(name) BETWEEN 1 AND 20),
    ADD CONSTRAINT leasing_facility_category_name_key UNIQUE (category, name);
