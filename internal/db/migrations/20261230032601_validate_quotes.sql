-- SPDX-License-Identifier: Elastic-2.0
-- +goose NO TRANSACTION
-- +goose Up
-- Remove a possible invalid index left by an interrupted build.
DROP INDEX CONCURRENTLY IF EXISTS job_customer;
CREATE INDEX CONCURRENTLY job_customer ON jobs(business_id,local_customer_id);
ALTER TABLE jobs VALIDATE CONSTRAINT positive_days;
ALTER TABLE products VALIDATE CONSTRAINT rental_price;
ALTER TABLE jobs VALIDATE CONSTRAINT customer_source;
ALTER TABLE jobs VALIDATE CONSTRAINT customer_fk;
ALTER TABLE jobs VALIDATE CONSTRAINT valid_discount;
ALTER TABLE packing_lines VALIDATE CONSTRAINT valid_discount;

-- +goose Down
DROP INDEX CONCURRENTLY IF EXISTS job_customer;
