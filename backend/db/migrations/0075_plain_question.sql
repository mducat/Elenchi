-- 0075_plain_question.sql — a claim said in short and plain words, to ask readers whether they agree with it.
-- An agent of an exchange writes it, never in place of the claim. It holds for one version, and never changes: what readers
-- answered to it is known by the version. Other words of the claim have none until one is written for them.
CREATE TABLE plain_question (
  statement_id uuid PRIMARY KEY REFERENCES statement(id),
  text         text NOT NULL,
  exchange_id  uuid NOT NULL REFERENCES llm_exchange(id),
  created_at   timestamptz NOT NULL DEFAULT now()
);
