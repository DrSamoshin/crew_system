-- A work-related event and the employees taking part (#161). See docs/operations/staff/events.md.

-- +goose Up
-- Carries no money and belongs to no point; it blocks nothing.
CREATE TABLE events (
    id         UUID PRIMARY KEY,
    org_id     UUID NOT NULL REFERENCES organisations (id),
    -- Free text chosen by the manager: the whole description.
    name       VARCHAR(200) NOT NULL,
    starts_at  TIMESTAMPTZ NOT NULL,
    ends_at    TIMESTAMPTZ NOT NULL,
    -- Optional, free text.
    address    TEXT,
    created_by UUID NOT NULL REFERENCES users (id),
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL,
    CHECK (ends_at > starts_at)
);

-- Deleted with the event; an event with none is allowed.
CREATE TABLE event_participants (
    id          UUID PRIMARY KEY,
    event_id    UUID NOT NULL REFERENCES events (id) ON DELETE CASCADE,
    employee_id UUID NOT NULL REFERENCES employees (id),
    created_at  TIMESTAMPTZ NOT NULL,
    updated_at  TIMESTAMPTZ NOT NULL,
    UNIQUE (event_id, employee_id)
);

-- +goose Down
DROP TABLE event_participants;
DROP TABLE events;
