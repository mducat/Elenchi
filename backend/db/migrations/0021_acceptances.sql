-- 0021_acceptances.sql — the claims and the arguments somebody accepts, for themselves.
-- Nobody else reads them: no trigger announces them to the debate, and no event records them.

CREATE TABLE acceptance (
  user_id      uuid NOT NULL REFERENCES app_user(id),
  statement_id uuid REFERENCES statement(id),  -- root of the version chain
  inference_id uuid REFERENCES inference(id),  -- with the claims it links
  accepted_at  timestamptz NOT NULL DEFAULT now(),  -- in the words of that time
  CHECK ((statement_id IS NULL) <> (inference_id IS NULL)),
  UNIQUE (user_id, statement_id),
  UNIQUE (user_id, inference_id)
);
