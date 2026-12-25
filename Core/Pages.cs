namespace SBBS;

public interface IPublishProvider
{
    Task<string> Publish(Project project, Site site);
}

// Keep a local receipt for each destination. Never take over an existing branch.
public sealed class Pages(string receipts) : IPublishProvider
{
    public Task<string> Publish(Project project, Site site)
    {
        if (project.Repository == "") throw new InvalidOperationException("请填写 GitHub 仓库。");
        if (new Uri(project.SiteUrl()).AbsolutePath != site.Prefix)
            throw new InvalidOperationException("发布地址已变化，请重新构建。");
        return Push("https://github.com/" + project.Repository + ".git", site);
    }

    internal async Task<string> Push(string remote, Site site)
    {
        const string branch = "refs/heads/gh-pages";
        Directory.CreateDirectory(receipts);
        string receipt = Path.Combine(receipts, Article.Id(remote.ToLowerInvariant()));
        var temp = Directory.CreateTempSubdirectory("sbbs-git-");
        Task<string> Git(params string[] args) => Command.Run(temp.FullName, "git", args);
        try
        {
            await Git("init", "--quiet", "-b", "gh-pages");
            var result = await Git("ls-remote", "--refs", remote, branch);
            var head = result.Split('\t')[0];
            var previous = File.Exists(receipt) ? File.ReadAllText(receipt).Trim() : "";
            if (previous != head)
                throw new IOException("gh-pages 已存在或被其他客户端修改。已停止发布，请检查远程历史或选择新仓库。");

            if (head.Length != 0)
            {
                await Git("fetch", "--no-tags", "--depth=1", remote, branch);
                if (await Git("rev-parse", "FETCH_HEAD") != head)
                    throw new IOException("远程分支有变化，请重新检查。");
                await Git("update-ref", branch, head);
            }

            foreach (var file in Directory.EnumerateFiles(site.Output, "*", SearchOption.AllDirectories))
            {
                var path = Path.Combine(temp.FullName, Path.GetRelativePath(site.Output, file));
                Directory.CreateDirectory(Path.GetDirectoryName(path)!);
                File.Copy(file, path);
            }
            await Git("add", "-f", "--", ".");
            if (head.Length > 0 && await Git("write-tree") == await Git("rev-parse", "HEAD^{tree}"))
                return head;
            await Git("-c", "user.name=SBBS", "-c", "user.email=sbbs@users.noreply.github.com",
                "commit", "-q", "-m", "Publish static site");
            var commit = await Git("rev-parse", "HEAD");
            await Git("push", remote, "HEAD:" + branch);
            File.WriteAllText(receipt, commit);
            return commit;
        }
        finally
        {
            // Git object files can be read-only on Windows.
            foreach (var f in temp.EnumerateFiles("*", SearchOption.AllDirectories))
                f.IsReadOnly = false;
            temp.Delete(true);
        }
    }
}
