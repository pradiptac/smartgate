-- One login for each program, as in docs/operations/deployment.md. Runs after the
-- migrations, which create the groups, and can run again.
\getenv api GATEPASS_API_DATABASE_PASSWORD
\getenv jobs GATEPASS_WORKER_DATABASE_PASSWORD
\getenv ops GATEPASS_PLATFORM_DATABASE_PASSWORD
SELECT format('CREATE ROLE %I LOGIN IN ROLE %I', login, team)
FROM (VALUES ('gatepass_api', 'gatepass_app'), ('gatepass_jobs', 'gatepass_worker'), ('gatepass_ops', 'gatepass_platform')) AS wanted (login, team)
WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = login)
\gexec
ALTER ROLE gatepass_api PASSWORD :'api';
ALTER ROLE gatepass_jobs PASSWORD :'jobs';
ALTER ROLE gatepass_ops PASSWORD :'ops';

-- Reads everything for backups, and can change nothing.
\getenv backup GATEPASS_BACKUP_DATABASE_PASSWORD
SELECT 'CREATE ROLE gatepass_backup LOGIN BYPASSRLS IN ROLE pg_read_all_data'
WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'gatepass_backup')
\gexec
ALTER ROLE gatepass_backup PASSWORD :'backup';
