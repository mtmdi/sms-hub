-- Revert incremental migration 002: restore 5-value provider_code CHECK constraint on public.sms_providers.
-- Any ASANAK rows must be removed or reassigned before reverting this migration.

ALTER TABLE public.sms_providers
    DROP CONSTRAINT IF EXISTS sms_providers_provider_code_check,
    ADD CONSTRAINT sms_providers_provider_code_check
        CHECK (provider_code IN ('KAVENEGAR', 'MELIPAYAMAK', 'FARAZSMS_IPPANEL', 'SMS_IR', 'GHASEDAK'));
