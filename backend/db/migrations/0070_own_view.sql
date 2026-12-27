-- 0070_own_view.sql — where somebody stands in a debate: what they answered about its points, for themselves.
-- Nobody else reads it: no trigger announces it to the debate, and no event records it. It is written and read
-- whole, as the OwnChoices of openapi.yaml, whose claims are versions: other words are asked again.

CREATE TABLE own_view (
  user_id    uuid NOT NULL REFERENCES app_user(id),
  debate_id  uuid NOT NULL REFERENCES debate(id),
  choices    jsonb NOT NULL,
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (user_id, debate_id)
);
