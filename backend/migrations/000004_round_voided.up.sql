ALTER TABLE rounds DROP CONSTRAINT IF EXISTS rounds_phase_check;
ALTER TABLE rounds ADD CONSTRAINT rounds_phase_check
    CHECK (phase IN ('betting', 'locked', 'settled', 'voided'));
