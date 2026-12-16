-- Token pricing moved from the provider to each provider model, and the flat
-- input_price_per_million / output_price_per_million pair became the cost_*
-- columns (cost_input / cost_output / cost_cache_read / cost_cache_write and
-- tiered cost_tiers). Seed the new flat columns from the legacy pair, then
-- retire the legacy columns on both tables.

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM information_schema.columns
               WHERE table_name = 'provider_models' AND column_name = 'input_price_per_million') THEN
        UPDATE provider_models
        SET cost_input = input_price_per_million, cost_output = output_price_per_million
        WHERE cost_input = 0 AND cost_output = 0;
        ALTER TABLE provider_models DROP COLUMN input_price_per_million;
        ALTER TABLE provider_models DROP COLUMN output_price_per_million;
    END IF;
END $$;

ALTER TABLE providers DROP COLUMN IF EXISTS input_price_per_million;
ALTER TABLE providers DROP COLUMN IF EXISTS output_price_per_million;
