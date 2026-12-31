-- name: BusinessActive :one
SELECT EXISTS(SELECT FROM businesses WHERE business_id=$1 AND status='ACTIVE');

-- name: BusinessRoute :one
SELECT d.domain_id,d.hostname FROM business_domains d
WHERE d.business_id=$1 AND d.domain_role='SHORT_LINK' AND d.status='ACTIVE'
AND CASE WHEN sqlc.narg(domain_id)::uuid IS NULL THEN d.is_primary ELSE d.domain_id=sqlc.narg(domain_id)::uuid END;

-- name: BusinessLine :one
SELECT EXISTS(SELECT FROM business_sender_lines b JOIN sms_sender_lines l ON b.sender_line_id=l.line_id
WHERE b.business_id=$1 AND b.sender_line_id=$2 AND l.is_active AND l.line_type='PROMOTIONAL');

-- name: BusinessDestination :one
SELECT EXISTS(SELECT FROM business_domains WHERE business_id=$1 AND hostname=$2 AND domain_role='FIRST_PARTY_DESTINATION' AND status='ACTIVE');
