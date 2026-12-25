using SBBS;

static void Check(bool ok, string name)
{
    if (!ok) throw new Exception("FAILED: " + name);
    Console.WriteLine("PASS " + name);
}

static async Task Reject(Func<Task> action, string message)
{
    try { await action(); }
    catch (Exception ex) when (ex.Message.Contains(message)) { Check(true, message); return; }
    throw new Exception("Expected rejection: " + message);
}

var sandbox = Directory.CreateTempSubdirectory("SBBS-");
var root = sandbox.FullName;
try
{
    string source = Directory.CreateDirectory(Path.Combine(root, "中文 目录")).FullName;
    string work = Path.Combine(root, "build");
    var hugo = new Hugo(args.FirstOrDefault() ?? "hugo");
    var project = new Project(source, "书架", "松间", "alice/MyBlog", ["首页.md", "随笔/日记.md"]);
    Directory.CreateDirectory(Path.Combine(source, "随笔"));
    string first = Path.Combine(source, "首页.md");
    string original = "# 新的一天\n\n[去散步](随笔/日记.md)\n\n![图](a%20b.png)\n\n{{< fake >}}";
    File.WriteAllText(first, original);
    File.WriteAllText(Path.Combine(source, "随笔/日记.md"), "---\ntitle: 夜色\n---\n[返回](../首页.md)");
    File.WriteAllText(Path.Combine(source, "a b.png"), "IMAGE");
    File.WriteAllText(Path.Combine(source, "草稿.md"), "---\ndraft: true\n---\nSECRET");
    File.WriteAllText(Path.Combine(source, ".hidden.md"), "SECRET");
    File.WriteAllText(Path.Combine(source, "private.png"), "SECRET");
    Check(Notes.Scan(source).Length == 3, "scan");
    string file = Path.Combine(root, "project.json");
    project.Save(file);
    Check(Project.Load(file).Selected.SequenceEqual(project.Selected), "settings");
    Check((project with { Repository = "alice/Alice.github.io" }).SiteUrl() == "https://alice.github.io/", "user pages");
    var site = await hugo.Build(project, work);
    Check(site.Titles.SequenceEqual(["新的一天", "夜色"]), "titles");
    Check(File.ReadAllText(first) == original, "input unchanged");
    Check(!Directory.GetFiles(site.Output, "*", SearchOption.AllDirectories)
        .Any(f => File.ReadAllText(f).Contains("SECRET")), "privacy");
    await using (var preview = new Preview(site))
    {
        await preview.Start();
        using var client = new HttpClient();
        var home = await client.GetStringAsync(preview.Url);
        var post = await client.GetStringAsync(preview.Url + Hugo.EditUrl("首页.md"));
        Check(home.Contains("夜色") && home.Contains("/MyBlog/" + Hugo.EditUrl("首页.md")), "homepage");
        Check(post.Contains("/MyBlog/" + Hugo.EditUrl("随笔/日记.md")), "internal links");
        var image = Directory.GetFiles(Path.Combine(site.Output, "media")).Single();
        Check(post.Contains("/MyBlog/media/" + Path.GetFileName(image)) &&
            await client.GetStringAsync(preview.Url + "media/" + Path.GetFileName(image)) == "IMAGE", "image");
    }
    await Reject(() => hugo.Build(project with { Selected = [] }, work), "勾选");
    await Reject(() => hugo.Build(project with { Selected = ["草稿.md"] }, work), "草稿");
    await Reject(() => hugo.Build(project with { Selected = ["首页.md"] }, work), "未勾选");
    await Reject(() => hugo.PreviewEdit(project, work, "首页.md", "![bad](../private.png)"), "目录外");
    Check(File.Exists(Path.Combine(site.Output, "index.html")), "keep last build");
    var night = await hugo.Build(project with { Theme = "夜航" }, work);
    Check(File.ReadAllText(Path.Combine(night.Output, "index.html")).Contains("class=\"night\""), "theme");
    Notes.SaveEdit(first, original, "EDIT");
    await Reject(() => Task.Run(() => Notes.SaveEdit(first, original, "lost")), "外部修改");
    var edited = await hugo.PreviewEdit(project, work, "草稿.md", "---\ndraft: true\n---\n# 未保存\n草稿");
    Check(edited.Titles.Contains("未保存") && !File.ReadAllText(Path.Combine(source, "草稿.md")).Contains("未保存"), "unsaved preview");
    await Reject(() => hugo.Build(project with { Repository = "alice/blog.git" }, work), "仓库格式");
    if (!OperatingSystem.IsWindows())
    {
        File.CreateSymbolicLink(Path.Combine(source, "symlink.png"), Path.Combine(source, "private.png"));
        await Reject(() => hugo.PreviewEdit(project, work, "首页.md", "![link](symlink.png)"), "符号链接");
    }
    var pages = new Pages(Path.Combine(root, "receipts"));
    var repo = Path.Combine(root, "remote.git");
    await Command.Run(root, "git", "init", "--bare", repo);
    string before = await pages.Push(repo, site);
    Check(await pages.Push(repo, site) == before, "unchanged publication");
    var after = await pages.Push(repo, night);
    Check(after != before && await Command.Run(repo, "git", "rev-parse", "gh-pages^") == before, "fast-forward");
    var tree = await Command.Run(repo, "git", "ls-tree", "-r", "--name-only", "gh-pages");
    Check(tree.Contains(".nojekyll") && !tree.Contains(".md") && !tree.Contains("project.json"), "output only");
    var offline = await hugo.Build(project with { Selected = ["首页.md"] }, work);
    await pages.Push(repo, offline);
    var reduced = await Command.Run(repo, "git", "ls-tree", "-r", "--name-only", "gh-pages");
    Check(!reduced.Contains("media/") && !reduced.Contains(Hugo.EditUrl("随笔/日记.md")), "remove old files");
    await Reject(() => new Pages(Path.Combine(root, "foreign")).Push(repo, site), "停止发布");
}
finally
{
    foreach (var file in sandbox.EnumerateFiles("*", SearchOption.AllDirectories))
        file.IsReadOnly = false;
    sandbox.Delete(true);
}
