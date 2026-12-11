using System.Text.Json;

namespace ClutchbaseAccess;

public sealed record SkinPaint(int D, int P, int S, double W);
public sealed record PlayerSkins(string SteamId, SkinPaint[]? Ct = null, SkinPaint[]? T = null);
public sealed record SkinsFile(string Hash, PlayerSkins[] Players);

/// The gun finishes the control plane chose for each player and team. The
/// agent writes them to skins.json; an invalid file loads nothing.
public sealed class SkinSet
{
    public const long MaxFileBytes = 4 << 20;
    private static readonly JsonSerializerOptions Json = new() { PropertyNamingPolicy = JsonNamingPolicy.CamelCase };
    private readonly Dictionary<(ulong SteamId, bool Ct, int DefIndex), SkinPaint> paints = new();
    public string Hash { get; }
    public static readonly SkinSet Empty = new("", []);

    private SkinSet(string hash, PlayerSkins[] players)
    {
        Hash = hash;
        foreach (var player in players) {
            ulong steam = ulong.Parse(player.SteamId, System.Globalization.CultureInfo.InvariantCulture);
            foreach (var paint in player.Ct ?? []) paints[(steam, true, paint.D)] = paint;
            foreach (var paint in player.T ?? []) paints[(steam, false, paint.D)] = paint;
        }
    }

    public int Count => paints.Count;

    public static SkinSet Parse(string json)
    {
        var file = JsonSerializer.Deserialize<SkinsFile>(json, Json) ?? throw new ArgumentException("Empty skins file");
        if (file.Hash.Length != 64 || !file.Hash.All(c => c is (>= '0' and <= '9') or (>= 'a' and <= 'f')) || file.Players == null || file.Players.Length > 128)
            throw new ArgumentException("Invalid skins file");
        foreach (var player in file.Players)
            if (player.SteamId is not { Length: 17 } || !player.SteamId.All(char.IsAsciiDigit) || !Valid(player.Ct) || !Valid(player.T))
                throw new ArgumentException("Invalid player skins");
        return new SkinSet(file.Hash, file.Players);
    }

    private static bool Valid(SkinPaint[]? paints) =>
        paints == null || (paints.Length <= 64 && paints.All(p => p.D is >= 1 and <= 65535 && p.P is >= 1 and <= 99999 && p.S is >= 0 and <= 1000 && p.W is >= 0 and <= 1));

    public bool TryGet(ulong steamId, bool ct, int defIndex, out SkinPaint paint) => paints.TryGetValue((steamId, ct, defIndex), out paint!);
}
