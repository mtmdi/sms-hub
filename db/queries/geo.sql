-- Reference Iranian geo lookup queries.

-- name: ListActiveIranProvinces :many
SELECT
    province_id,
    province_code,
    name_fa,
    is_active,
    reference_version
FROM public.iran_provinces
WHERE is_active = TRUE
ORDER BY province_id ASC;

-- name: ListActiveIranCitiesByProvince :many
SELECT
    city_id,
    province_id,
    city_code,
    name_fa,
    aliases_fa,
    is_active,
    reference_version
FROM public.iran_cities
WHERE province_id = sqlc.arg(province_id)
  AND is_active = TRUE
ORDER BY city_id ASC;

-- name: ListActiveIranCities :many
SELECT * FROM public.iran_cities WHERE is_active = TRUE ORDER BY city_id ASC;
