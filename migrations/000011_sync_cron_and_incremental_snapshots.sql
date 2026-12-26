-- +goose Up
-- Expand sync_targets scheduling to support standard 5-field Cron expressions
-- and flexible debounce windows (10s..3600s) for both readable mirrors and incremental full snapshots.

-- +goose StatementBegin
DO $$
DECLARE
    c RECORD;
BEGIN
    FOR c IN
        SELECT conname
        FROM pg_constraint
        WHERE conrelid = 'sync_targets'::regclass
          AND contype = 'c'
          AND (
              pg_get_constraintdef(oid) ILIKE '%schedule_preset%'
              OR pg_get_constraintdef(oid) ILIKE '%debounce_sec%'
          )
    LOOP
        EXECUTE format('ALTER TABLE sync_targets DROP CONSTRAINT %I', c.conname);
    END LOOP;
END $$;
-- +goose StatementEnd

ALTER TABLE sync_targets
    ADD CONSTRAINT sync_targets_schedule_preset_check
        CHECK (schedule_preset IN ('manual', 'on_change', 'cron', 'every_6h', 'daily_03', 'weekly_sun_03')),
    ADD CONSTRAINT sync_targets_debounce_sec_check
        CHECK (debounce_sec BETWEEN 10 AND 3600);

-- +goose Down
SELECT 'forward-only migration';
