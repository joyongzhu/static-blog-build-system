using System.Text;
using System.Text.Json;
using System.Text.RegularExpressions;

namespace SBBS;

public sealed record Project(string Source, string Title, string Theme, string Repository, string[] Selected)
{
    public static Project Empty => new("", "我的博客", "松间", "", []);

    public string SiteUrl()
    {
        if (Repository.Length == 0) return "https://example.org/";
        if (!Regex.IsMatch(Repository, @"\A[A-Za-z0-9][A-Za-z0-9-]*/[A-Za-z0-9_][A-Za-z0-9_.-]*\z")
            || Repository.EndsWith(".git", StringComparison.OrdinalIgnoreCase))
            throw new InvalidOperationException("仓库格式应为 用户名/仓库名，无需网址或 .git 后缀。");
        var parts = Repository.Split('/');
        var domain = parts[0].ToLowerInvariant() + ".github.io";
        return "https://" + domain + "/" +
            (parts[1].Equals(domain, StringComparison.OrdinalIgnoreCase) ? "" : parts[1] + "/");
    }

    public void Save(string file)
    {
        Directory.CreateDirectory(Path.GetDirectoryName(file)!);
        var temp = file + ".tmp";
        File.WriteAllText(temp, JsonSerializer.Serialize(this, new JsonSerializerOptions { WriteIndented = true }));
        File.Move(temp, file, true);
    }

    public static Project Load(string file) => File.Exists(file)
        ? JsonSerializer.Deserialize<Project>(File.ReadAllText(file)) ?? throw new InvalidDataException(file)
        : Empty;
}

public static class Notes
{
    static readonly UTF8Encoding Strict = new(false, true);

    public static string[] Scan(string source)
    {
        var options = new EnumerationOptions
        {
            RecurseSubdirectories = true, IgnoreInaccessible = false,
            AttributesToSkip = FileAttributes.Hidden | FileAttributes.System | FileAttributes.ReparsePoint
        };
        return Directory.EnumerateFiles(source, "*", options)
            .Where(f => Path.GetExtension(f).Equals(".md", StringComparison.OrdinalIgnoreCase))
            .Select(f => Path.GetRelativePath(source, f).Replace('\\', '/'))
            .Where(f => !f.Split('/').Any(part => part.StartsWith('.')))
            .Order(StringComparer.Ordinal).ToArray();
    }

    public static bool Inside(string root, string file)
    {
        string rel = Path.GetRelativePath(root, file);
        return !Path.IsPathRooted(rel) && rel != ".." && !rel.StartsWith(".." + Path.DirectorySeparatorChar);
    }

    public static string Resolve(string root, string relative)
    {
        var full = Path.GetFullPath(relative, root);
        if (!Inside(root, full) || relative.Contains(':') || Path.IsPathRooted(relative))
            throw new IOException("拒绝访问目录外文件：" + relative);
        var cursor = root;
        foreach (string part in Path.GetRelativePath(root, full).Split(Path.DirectorySeparatorChar))
        {
            cursor = Path.Combine(cursor, part);
            if (part.StartsWith('.') || (File.GetAttributes(cursor) &
                (FileAttributes.ReparsePoint | FileAttributes.Hidden | FileAttributes.System)) != 0)
                throw new IOException("拒绝隐藏文件或符号链接：" + relative);
        }
        return full;
    }

    public static string Read(string path) => Strict.GetString(File.ReadAllBytes(path)).TrimStart('\uFEFF');

    public static void SaveEdit(string path, string original, string edited)
    {
        if (original == edited) return;
        byte[] bytes = File.ReadAllBytes(path);
        if (Strict.GetString(bytes).TrimStart('\uFEFF') != original)
            throw new IOException("文件已在外部修改。请先复制当前编辑内容，再重新打开原文进行合并。");
        var encoding = new UTF8Encoding(bytes.AsSpan().StartsWith(Encoding.UTF8.Preamble), true);
        string temp = path + "." + Guid.NewGuid().ToString("N") + ".tmp";
        try
        {
            File.WriteAllText(temp, edited, encoding);
            File.Replace(temp, path, null);
        }
        finally { File.Delete(temp); }
    }
}
