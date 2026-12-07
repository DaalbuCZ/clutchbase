ALTER TABLE hosts ADD COLUMN workshop_map text NOT NULL DEFAULT '' CHECK (workshop_map = '' OR workshop_map ~ '^[1-9][0-9]{0,19}$');
ALTER TABLE machines ADD COLUMN supports_workshop boolean NOT NULL DEFAULT false;
