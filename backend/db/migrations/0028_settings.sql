-- 0028_settings.sql — the rules that a debate or a person can change (`DebateSettings` and
-- `UserSettings` in openapi.yaml). What is not there keeps its default. Those of a person are in
-- app_user.settings, since 0001.
ALTER TABLE debate ADD COLUMN settings jsonb NOT NULL DEFAULT '{}';
