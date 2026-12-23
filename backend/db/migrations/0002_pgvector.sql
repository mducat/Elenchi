-- 0002_pgvector.sql — semantic candidate retrieval (§3.3 Storage, §6.4).
-- Optional: skipped (with a NOTICE) when the pgvector extension is not installed.
-- Similarity only ever produces DUPLICATE_OF *candidates*; identity is a human decision.
DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM pg_available_extensions WHERE name = 'vector') THEN
    CREATE EXTENSION IF NOT EXISTS vector;
    -- Embeddings are kept in a side table so they can be isolated, encrypted
    -- or dropped for privacy without touching the statement rows (§4.7).
    EXECUTE $ddl$
      CREATE TABLE IF NOT EXISTS statement_embedding (
        statement_id     uuid PRIMARY KEY REFERENCES statement(id),
        embedding        vector(1536) NOT NULL,
        embedder_version text NOT NULL,
        created_at       timestamptz NOT NULL DEFAULT now()
      )
    $ddl$;
    EXECUTE 'CREATE INDEX IF NOT EXISTS statement_embedding_hnsw ON statement_embedding USING hnsw (embedding vector_cosine_ops)';
  ELSE
    RAISE NOTICE 'pgvector not available: semantic duplicate search disabled (pg_trgm fallback in use)';
  END IF;
END $$;
