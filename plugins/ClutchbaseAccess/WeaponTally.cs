namespace ClutchbaseAccess;

public sealed record WeaponStat(string Weapon, int Kills, int Damage);

/// Live-phase kills and damage per player and weapon for one match setup. The
/// control plane uses them to pick which weapons a player's skin drops are for.
public sealed class WeaponTally
{
    public const int MaxWeapons = 48;
    private readonly Dictionary<string, Dictionary<string, (int Kills, int Damage)>> players = new(StringComparer.Ordinal);
    public string SetupId { get; private set; } = "";

    /// Starts counting for a setup; counts from another setup are discarded.
    public void Begin(string setupId)
    {
        if (setupId == SetupId) return;
        SetupId = setupId;
        players.Clear();
    }

    /// Normalizes a player_death/player_hurt weapon name; "" when unusable.
    public static string Name(string? weapon)
    {
        string name = (weapon ?? "").StartsWith("weapon_", StringComparison.Ordinal) ? weapon![7..] : weapon ?? "";
        return name.Length is > 0 and <= 40 && name.All(c => c is (>= 'a' and <= 'z') or (>= '0' and <= '9') or '_') ? name : "";
    }

    public void Add(string steamId, string? weapon, int kills, int damage)
    {
        string name = Name(weapon);
        if (SetupId == "" || name == "" || steamId.Length != 17 || !steamId.All(char.IsAsciiDigit) || kills < 0 || damage < 0) return;
        if (!players.TryGetValue(steamId, out var weapons)) {
            if (players.Count >= 64) return;
            players[steamId] = weapons = new(StringComparer.Ordinal);
        }
        if (!weapons.TryGetValue(name, out var stat)) {
            if (weapons.Count >= MaxWeapons) return;
            stat = (0, 0);
        }
        weapons[name] = (Math.Min(999, stat.Kills + kills), Math.Min(99999, stat.Damage + Math.Min(damage, 100)));
    }

    /// The player's statistics sorted by weapon name, or null when there are none.
    public WeaponStat[]? For(string steamId) =>
        players.TryGetValue(steamId, out var weapons) && weapons.Count > 0
            ? weapons.OrderBy(w => w.Key, StringComparer.Ordinal).Select(w => new WeaponStat(w.Key, w.Value.Kills, w.Value.Damage)).ToArray()
            : null;
}
