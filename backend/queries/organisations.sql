-- name: PlatformOrganisations :many
-- Every organisation of the platform whose name contains the search, with its number of
-- employees: those holding a role valid on the day (a former employee holds none).
SELECT o.id, o.name, o.created_at, o.is_active,
       count(DISTINCT e.id) FILTER (WHERE er.id IS NOT NULL) AS employees
FROM organisations o
LEFT JOIN employees e ON e.org_id = o.id
LEFT JOIN employee_roles er ON er.employee_id = e.id
  AND er.starts_on <= @day AND (er.ends_on IS NULL OR er.ends_on >= @day)
WHERE @search::text = '' OR o.name ILIKE '%' || @search::text || '%' ESCAPE '\'
GROUP BY o.id
ORDER BY o.name, o.id;

-- name: OrganisationForUpdate :one
SELECT id, name, is_active FROM organisations WHERE id = $1 FOR UPDATE;

-- name: SetOrganisationActive :exec
UPDATE organisations SET is_active = $2, updated_at = $3 WHERE id = $1;
