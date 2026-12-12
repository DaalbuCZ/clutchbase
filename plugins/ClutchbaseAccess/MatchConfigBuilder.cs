namespace ClutchbaseAccess;

public static class MatchConfigBuilder
{
    public static object Build(string map, string[] maps, string[] mapSides, int playersPerSide, Dictionary<string, string> ct, Dictionary<string, string> t, bool overtime, bool manualReady = false, string? gameDirectory = null, string? setupId = null)
    {
        if (playersPerSide < 1 || playersPerSide > 5 || ct.Count < 1 || t.Count < 1 || ct.Count > playersPerSide || t.Count > playersPerSide)
            throw new ArgumentException("Invalid match roster");
        if ((maps.Length != 1 && maps.Length != 3 && maps.Length != 5) || maps[0] != map || mapSides.Length != maps.Length || maps.Distinct().Count() != maps.Length || maps.Any(x => !MapPolicy.IsIdentifier(x)) || mapSides.Any(x => x != "team1_ct" && x != "team1_t"))
            throw new ArgumentException("Invalid match series");
        MapPolicy.RequireLoadable(maps, gameDirectory);
        if (setupId != null && !RuntimeEvidence.ValidId(setupId)) throw new ArgumentException("Invalid setup ID");
        // For balanced teams, joining both assigned sides is the in-game ready action.
        // Keep manual readiness for uneven teams so the smaller side cannot start
        // the game while rostered players are still joining the larger side.
        return new {
            team1 = new { name = "CT", players = ct },
            team2 = new { name = "T", players = t },
            num_maps = maps.Length, maplist = maps, map_sides = mapSides, clinch_series = true,
            players_per_team = Math.Min(ct.Count, t.Count),
            min_players_to_ready = Math.Min(ct.Count, t.Count),
            cvars = Cvars(manualReady, ct.Count == t.Count, overtime, setupId)
        };
    }

    // Each setup records into its own folder so the agent uploads only that
    // match's demos once its result is acknowledged.
    private static Dictionary<string, string> Cvars(bool manualReady, bool balanced, bool overtime, string? setupId)
    {
        var cvars = new Dictionary<string, string> {
            ["matchzy_ready_mode"] = !manualReady && balanced ? "1" : "0",
            ["mp_overtime_enable"] = overtime ? "1" : "0"
        };
        if (setupId != null) {
            cvars["matchzy_demo_recording_enabled"] = "1";
            cvars["matchzy_demo_path"] = "ClutchbaseDemos/" + setupId + "/";
        }
        return cvars;
    }
}
