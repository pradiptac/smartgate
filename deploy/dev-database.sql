-- Development logins, one per program. Run by the PostgreSQL container when it creates
-- its volume. In production, create the logins yourself with your own secrets: see
-- docs/operations/deployment.md.
CREATE ROLE gatepass_app NOLOGIN NOBYPASSRLS;
CREATE ROLE gatepass_worker NOLOGIN NOBYPASSRLS;
CREATE ROLE gatepass_platform NOLOGIN NOBYPASSRLS;
CREATE ROLE dev_api LOGIN PASSWORD 'dev' IN ROLE gatepass_app;
CREATE ROLE dev_worker LOGIN PASSWORD 'dev' IN ROLE gatepass_worker;
CREATE ROLE dev_platform LOGIN PASSWORD 'dev' IN ROLE gatepass_platform;
CREATE DATABASE gatepass;
