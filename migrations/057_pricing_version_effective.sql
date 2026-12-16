-- owner: finops
-- Price versions are immutable. Activation records the effective window so the
-- Console and auditors can distinguish creation time from when rates applied.
ALTER TABLE pricing_versions ADD COLUMN effective_from TIMESTAMPTZ;
ALTER TABLE pricing_versions ADD COLUMN effective_to TIMESTAMPTZ;
UPDATE pricing_versions SET effective_from = created_at WHERE effective_from IS NULL;
