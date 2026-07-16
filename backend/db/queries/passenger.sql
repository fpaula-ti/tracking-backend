-- Module 07 — queries espelhando backend/internal/passenger/infrastructure/* (E2 sqlc).
-- name: PassengerInsert :exec
INSERT INTO passengers (
    id, tenant_id, user_id, client_id, pickup_point_id, name, document,
    residential_street, residential_number, residential_neighborhood,
    residential_city, residential_state, residential_zip,
    residential_lat, residential_lng, geocode_quality, photo_url, status, notes
) VALUES (
    @id, @tenant_id, @user_id, @client_id, @pickup_point_id, @name, @document,
    @residential_street, @residential_number, @residential_neighborhood,
    @residential_city, @residential_state, @residential_zip,
    @residential_lat, @residential_lng, @geocode_quality::varchar, @photo_url, @status::varchar, @notes
);

-- name: PassengerGetByID :one
SELECT p.id, p.tenant_id, p.user_id, p.client_id, p.pickup_point_id, pp.route_id,
       p.name, p.document, p.residential_street, p.residential_number, p.residential_neighborhood,
       p.residential_city, p.residential_state, p.residential_zip,
       p.residential_lat, p.residential_lng, p.geocode_quality, p.photo_url, p.status, p.notes,
       p.created_at, p.updated_at
FROM passengers p
INNER JOIN pickup_points pp ON pp.id = p.pickup_point_id AND pp.tenant_id = p.tenant_id
WHERE p.tenant_id = @tenant_id AND p.id = @id;

-- name: PickupPointInsert :exec
INSERT INTO pickup_points (
    id, tenant_id, route_id, sequence_order, reference_name, address_description, lat, lng
) VALUES (
    @id, @tenant_id, @route_id, @sequence_order, @reference_name, @address_description, @lat::numeric, @lng::numeric
);

-- name: PickupPointsListByRoute :many
SELECT id, tenant_id, route_id, sequence_order, reference_name, address_description,
       lat::float8 AS lat, lng::float8 AS lng, created_at, updated_at
FROM pickup_points
WHERE tenant_id = @tenant_id AND route_id = @route_id
ORDER BY sequence_order ASC, id ASC;
