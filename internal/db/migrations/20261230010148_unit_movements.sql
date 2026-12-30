-- SPDX-License-Identifier: Elastic-2.0
-- +goose Up
-- +goose StatementBegin
DO $$
BEGIN
 IF to_regnamespace('movement_saved') IS NOT NULL THEN
    ALTER TABLE movement_saved.locations SET SCHEMA public;
    ALTER TABLE movement_saved.containers SET SCHEMA public;
    ALTER TABLE movement_saved.movements SET SCHEMA public;
    ALTER TABLE movement_saved.movement_units SET SCHEMA public;
    DROP SCHEMA movement_saved;
 END IF;
END $$;
-- +goose StatementEnd

CREATE TABLE IF NOT EXISTS locations (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    business_id uuid NOT NULL REFERENCES businesses,
    UNIQUE(business_id,id),
    name text NOT NULL CHECK(name ~ '[^[:space:]]'),
    UNIQUE(business_id,name)
);
ALTER TABLE locations ENABLE ROW LEVEL SECURITY;
ALTER TABLE locations FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS member ON locations;
CREATE POLICY member ON locations TO casecount_app
    USING (business_id IN (SELECT business_id FROM business_members))
    WITH CHECK (business_id IN (SELECT business_id FROM business_members));
GRANT SELECT, INSERT ON locations TO casecount_app;

CREATE TABLE IF NOT EXISTS containers (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    business_id uuid NOT NULL REFERENCES businesses,
    UNIQUE(business_id,id),
    unit_id uuid NOT NULL,
    kind text NOT NULL CHECK(kind IN ('case','rack')),
    UNIQUE(business_id,unit_id)
);
ALTER TABLE containers ENABLE ROW LEVEL SECURITY;
ALTER TABLE containers FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS member ON containers;
CREATE POLICY member ON containers TO casecount_app
    USING (business_id IN (SELECT business_id FROM business_members))
    WITH CHECK (business_id IN (SELECT business_id FROM business_members));
GRANT SELECT, INSERT ON containers TO casecount_app;

CREATE TABLE IF NOT EXISTS movements (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    business_id uuid NOT NULL REFERENCES businesses,
    UNIQUE(business_id,id),
    client_id uuid NOT NULL,
    request jsonb NOT NULL,
    created_by uuid REFERENCES users ON DELETE SET NULL,
    action text NOT NULL CHECK(action IN ('place','pack','unpack','checkout','return','service','restore','sold','lost')),
    UNIQUE(business_id,client_id)
);
ALTER TABLE movements ENABLE ROW LEVEL SECURITY;
ALTER TABLE movements FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS member ON movements;
CREATE POLICY member ON movements TO casecount_app
    USING (business_id IN (SELECT business_id FROM business_members))
    WITH CHECK (business_id IN (SELECT business_id FROM business_members));
DROP POLICY IF EXISTS author ON movements;
CREATE POLICY author ON movements AS RESTRICTIVE FOR INSERT TO casecount_app
    WITH CHECK (created_by = nullif(current_setting('app.user_id',true),'')::uuid);
GRANT SELECT, INSERT ON movements TO casecount_app;

CREATE TABLE IF NOT EXISTS movement_units (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    business_id uuid NOT NULL REFERENCES businesses,
    UNIQUE(business_id,id),
    movement_id uuid NOT NULL,
    unit_id uuid NOT NULL,
    parent_id uuid CHECK(parent_id <> unit_id),
    location_id uuid,
    job_id uuid,
    destination text NOT NULL CHECK(destination IN ('warehouse','out','missing','service','sold','lost')),
    outcome text NOT NULL CHECK(outcome IN ('none','returned','missing','defective','lost')),
    revision bigint NOT NULL CHECK(revision>0),
    UNIQUE(business_id,movement_id,unit_id),
    UNIQUE(business_id,unit_id,revision),
    FOREIGN KEY(business_id,movement_id) REFERENCES movements(business_id,id),
    FOREIGN KEY(business_id,parent_id) REFERENCES containers(business_id,unit_id),
    FOREIGN KEY(business_id,location_id) REFERENCES locations(business_id,id),
    CHECK(location_id IS NULL OR destination='warehouse'),
    CHECK(parent_id IS NULL OR destination NOT IN ('missing','lost','sold')),
    CHECK((job_id IS NOT NULL) = (destination IN ('out','missing') OR outcome IN ('returned','defective','lost'))),
    CHECK((destination='missing') = (outcome='missing')),
    CHECK(outcome NOT IN ('returned','defective') OR destination='warehouse'),
    CHECK(outcome<>'lost' OR destination='lost')
);
ALTER TABLE movement_units ENABLE ROW LEVEL SECURITY;
ALTER TABLE movement_units FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS member ON movement_units;
CREATE POLICY member ON movement_units TO casecount_app
    USING (business_id IN (SELECT business_id FROM business_members))
    WITH CHECK (business_id IN (SELECT business_id FROM business_members));
GRANT SELECT, INSERT ON movement_units TO casecount_app;

CREATE INDEX IF NOT EXISTS movement_actor ON movements(created_by);
CREATE INDEX IF NOT EXISTS movement_job ON movement_units(business_id,job_id);
CREATE INDEX IF NOT EXISTS movement_parent ON movement_units(business_id,parent_id);
CREATE INDEX IF NOT EXISTS movement_location ON movement_units(business_id,location_id);
ALTER TABLE containers ADD CONSTRAINT container_unit FOREIGN KEY(business_id,unit_id) REFERENCES units(business_id,id);
ALTER TABLE movement_units ADD CONSTRAINT moved_unit FOREIGN KEY(business_id,unit_id) REFERENCES units(business_id,id);
ALTER TABLE movement_units ADD CONSTRAINT movement_source FOREIGN KEY(business_id,job_id) REFERENCES jobs(business_id,id);

CREATE VIEW last_moves WITH (security_invoker=true) AS
 SELECT DISTINCT ON (business_id,unit_id) business_id,unit_id,parent_id,location_id,job_id,destination,outcome,revision
 FROM movement_units ORDER BY business_id,unit_id,revision DESC;
GRANT SELECT ON last_moves TO casecount_app;

-- +goose Down
DROP VIEW last_moves;
ALTER TABLE movement_units DROP CONSTRAINT movement_source;
ALTER TABLE movement_units DROP CONSTRAINT moved_unit;
ALTER TABLE containers DROP CONSTRAINT container_unit;
CREATE SCHEMA movement_saved;
ALTER TABLE movement_units SET SCHEMA movement_saved;
ALTER TABLE movements SET SCHEMA movement_saved;
ALTER TABLE containers SET SCHEMA movement_saved;
ALTER TABLE locations SET SCHEMA movement_saved;
