-- +goose Up
CREATE TABLE companies (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants (id),
    name TEXT NOT NULL,
    legal_name TEXT,
    status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'inactive')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id)
);
CREATE UNIQUE INDEX companies_name_idx ON companies (tenant_id, lower(name));
CALL app.protect_tenant_table('companies');

CREATE TABLE locations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants (id),
    company_id UUID NOT NULL,
    name TEXT NOT NULL,
    code TEXT,
    timezone TEXT NOT NULL DEFAULT 'Asia/Kolkata',
    address JSONB,
    status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'inactive')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    FOREIGN KEY (tenant_id, company_id) REFERENCES companies (tenant_id, id)
);
CREATE UNIQUE INDEX locations_name_idx ON locations (tenant_id, company_id, lower(name));
CREATE UNIQUE INDEX locations_code_idx ON locations (tenant_id, lower(code)) WHERE code IS NOT NULL;
CALL app.protect_tenant_table('locations');

CREATE TABLE buildings (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants (id),
    location_id UUID NOT NULL,
    name TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'inactive')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    FOREIGN KEY (tenant_id, location_id) REFERENCES locations (tenant_id, id)
);
CREATE UNIQUE INDEX buildings_name_idx ON buildings (tenant_id, location_id, lower(name));
CALL app.protect_tenant_table('buildings');

CREATE TABLE floors (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants (id),
    building_id UUID NOT NULL,
    name TEXT NOT NULL,
    level INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    FOREIGN KEY (tenant_id, building_id) REFERENCES buildings (tenant_id, id)
);
CREATE UNIQUE INDEX floors_name_idx ON floors (tenant_id, building_id, lower(name));
CALL app.protect_tenant_table('floors');

CREATE TABLE departments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants (id),
    company_id UUID NOT NULL,
    name TEXT NOT NULL,
    code TEXT,
    status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'inactive')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    UNIQUE (tenant_id, company_id, id),
    FOREIGN KEY (tenant_id, company_id) REFERENCES companies (tenant_id, id)
);
CREATE UNIQUE INDEX departments_name_idx ON departments (tenant_id, company_id, lower(name));
CALL app.protect_tenant_table('departments');

CREATE TABLE employees (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants (id),
    company_id UUID NOT NULL,
    department_id UUID,
    employee_code TEXT,
    full_name TEXT NOT NULL,
    designation TEXT,
    work_email TEXT CHECK (work_email = lower(work_email)),
    work_mobile TEXT CHECK (work_mobile ~ '^\+[1-9][0-9]{6,14}$'),
    accepts_visitors BOOLEAN NOT NULL DEFAULT true,
    status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'inactive', 'suspended')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    FOREIGN KEY (tenant_id, company_id) REFERENCES companies (tenant_id, id),
    -- Three columns, so that the department must belong to the employee's own company.
    FOREIGN KEY (tenant_id, company_id, department_id) REFERENCES departments (tenant_id, company_id, id)
);
CREATE UNIQUE INDEX employees_code_idx ON employees (tenant_id, company_id, lower(employee_code))
    WHERE employee_code IS NOT NULL;
CREATE UNIQUE INDEX employees_email_idx ON employees (tenant_id, work_email) WHERE work_email IS NOT NULL;
CREATE INDEX employees_name_idx ON employees (tenant_id, lower(full_name) text_pattern_ops);
CREATE INDEX employees_department_idx ON employees (tenant_id, department_id);
CALL app.protect_tenant_table('employees');

CREATE TABLE employee_location_assignments (
    tenant_id UUID NOT NULL REFERENCES tenants (id),
    employee_id UUID NOT NULL,
    location_id UUID NOT NULL,
    is_primary BOOLEAN NOT NULL DEFAULT false,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, employee_id, location_id),
    FOREIGN KEY (tenant_id, employee_id) REFERENCES employees (tenant_id, id),
    FOREIGN KEY (tenant_id, location_id) REFERENCES locations (tenant_id, id)
);
CREATE UNIQUE INDEX one_primary_location_per_employee
    ON employee_location_assignments (tenant_id, employee_id) WHERE is_primary;
CREATE INDEX employee_location_assignments_location_idx
    ON employee_location_assignments (tenant_id, location_id);
CALL app.protect_tenant_table('employee_location_assignments', 'SELECT, INSERT, UPDATE, DELETE');

CREATE TABLE gates (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants (id),
    location_id UUID NOT NULL,
    building_id UUID,
    name TEXT NOT NULL,
    gate_type TEXT NOT NULL CHECK (gate_type IN ('entry', 'exit', 'both')),
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    FOREIGN KEY (tenant_id, location_id) REFERENCES locations (tenant_id, id),
    FOREIGN KEY (tenant_id, building_id) REFERENCES buildings (tenant_id, id)
);
CREATE UNIQUE INDEX gates_name_idx ON gates (tenant_id, location_id, lower(name));
CALL app.protect_tenant_table('gates');

CREATE TABLE reception_desks (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants (id),
    location_id UUID NOT NULL,
    building_id UUID,
    name TEXT NOT NULL,
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    FOREIGN KEY (tenant_id, location_id) REFERENCES locations (tenant_id, id),
    FOREIGN KEY (tenant_id, building_id) REFERENCES buildings (tenant_id, id)
);
CREATE UNIQUE INDEX reception_desks_name_idx ON reception_desks (tenant_id, location_id, lower(name));
CALL app.protect_tenant_table('reception_desks');

-- Provisioning creates the default company, location, desk and gate. These grants give
-- no cross-tenant access: tenant_isolation still applies to the platform role here.
GRANT SELECT, INSERT ON companies, locations, employees, employee_location_assignments,
    gates, reception_desks TO gatepass_platform;

-- +goose Down
DROP TABLE reception_desks, gates, employee_location_assignments, employees, departments,
    floors, buildings, locations, companies;
