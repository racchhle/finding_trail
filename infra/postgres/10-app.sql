\getenv app_password FINDINGTRAIL_DB_PASSWORD
SELECT format('CREATE ROLE findingtrail_app LOGIN PASSWORD %L', :'app_password')
WHERE NOT EXISTS (SELECT FROM pg_roles WHERE rolname='findingtrail_app')
\gexec
SELECT 'CREATE DATABASE findingtrail OWNER findingtrail_app'
WHERE NOT EXISTS (SELECT FROM pg_database WHERE datname='findingtrail')
\gexec