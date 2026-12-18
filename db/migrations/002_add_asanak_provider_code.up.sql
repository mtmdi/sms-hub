-- Incremental migration 002: add ASANAK to public.sms_providers.provider_code CHECK constraint.
-- Pure PostgreSQL 16 DDL executed as non-superuser migrator/table owner (zero psql directives).

ALTER TABLE public.sms_providers
    DROP CONSTRAINT IF EXISTS sms_providers_provider_code_check,
    ADD CONSTRAINT sms_providers_provider_code_check
        CHECK (provider_code IN ('KAVENEGAR', 'MELIPAYAMAK', 'FARAZSMS_IPPANEL', 'SMS_IR', 'GHASEDAK', 'ASANAK'));
