-- 0068_predictions.sql — what each side of a debate expects to see by some date if it is right: one published figure, the page
-- that gives it, and what each side says it will be. Others object to the measure first; whoever runs the debate then seals it,
-- and nothing in it changes any more. When the date comes somebody reads the figure, the others can contest it, and whoever
-- runs the debate settles it. No status of a claim is worked out from a prediction. It outlives the conclusion of its debate.
CREATE TABLE prediction (
  id           uuid PRIMARY KEY,
  debate_id    uuid NOT NULL REFERENCES debate(id),
  past         boolean NOT NULL,  -- the date was over when it was written: it quotes what was published before then
  measure      text NOT NULL,
  unit         text NOT NULL,
  margin       float8 NOT NULL CHECK (margin >= 0),  -- this close to a threshold, nothing is decided
  start        text,  -- where the figure stands
  url          text,  -- none until somebody finds one
  backup_url   text,
  due          date NOT NULL,
  void_if      text NOT NULL,
  author_id    uuid NOT NULL REFERENCES app_user(id),
  model        text,  -- the language model that wrote it for them, if one did; likewise below
  created_at   timestamptz NOT NULL DEFAULT clock_timestamp(),
  changed_at   timestamptz NOT NULL DEFAULT clock_timestamp(),  -- a forecast written before that has to be given again
  sealed_at    timestamptz,
  outcome      text CHECK (outcome IN ('READ', 'VOID', 'NOT_FOUND')),
  readings     jsonb,  -- api.PredictionReading: several when the measure can be counted in several ways
  result_url   text,
  result_note  text,  -- the words of the page, or why there is no figure
  result_by    uuid REFERENCES app_user(id),
  result_model text,
  result_at    timestamptz,
  settled_by   uuid REFERENCES app_user(id),
  settled_why  text,
  settled_at   timestamptz,
  CHECK (sealed_at IS NULL OR url IS NOT NULL),
  CHECK ((outcome IS NULL) = (result_at IS NULL)),
  CHECK (outcome IS NULL OR sealed_at IS NOT NULL),
  CHECK ((outcome IS NOT DISTINCT FROM 'READ') = (readings IS NOT NULL)),
  CHECK (settled_at IS NULL OR outcome IS NOT NULL)
);
CREATE INDEX prediction_debate_idx ON prediction (debate_id, created_at);
CREATE TRIGGER prediction_live AFTER INSERT OR UPDATE OR DELETE ON prediction FOR EACH ROW EXECUTE FUNCTION debate_row_changed();

CREATE TABLE prediction_forecast (
  id            uuid PRIMARY KEY,
  prediction_id uuid NOT NULL REFERENCES prediction(id) ON DELETE CASCADE,
  debate_id     uuid NOT NULL REFERENCES debate(id),
  side          text NOT NULL,  -- a camp, or whoever made it
  low           float8,  -- the figure is this at least
  high          float8,  -- and this at most
  why           text,  -- none once its author erased it
  said_on       date,  -- when and where it was published, for one about the past
  said_url      text,
  author_id     uuid NOT NULL REFERENCES app_user(id),
  model         text,
  written_at    timestamptz NOT NULL DEFAULT clock_timestamp(),
  afterwards    text,  -- what its author says of it once it missed
  CHECK (low IS NOT NULL OR high IS NOT NULL),
  CHECK (low <= high),
  CHECK ((said_on IS NULL) = (said_url IS NULL))
);
CREATE UNIQUE INDEX prediction_forecast_side_idx ON prediction_forecast (prediction_id, lower(side));
CREATE TRIGGER prediction_forecast_live AFTER INSERT OR UPDATE OR DELETE ON prediction_forecast FOR EACH ROW EXECUTE FUNCTION debate_row_changed();

CREATE TABLE prediction_objection (
  id            uuid PRIMARY KEY,
  prediction_id uuid NOT NULL REFERENCES prediction(id) ON DELETE CASCADE,
  debate_id     uuid NOT NULL REFERENCES debate(id),
  to_result     boolean NOT NULL,  -- to how the figure was read, or else to the measure
  text          text NOT NULL,
  author_id     uuid NOT NULL REFERENCES app_user(id),
  model         text,
  created_at    timestamptz NOT NULL DEFAULT clock_timestamp(),
  reply         text,  -- none once its author erased it
  replied_by    uuid REFERENCES app_user(id),
  reply_model   text,
  replied_at    timestamptz
);
CREATE INDEX prediction_objection_idx ON prediction_objection (prediction_id, created_at);
CREATE TRIGGER prediction_objection_live AFTER INSERT OR UPDATE OR DELETE ON prediction_objection FOR EACH ROW EXECUTE FUNCTION debate_row_changed();
