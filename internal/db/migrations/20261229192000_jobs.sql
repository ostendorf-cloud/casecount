-- SPDX-License-Identifier: Elastic-2.0
-- +goose Up
ALTER TABLE units ADD CONSTRAINT unit_product UNIQUE(business_id,id,product_id);

-- +goose StatementBegin
DO $$
BEGIN
 IF to_regnamespace('planning_saved') IS NOT NULL THEN
    ALTER TABLE planning_saved.jobs SET SCHEMA public;
    ALTER TABLE planning_saved.packing_lines SET SCHEMA public;
    ALTER TABLE planning_saved.packing_picks SET SCHEMA public;
    DROP SCHEMA planning_saved;
 END IF;
END $$;
-- +goose StatementEnd

CREATE TABLE IF NOT EXISTS jobs (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    business_id uuid NOT NULL REFERENCES businesses,
    name text NOT NULL CHECK(name ~ '[^[:space:]]'),
    place text NOT NULL DEFAULT '', note text NOT NULL DEFAULT '',
    first_day date NOT NULL, last_day date NOT NULL CHECK(last_day >= first_day),
    state text NOT NULL DEFAULT 'draft' CHECK(state IN ('draft','confirmed','canceled')),
    UNIQUE(business_id,id)
);
CREATE INDEX IF NOT EXISTS job_dates ON jobs(business_id,state,first_day,last_day);

CREATE TABLE IF NOT EXISTS packing_lines (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    business_id uuid NOT NULL REFERENCES businesses,
    product_id uuid NOT NULL, job_id uuid NOT NULL,
    quantity integer NOT NULL CHECK(quantity>0), packed boolean NOT NULL DEFAULT false,
    FOREIGN KEY(business_id,job_id) REFERENCES jobs(business_id,id),
    FOREIGN KEY(business_id,product_id) REFERENCES products(business_id,id),
    UNIQUE(business_id,job_id,product_id), UNIQUE(business_id,id,product_id)
);
CREATE INDEX IF NOT EXISTS line_product ON packing_lines(business_id,product_id);

CREATE TABLE IF NOT EXISTS packing_picks (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    business_id uuid NOT NULL REFERENCES businesses,
    product_id uuid NOT NULL, line_id uuid NOT NULL, unit_id uuid NOT NULL,
    FOREIGN KEY(business_id,line_id,product_id) REFERENCES packing_lines(business_id,id,product_id) ON DELETE CASCADE,
    UNIQUE(business_id,line_id,unit_id)
);
ALTER TABLE packing_picks ADD CONSTRAINT picked_unit FOREIGN KEY(business_id,unit_id,product_id)
    REFERENCES units(business_id,id,product_id);
CREATE INDEX IF NOT EXISTS pick_unit ON packing_picks(business_id,unit_id,product_id);
CREATE INDEX IF NOT EXISTS pick_line ON packing_picks(business_id,line_id,product_id);

ALTER TABLE jobs ENABLE ROW LEVEL SECURITY;
ALTER TABLE jobs FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS member ON jobs;
CREATE POLICY member ON jobs TO casecount_app
    USING (business_id IN (SELECT business_id FROM business_members))
    WITH CHECK (business_id IN (SELECT business_id FROM business_members));

ALTER TABLE packing_lines ENABLE ROW LEVEL SECURITY;
ALTER TABLE packing_lines FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS member ON packing_lines;
CREATE POLICY member ON packing_lines TO casecount_app
    USING (business_id IN (SELECT business_id FROM business_members))
    WITH CHECK (business_id IN (SELECT business_id FROM business_members));

ALTER TABLE packing_picks ENABLE ROW LEVEL SECURITY;
ALTER TABLE packing_picks FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS member ON packing_picks;
CREATE POLICY member ON packing_picks TO casecount_app
    USING (business_id IN (SELECT business_id FROM business_members))
    WITH CHECK (business_id IN (SELECT business_id FROM business_members));

GRANT SELECT, INSERT, UPDATE ON jobs,packing_lines,packing_picks TO casecount_app;
GRANT DELETE ON packing_lines,packing_picks TO casecount_app;

-- +goose Down
ALTER TABLE packing_picks DROP CONSTRAINT picked_unit;
ALTER TABLE units DROP CONSTRAINT unit_product;
CREATE SCHEMA planning_saved;
ALTER TABLE packing_picks SET SCHEMA planning_saved;
ALTER TABLE packing_lines SET SCHEMA planning_saved;
ALTER TABLE jobs SET SCHEMA planning_saved;
