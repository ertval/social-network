-- 000014_user_gender.up.sql
-- No-op: gender already present in 000001 baseline (added in S6-SD-22 retained for migration history)
-- Older DBs created before S6-SD-22 already applied the ALTER via this migration - fresh DBs use baseline
SELECT 1;
