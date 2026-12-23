-- 0003_age.sql — Apache AGE graph projection (§3.3 Storage, ADR-006).
-- The relational tables stay the source of truth; the AGE graph is a rebuildable
-- projection (App. E #11) refreshed by the worker (see internal/store/graphproj.go).
-- Optional: skipped (with a NOTICE) when AGE is not installed.
--
-- The graph is named argument_graph, NOT after the application: AGE creates a schema with
-- the graph's name, and a schema named like the database role ("elenchi") would come first
-- in the default search_path ("$user", public) and capture every table created afterwards.
DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM pg_available_extensions WHERE name = 'age') THEN
    CREATE EXTENSION IF NOT EXISTS age;
    EXECUTE 'LOAD ''age''';
    IF NOT EXISTS (SELECT 1 FROM ag_catalog.ag_graph WHERE name = 'argument_graph') THEN
      PERFORM ag_catalog.create_graph('argument_graph');
    END IF;
  ELSE
    RAISE NOTICE 'Apache AGE not available: graph traversals fall back to recursive SQL';
  END IF;
END $$;
