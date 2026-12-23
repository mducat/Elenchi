-- 0006_answer_assessment.sql — peer assessment of answers to critical questions
-- (§4.1: "answered" means a response exists; whether it settles the question is a
-- separate, attributable judgement). One verdict per assessor per answer.
CREATE TYPE answer_verdict AS ENUM ('SETTLES', 'PARTLY', 'DOES_NOT_SETTLE');

CREATE TABLE cq_assessment (
  id                   uuid PRIMARY KEY,
  critical_question_id uuid NOT NULL REFERENCES critical_question(id),
  answer_statement_id  uuid NOT NULL REFERENCES statement(id),
  assessor_id          uuid NOT NULL REFERENCES app_user(id),
  verdict              answer_verdict NOT NULL,
  note                 text,
  created_at           timestamptz NOT NULL DEFAULT now(),
  updated_at           timestamptz NOT NULL DEFAULT now(),
  UNIQUE (critical_question_id, answer_statement_id, assessor_id)
);
CREATE INDEX cq_assessment_question_idx ON cq_assessment (critical_question_id, answer_statement_id);

-- critical_question.answer_assessment now takes one of:
-- UNASSESSED | SETTLED | PARTLY_SETTLED | NOT_SETTLED | DISPUTED
ALTER TABLE critical_question ADD CONSTRAINT critical_question_assessment_chk
  CHECK (answer_assessment IN ('UNASSESSED', 'SETTLED', 'PARTLY_SETTLED', 'NOT_SETTLED', 'DISPUTED'));
