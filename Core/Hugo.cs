using System.Text.Json;

namespace SBBS;

public record Site(string Output, string Prefix, string[] Titles);
public interface ISiteGenerator
{
    Task<Site> Build(Project project, string work);
}

public sealed class Hugo(string executable) : ISiteGenerator
{
    public Task<Site> Build(Project project, string work) => Generate(project, work, null);

    public Task<Site> PreviewEdit(Project project, string work, string path, string text) =>
        Generate(project with { Selected = project.Selected.Append(path).Distinct().ToArray() }, work, (path, text));

    static string Template(string name)
    {
        using var stream = typeof(Hugo).Assembly.GetManifestResourceStream("Core.Templates." + name)
            ?? throw new FileNotFoundException(name);
        using var reader = new StreamReader(stream);
        return reader.ReadToEnd();
    }

    async Task<Site> Generate(Project project, string work, (string Path, string Text)? edit)
    {
        if (project.Selected.Length == 0) throw new InvalidOperationException("请先勾选要发布的文章。");
        if (string.IsNullOrWhiteSpace(project.Title)) throw new InvalidDataException("请填写网站标题。");
        if (Notes.Inside(project.Source, work) || Notes.Inside(work, project.Source))
            throw new IOException("笔记目录和构建目录不能相互包含。");
        string url = project.SiteUrl();
        string prefix = new Uri(url).AbsolutePath;
        string root = Path.Combine(work, Guid.NewGuid().ToString("N"));
        string output = Path.Combine(root, "public");
        string posts = Directory.CreateDirectory(Path.Combine(root, "content", "posts")).FullName;
        string assets = Directory.CreateDirectory(Path.Combine(root, "static", "media")).FullName;
        string layouts = Directory.CreateDirectory(Path.Combine(root, "layouts")).FullName;
        try
        {
            File.WriteAllText(Path.Combine(root, "hugo.json"), JsonSerializer.Serialize(new
            {
                title = project.Title, baseURL = url, languageCode = "zh-CN",
                disableKinds = new[] { "taxonomy", "term", "section", "RSS", "sitemap" },
                @params = new { night = project.Theme == "夜航" }
            }));
            foreach (var name in new[] { "baseof.html", "home.html", "page.html" })
                File.WriteAllText(Path.Combine(layouts, name), Template(name));

            var pages = project.Selected.ToHashSet(StringComparer.Ordinal);
            var titles = new List<string>();
            foreach (string name in pages)
            {
                try
                {
                    string path = Notes.Resolve(project.Source, name);
                    if (!name.EndsWith(".md", StringComparison.OrdinalIgnoreCase))
                        throw new InvalidDataException("仅支持 .md 文件");
                    bool editing = edit?.Path == name;
                    var article = Article.Render(project, name, editing ? edit!.Value.Text : Notes.Read(path),
                        assets, prefix, pages, editing);
                    titles.Add(article.Title);
                    var meta = JsonSerializer.Serialize(new { title = article.Title });
                    File.WriteAllText(Path.Combine(posts, Article.Id(name) + ".html"), meta + "\n" + article.Html);
                }
                catch (Exception ex) { throw new InvalidDataException($"{name} • {ex.Message}", ex); }
            }

            await Command.Run(root, executable, "--config", "hugo.json", "--noBuildLock");
            if (!File.Exists(Path.Combine(output, "index.html")) ||
                pages.Any(p => !File.Exists(Path.Combine(output, "posts", Article.Id(p), "index.html"))))
                throw new IOException("Hugo 未生成完整的站点。请检查版本和模板。");
            File.WriteAllText(Path.Combine(output, ".nojekyll"), "");
            return new Site(output, prefix, titles.ToArray());
        }
        catch
        {
            Directory.Delete(root, true);
            throw;
        }
    }

    public static string EditUrl(string name) => "posts/" + Article.Id(name) + "/";
}
