-- name: InsertEvent :one
INSERT INTO events (id, org_id, name, starts_at, ends_at, address, created_by, created_at, updated_at)
VALUES (gen_random_uuid(), @org_id, @name, @starts_at, @ends_at, @address, @created_by, @now, @now)
RETURNING id;

-- name: LockEvent :one
-- The event of the organisation, locked until the transaction ends.
SELECT id, name, starts_at, ends_at, address FROM events WHERE org_id = @org_id AND id = @id FOR UPDATE;

-- name: UpdateEvent :exec
UPDATE events
SET name = @name, starts_at = @starts_at, ends_at = @ends_at, address = @address, updated_at = @now
WHERE id = @id;

-- name: DeleteEvent :exec
-- Its participants go with it.
DELETE FROM events WHERE id = $1;

-- name: EventParticipantRows :many
SELECT id, employee_id FROM event_participants WHERE event_id = $1 ORDER BY employee_id;

-- name: InsertEventParticipant :one
INSERT INTO event_participants (id, event_id, employee_id, created_at, updated_at)
VALUES (gen_random_uuid(), @event_id, @employee_id, @now, @now)
RETURNING id;

-- name: DeleteEventParticipant :exec
DELETE FROM event_participants WHERE id = $1;

-- name: EmployeesWithValidRole :many
-- Those of the employees who belong to the organisation and hold a role of it valid on the day.
SELECT DISTINCT e.id
FROM employees e
JOIN employee_roles er ON er.employee_id = e.id
JOIN roles r ON r.id = er.role_id
WHERE e.org_id = @org_id
  AND r.org_id = @org_id
  AND e.id = ANY(@employee_ids::uuid[])
  AND er.starts_on <= @day
  AND (er.ends_on IS NULL OR er.ends_on >= @day);
