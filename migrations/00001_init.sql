-- +goose Up
-- +goose StatementBegin
CREATE TABLE departments (
    id BIGSERIAL PRIMARY KEY,
    name VARCHAR(200) NOT NULL,
    parent_id BIGINT NULL REFERENCES departments(id) ON UPDATE CASCADE ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT departments_name_not_blank CHECK (char_length(btrim(name)) BETWEEN 1 AND 200),
    CONSTRAINT departments_parent_not_self CHECK (parent_id IS NULL OR parent_id <> id)
);

CREATE INDEX departments_parent_id_idx ON departments(parent_id);
CREATE UNIQUE INDEX departments_parent_name_unique_idx
    ON departments (COALESCE(parent_id, 0), lower(name));

CREATE TABLE employees (
    id BIGSERIAL PRIMARY KEY,
    department_id BIGINT NOT NULL REFERENCES departments(id) ON UPDATE CASCADE ON DELETE CASCADE,
    full_name VARCHAR(200) NOT NULL,
    position VARCHAR(200) NOT NULL,
    hired_at DATE NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT employees_full_name_not_blank CHECK (char_length(btrim(full_name)) BETWEEN 1 AND 200),
    CONSTRAINT employees_position_not_blank CHECK (char_length(btrim(position)) BETWEEN 1 AND 200)
);

CREATE INDEX employees_department_id_idx ON employees(department_id);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS employees;
DROP INDEX IF EXISTS departments_parent_name_unique_idx;
DROP INDEX IF EXISTS departments_parent_id_idx;
DROP TABLE IF EXISTS departments;
-- +goose StatementEnd
