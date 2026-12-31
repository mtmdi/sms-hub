-- ADR-008. The migration runner owns the transaction.
CREATE TABLE businesses (
    business_id UUID PRIMARY KEY,
    code TEXT NOT NULL UNIQUE,
    name_fa TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'ACTIVE' CHECK (status IN ('ACTIVE','SUSPENDED','ARCHIVED')),
    matomo_site_id INTEGER CHECK (matomo_site_id IS NULL OR matomo_site_id > 0),
    matomo_token_ref TEXT,
    default_utm_source TEXT NOT NULL DEFAULT 'sms',
    is_default BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX uq_business_default ON businesses (is_default) WHERE is_default = TRUE;

CREATE TABLE business_domains (
    domain_id UUID PRIMARY KEY,
    business_id UUID NOT NULL REFERENCES public.businesses(business_id),
    hostname TEXT NOT NULL UNIQUE CHECK (hostname = lower(hostname) AND hostname = btrim(hostname) AND hostname <> ''),
    domain_role TEXT NOT NULL CHECK (domain_role IN ('SHORT_LINK','FIRST_PARTY_DESTINATION','MATOMO_TRACKER')),
    is_primary BOOLEAN NOT NULL DEFAULT FALSE,
    status TEXT NOT NULL DEFAULT 'PENDING_DNS' CHECK (status IN ('PENDING_DNS','DNS_VERIFIED','ACTIVE','SUSPENDED')),
    matomo_site_id_override INTEGER CHECK (matomo_site_id_override IS NULL OR matomo_site_id_override > 0),
    tls_status TEXT NOT NULL DEFAULT 'PENDING' CHECK (tls_status IN ('PENDING','ACTIVE','ERROR')),
    verified_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (business_id, domain_id)
);
CREATE UNIQUE INDEX uq_business_primary_short_domain ON business_domains (business_id)
    WHERE domain_role = 'SHORT_LINK' AND is_primary = TRUE AND status = 'ACTIVE';

CREATE TABLE business_sender_lines (
    business_id UUID NOT NULL REFERENCES public.businesses(business_id),
    sender_line_id UUID NOT NULL REFERENCES public.sms_sender_lines(line_id),
    is_default BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (business_id, sender_line_id)
);
CREATE UNIQUE INDEX uq_business_default_sender_line ON business_sender_lines (business_id) WHERE is_default = TRUE;
CREATE INDEX ix_business_lines_sender ON business_sender_lines (sender_line_id);

CREATE TABLE contact_business_consents (
    contact_id UUID NOT NULL REFERENCES public.contacts(contact_id),
    business_id UUID NOT NULL REFERENCES public.businesses(business_id),
    opted_out BOOLEAN NOT NULL DEFAULT FALSE,
    opted_out_at TIMESTAMPTZ,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (contact_id, business_id)
);
CREATE INDEX ix_business_consents_lookup ON contact_business_consents (business_id, opted_out, contact_id);

ALTER TABLE public.campaigns
    ADD COLUMN business_id UUID REFERENCES public.businesses(business_id),
    ADD COLUMN short_domain_id UUID REFERENCES public.business_domains(domain_id),
    ADD CONSTRAINT fk_campaign_business_domain FOREIGN KEY (business_id, short_domain_id)
        REFERENCES public.business_domains(business_id, domain_id),
    ADD CONSTRAINT ck_campaign_domain_scope CHECK (short_domain_id IS NULL OR business_id IS NOT NULL);
CREATE INDEX ix_campaign_business ON campaigns (business_id);
CREATE INDEX ix_campaign_short_domain ON campaigns (short_domain_id);

ALTER TABLE public.short_links ADD COLUMN short_domain_host TEXT NOT NULL DEFAULT '';
ALTER TABLE public.edge_short_links ADD COLUMN short_domain_host TEXT NOT NULL DEFAULT '';
CREATE UNIQUE INDEX uq_short_links_host_code ON short_links (short_domain_host, short_code) WHERE short_domain_host <> '';
CREATE UNIQUE INDEX uq_edge_short_links_host_code ON edge_short_links (short_domain_host, short_code) WHERE short_domain_host <> '';

ALTER TABLE public.click_events ADD COLUMN business_id UUID REFERENCES public.businesses(business_id);
ALTER TABLE public.consent_audit_logs ADD COLUMN business_id UUID REFERENCES public.businesses(business_id);
ALTER TABLE public.otp_client_apps ADD COLUMN business_id UUID REFERENCES public.businesses(business_id);
CREATE INDEX ix_click_events_business ON click_events (business_id, clicked_at);
CREATE INDEX ix_consent_audit_business ON consent_audit_logs (business_id, contact_id);
CREATE INDEX ix_otp_client_business ON otp_client_apps (business_id);

-- Preserve sqlc 1.31's five-field ResolveEdgeCode return type until the
-- host-aware query and its Go interface are upgraded together in PR #29.
DO $projection$
BEGIN
CREATE OR REPLACE VIEW public.v_edge_short_links WITH (security_barrier = true) AS
SELECT short_code, destination_url, utm_params, opaque_click_token, expires_at, short_domain_host
FROM public.edge_short_links
WHERE is_active;
END;
$projection$;

CREATE VIEW public.v_edge_active_domains WITH (security_barrier = true) AS
SELECT hostname, domain_role
FROM public.business_domains d JOIN public.businesses b USING (business_id)
WHERE d.status = 'ACTIVE' AND b.status = 'ACTIVE';
