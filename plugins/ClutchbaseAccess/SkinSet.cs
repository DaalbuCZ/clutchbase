using System.Text.Json;
using System.Text.RegularExpressions;

namespace ClutchbaseAccess;

public sealed record SkinPaint(int D, int P, int S, double W);
public sealed record PlayerSkins(string SteamId, SkinPaint[]? Ct = null, SkinPaint[]? T = null,
    SkinPaint? CtKnife = null, SkinPaint? TKnife = null, SkinPaint? CtGloves = null, SkinPaint? TGloves = null,
    string? CtAgent = null, string? TAgent = null);
public sealed record SkinDrop(long Id, long At, string SteamId, string Name, string Rarity, bool Gift = false);
public sealed record SkinsFile(string Hash, PlayerSkins[] Players, SkinDrop[]? Drops = null);

/// The gun finishes, knife, gloves and agent the control plane chose for each
/// player and team, and recent drops to announce. The agent writes them to
/// skins.json; an invalid file loads nothing.
public sealed partial class SkinSet
{
    public const long MaxFileBytes = 4 << 20;
    private static readonly JsonSerializerOptions Json = new() { PropertyNamingPolicy = JsonNamingPolicy.CamelCase };
    private readonly Dictionary<(ulong SteamId, bool Ct, int DefIndex), SkinPaint> paints = new();
    private readonly Dictionary<(ulong SteamId, bool Ct), SkinPaint> knives = new();
    private readonly Dictionary<(ulong SteamId, bool Ct), SkinPaint> gloves = new();
    private readonly Dictionary<(ulong SteamId, bool Ct), string> agents = new();
    private readonly Dictionary<ulong, string> entries = new();
    public string Hash { get; }
    public IReadOnlyList<SkinDrop> Drops { get; }
    public static readonly SkinSet Empty = new("", [], []);

    private SkinSet(string hash, PlayerSkins[] players, SkinDrop[] drops)
    {
        Hash = hash;
        Drops = drops;
        foreach (var player in players) {
            ulong steam = ulong.Parse(player.SteamId, System.Globalization.CultureInfo.InvariantCulture);
            entries[steam] = JsonSerializer.Serialize(player, Json);
            foreach (var paint in player.Ct ?? []) paints[(steam, true, paint.D)] = paint;
            foreach (var paint in player.T ?? []) paints[(steam, false, paint.D)] = paint;
            if (player.CtKnife != null) knives[(steam, true)] = player.CtKnife;
            if (player.TKnife != null) knives[(steam, false)] = player.TKnife;
            if (player.CtGloves != null) gloves[(steam, true)] = player.CtGloves;
            if (player.TGloves != null) gloves[(steam, false)] = player.TGloves;
            if (!string.IsNullOrEmpty(player.CtAgent)) agents[(steam, true)] = player.CtAgent;
            if (!string.IsNullOrEmpty(player.TAgent)) agents[(steam, false)] = player.TAgent;
        }
    }

    public int Count => paints.Count + knives.Count + gloves.Count + agents.Count;

    /// The agent models to precache when a map loads.
    public IEnumerable<string> AgentModels => agents.Values.Distinct().Order(StringComparer.Ordinal);

    [GeneratedRegex(@"^agents/models/[a-z0-9_]{1,40}/[a-z0-9_]{1,60}\.vmdl$")]
    private static partial Regex AgentModel();

    /// Default and bought knives; the Arms Race golden knife keeps its look.
    public static bool IsKnife(string designerName) =>
        designerName == "weapon_bayonet" || (designerName.StartsWith("weapon_knife", StringComparison.Ordinal) && designerName != "weapon_knifegg");

    public static SkinSet Parse(string json)
    {
        var file = JsonSerializer.Deserialize<SkinsFile>(json, Json) ?? throw new ArgumentException("Empty skins file");
        if (file.Hash.Length != 64 || !file.Hash.All(c => c is (>= '0' and <= '9') or (>= 'a' and <= 'f')) || file.Players == null || file.Players.Length > 128)
            throw new ArgumentException("Invalid skins file");
        foreach (var player in file.Players)
            if (player.SteamId is not { Length: 17 } || !player.SteamId.All(char.IsAsciiDigit) || !Valid(player.Ct) || !Valid(player.T) ||
                !Valid(player.CtKnife, 0) || !Valid(player.TKnife, 0) || !Valid(player.CtGloves, 1) || !Valid(player.TGloves, 1) ||
                !ValidAgent(player.CtAgent) || !ValidAgent(player.TAgent))
                throw new ArgumentException("Invalid player skins");
        var drops = file.Drops ?? [];
        if (drops.Length > 32 || !drops.All(ValidDrop)) throw new ArgumentException("Invalid skin drops");
        return new SkinSet(file.Hash, file.Players, drops);
    }

    private static readonly HashSet<string> Rarities = ["consumer", "industrial", "milspec", "restricted", "classified", "covert", "knife", "gloves", "agent"];

    // Names go into chat, so control characters, which colour chat text, are refused.
    private static bool ValidDrop(SkinDrop? d) =>
        d != null && d.Id > 0 && d.At > 0 && d.SteamId is { Length: 17 } && d.SteamId.All(char.IsAsciiDigit) && Rarities.Contains(d.Rarity ?? "") &&
        d.Name is { Length: > 0 and <= 120 } && !d.Name.Any(char.IsControl);

    /// Whether a player's knife, gloves, agent and gun finishes are the same in both sets.
    public bool SameFor(SkinSet other, ulong steamId) =>
        entries.TryGetValue(steamId, out var mine) == other.entries.TryGetValue(steamId, out var theirs) && mine == theirs;

    private static bool Valid(SkinPaint[]? paints) => paints == null || (paints.Length <= 64 && paints.All(p => Valid(p, 1)));

    private static bool Valid(SkinPaint? p, int minPaint) =>
        p == null || (p.D is >= 1 and <= 65535 && p.P >= minPaint && p.P <= 99999 && p.S is >= 0 and <= 1000 && p.W is >= 0 and <= 1);

    private static bool ValidAgent(string? model) => string.IsNullOrEmpty(model) || AgentModel().IsMatch(model);

    public bool TryGet(ulong steamId, bool ct, int defIndex, out SkinPaint paint) => paints.TryGetValue((steamId, ct, defIndex), out paint!);
    public bool TryKnife(ulong steamId, bool ct, out SkinPaint knife) => knives.TryGetValue((steamId, ct), out knife!);
    public bool TryGloves(ulong steamId, bool ct, out SkinPaint pair) => gloves.TryGetValue((steamId, ct), out pair!);
    public bool TryAgent(ulong steamId, bool ct, out string model) => agents.TryGetValue((steamId, ct), out model!);
}
