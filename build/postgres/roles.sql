-- SPDX-License-Identifier: Elastic-2.0
CREATE ROLE casecount_migrate LOGIN BYPASSRLS;
CREATE ROLE casecount_app LOGIN NOBYPASSRLS;
CREATE ROLE casecount_accounts LOGIN NOBYPASSRLS;
GRANT CREATE ON DATABASE casecount TO casecount_migrate;
GRANT CREATE ON SCHEMA public TO casecount_migrate;
