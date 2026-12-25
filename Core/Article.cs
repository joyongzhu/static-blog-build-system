using System.Security.Cryptography;
using System.Text;
using System.Text.RegularExpressions;
using Markdig;
using Markdig.Syntax;
using Markdig.Syntax.Inlines;
using YamlDotNet.RepresentationModel;

namespace SBBS;

internal record Article(string Title, string Html)
{
    static readonly MarkdownPipeline Pipeline = new MarkdownPipelineBuilder()
        .UsePipeTables().UseAutoIdentifiers().DisableHtml().Build();

    public static string Id(string name) =>
        Convert.ToHexStringLower(SHA256.HashData(Encoding.UTF8.GetBytes(name)))[..24];

    public static Article Render(Project project, string name, string body, string assets, string prefix,
        HashSet<string> pages, bool previewDraft)
    {
        var title = "";
        body = body.ReplaceLineEndings("\n");
        if (body.StartsWith("---\n", StringComparison.Ordinal))
        {
            var end = Regex.Match(body[4..], @"(?m)^---[ \t]*$");
            if (!end.Success) throw new InvalidDataException("YAML 头部未结束");
            var yaml = new YamlStream();
            yaml.Load(new StringReader(body.Substring(4, end.Index)));
            if (yaml.Documents.Count > 0)
            {
                if (yaml.Documents.Count != 1 || yaml.Documents[0].RootNode is not YamlMappingNode fields)
                    throw new InvalidDataException("请检查 YAML 头部格式");
                foreach (var (key, value) in fields.Children)
                {
                    string? field = (key as YamlScalarNode)?.Value?.ToLowerInvariant();
                    string? data = (value as YamlScalarNode)?.Value?.Trim();
                    if (field == "title") title = data ?? "";
                    if (!previewDraft && (field is "draft" or "private") &&
                        !string.Equals(data, "false", StringComparison.OrdinalIgnoreCase))
                        throw new InvalidDataException("请取消勾选草稿或私密文章");
                }
            }
            body = body[(4 + end.Index + end.Length)..];
        }

        var doc = Markdown.Parse(body, Pipeline);
        if (doc.FirstOrDefault() is HeadingBlock { Level: 1 } heading)
        {
            var first = string.Concat(heading.Inline!.Descendants<LiteralInline>().Select(l => l.Content.ToString()));
            if (title.Length == 0) title = first;
            if (title == first) doc.Remove(heading);
        }
        if (title.Length == 0) title = Path.GetFileNameWithoutExtension(name);

        foreach (var link in doc.Descendants<LinkInline>())
        {
            var url = link.Url ?? "";
            if (url.StartsWith('#')) continue;
            if (Uri.TryCreate(url, UriKind.Absolute, out var uri) && uri.Scheme is "https" or "http" or "mailto")
                continue;
            var parts = url.Split('#', 2);
            var path = Uri.UnescapeDataString(parts[0]).Replace('\\', '/');
            if (path.StartsWith('/') || path.Contains(':') || path.Length == 0)
                throw new IOException("请使用相对路径或 HTTPS 链接：" + url);
            var file = Notes.Resolve(project.Source, Path.Combine(Path.GetDirectoryName(name)!, path));
            string rel = Path.GetRelativePath(project.Source, file).Replace('\\', '/');
            string ext = Path.GetExtension(file).ToLowerInvariant();
            if (ext == ".md" && !link.IsImage)
            {
                if (!pages.Contains(rel)) throw new IOException("链接指向未勾选的文章：" + rel);
                link.Url = prefix + "posts/" + Id(rel) + "/" + (parts.Length > 1 ? "#" + parts[1] : "");
            }
            else
            {
                if (ext is not (".png" or ".jpg" or ".jpeg" or ".webp" or ".gif" or ".avif" or ".pdf"))
                    throw new IOException("不支持的附件：" + rel);
                var target = Id(rel) + ext;
                File.Copy(file, Path.Combine(assets, target), true);
                link.Url = prefix + "media/" + target;
            }
        }
        // Hugo must never interpret notebook text as executable shortcodes.
        var html = Markdown.ToHtml(doc, Pipeline).Replace("{", "&#123;");
        return new Article(title, html);
    }
}
