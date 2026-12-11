-- Knives, gloves and agents drop too, with weights relative to the gun rarities.
ALTER TABLE skin_drop_rules
    ADD COLUMN weight_knife integer NOT NULL DEFAULT 300 CHECK (weight_knife BETWEEN 0 AND 10000),
    ADD COLUMN weight_gloves integer NOT NULL DEFAULT 200 CHECK (weight_gloves BETWEEN 0 AND 10000),
    ADD COLUMN weight_agent integer NOT NULL DEFAULT 500 CHECK (weight_agent BETWEEN 0 AND 10000);

-- A drop is a gun skin, knife, gloves or agent; administrators can also give one.
ALTER TABLE player_skin_drops
    ADD COLUMN kind text NOT NULL DEFAULT 'weapon' CHECK (kind IN ('weapon', 'knife', 'gloves', 'agent')),
    ADD COLUMN gifted boolean NOT NULL DEFAULT false;
ALTER TABLE player_skin_drops DROP CONSTRAINT player_skin_drops_paint_check;
ALTER TABLE player_skin_drops ADD CONSTRAINT player_skin_drops_paint_check
    CHECK (paint BETWEEN 0 AND 99999 AND (paint > 0 OR kind IN ('knife', 'agent')));
ALTER TABLE player_skin_drops DROP CONSTRAINT player_skin_drops_rarity_check;
ALTER TABLE player_skin_drops ADD CONSTRAINT player_skin_drops_rarity_check
    CHECK ((kind = 'weapon' AND rarity IN ('consumer', 'industrial', 'milspec', 'restricted', 'classified', 'covert')) OR (kind <> 'weapon' AND rarity = kind));
