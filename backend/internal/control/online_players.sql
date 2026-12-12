-- Names from the game's A2S_PLAYER reply; NULL when the agent does not report them.
ALTER TABLE hosts ADD COLUMN online_players text[];
