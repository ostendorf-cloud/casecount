-- SPDX-License-Identifier: Elastic-2.0
-- +goose NO TRANSACTION
-- +goose Up
CREATE UNIQUE INDEX CONCURRENTLY unit_business_key ON units(business_id,id);
-- +goose Down
DROP INDEX CONCURRENTLY unit_business_key;
