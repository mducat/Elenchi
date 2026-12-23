-- Extensions need superuser rights; create them once at cluster init so the
-- application role does not need to be superuser in production.
CREATE EXTENSION IF NOT EXISTS pg_trgm;
CREATE EXTENSION IF NOT EXISTS vector;
CREATE EXTENSION IF NOT EXISTS age;
