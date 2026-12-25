using System.ComponentModel;
using System.Diagnostics;
using System.IO;
using System.Windows;
using System.Windows.Input;
using Microsoft.Win32;

namespace SBBS;

public class Entry(string name, bool included)
{
    public string Name { get; } = name;
    public bool Included { get; set; } = included;
}

public partial class MainWindow : Window
{
    static readonly string Data = Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData), "SBBS");
    static readonly string Settings = Path.Combine(Data, "project.json");
    static readonly string Work = Path.Combine(Data, "builds");
    static readonly string Last = Path.Combine(Data, "last.txt");
    static readonly string Bundled = Path.Combine(AppContext.BaseDirectory, "hugo.exe");
    readonly Hugo hugo = new(File.Exists(Bundled) ? Bundled : "hugo");
    Entry[] entries = [];
    string source = "";
    Preview? server;
    string? draftRoot;
    bool busy;
    bool loaded;

    public MainWindow() => InitializeComponent();

    async Task Run(string label, Func<Task> action)
    {
        if (busy) return;
        busy = true;
        Actions.IsEnabled = Panel.IsEnabled = false;
        Status.Text = label;
        try { await action(); }
        catch (Exception ex)
        {
            Status.Text = "操作未完成，请检查提示后重试。";
            MessageBox.Show(this, ex.Message, "SBBS", MessageBoxButton.OK, MessageBoxImage.Warning);
        }
        finally
        {
            busy = false;
            Actions.IsEnabled = Panel.IsEnabled = true;
        }
    }

    async void OnLoad(object sender, RoutedEventArgs e) => await Run("正在读取设置…", async () =>
    {
        var p = Project.Load(Settings);
        BlogTitle.Text = p.Title;
        Theme.SelectedIndex = p.Theme == "夜航" ? 1 : 0;
        Repo.Text = p.Repository;
        Status.Text = "选择文件夹后，勾选需要公开的文章。";
        if (p.Source.Length > 0) await Scan(p.Source, p.Selected);
        loaded = true;
    });

    async Task Scan(string path, string[] selected)
    {
        if (Notes.Inside(path, Data) || Notes.Inside(Data, path))
            throw new IOException("请将笔记放在 SBBS 数据目录之外。");
        var files = await Task.Run(() => Notes.Scan(path));
        var keep = selected.ToHashSet(StringComparer.Ordinal);
        entries = files.Select(f => new Entry(f, keep.Contains(f))).ToArray();
        source = RootLabel.Text = path;
        Filter.Clear();
        Files.ItemsSource = entries;
        UpdateFilter();
        Status.Text = "已扫描。新增文件需手动勾选。";
        loaded = true;
    }

    async void Choose(object sender, RoutedEventArgs e)
    {
        var dialog = new OpenFolderDialog { Title = "选择 Markdown 根目录" };
        if (dialog.ShowDialog(this) != true) return;
        await Run("正在导入…", async () =>
        {
            bool change = source.Length != 0 && dialog.FolderName != source;
            if (change && MessageBox.Show(this, "切换目录将清空当前勾选和发布目标。继续吗？",
                "切换笔记目录", MessageBoxButton.YesNo) != MessageBoxResult.Yes) return;
            await Stop();
            await Scan(dialog.FolderName, change ? [] : Selected());
            if (change) Repo.Clear();
        });
    }

    async void Refresh(object sender, RoutedEventArgs e) =>
        await Run("正在扫描…", () => Scan(RequireSource(), Selected()));

    string RequireSource() => source.Length > 0 ? source : throw new IOException("请先选择笔记文件夹。");
    string[] Selected() => entries.Where(f => f.Included).Select(f => f.Name).ToArray();
    string Current() => (Files.SelectedItem as Entry)?.Name ?? throw new IOException("请先单击文件名选中文章。");
    Project Snapshot() => new(RequireSource(), BlogTitle.Text.Trim(), Theme.SelectedIndex == 1 ? "夜航" : "松间",
        Repo.Text.Trim(), Selected());

    void UpdateFilter()
    {
        Files.Items.Filter = item => ((Entry)item).Name.Contains(Filter.Text, StringComparison.OrdinalIgnoreCase);
        Hint.Text = source == "" ? "从左侧选择笔记文件夹，开始导入 Markdown" : "没有匹配的 Markdown 文件";
        Hint.Visibility = Files.Items.Count == 0 ? Visibility.Visible : Visibility.Collapsed;
        UpdateCount();
    }

    void UpdateCount() => Totals.Text = $"共 {entries.Length} 篇  ·  已勾选 {entries.Count(x => x.Included)} 篇";
    void CountChanged(object sender, RoutedEventArgs e) => UpdateCount();
    void FilterChanged(object sender, RoutedEventArgs e) => UpdateFilter();

    async void SaveSettings(object sender, RoutedEventArgs e) => await Run("正在保存…", () =>
    {
        var p = Snapshot();
        p.SiteUrl();
        p.Save(Settings);
        Status.Text = "已保存当前项目。";
        return Task.CompletedTask;
    });

    static void Open(string target) => Process.Start(new ProcessStartInfo(target) { UseShellExecute = true });

    async void External(object sender, RoutedEventArgs e) => await Run("使用默认编辑器打开原文。", () =>
    {
        Open(Notes.Resolve(source, Current()));
        return Task.CompletedTask;
    });

    async void Locate(object sender, RoutedEventArgs e) => await Run("已定位原文。", () =>
    {
        Process.Start("explorer.exe", $"/select,\"{Notes.Resolve(source, Current())}\"");
        return Task.CompletedTask;
    });

    void DoubleEdit(object sender, MouseButtonEventArgs e)
    {
        if (Files.SelectedItem != null && e.OriginalSource is System.Windows.Controls.TextBlock) Edit(sender, e);
    }

    async void Edit(object sender, RoutedEventArgs e) => await Run("编辑完成，构建时会读取磁盘上的最新内容。", () =>
    {
        var p = Snapshot();
        string name = Current();
        var editor = new Editor(Notes.Resolve(source, name), async text =>
        {
            var site = await Task.Run(() => hugo.PreviewEdit(p, Work, name, text));
            await ShowPreview(site, Hugo.EditUrl(name));
        }) { Owner = this };
        editor.ShowDialog();
        return Task.CompletedTask;
    });

    async Task Stop()
    {
        if (server != null) await server.DisposeAsync();
        server = null;
        if (draftRoot != null)
        {
            Directory.Delete(draftRoot, true);
            draftRoot = null;
        }
        StopButton.IsEnabled = false;
    }

    async Task ShowPreview(Site site, string page = "")
    {
        await Stop();
        if (page.Length > 0) draftRoot = Path.GetDirectoryName(site.Output);
        server = new Preview(site);
        await server.Start();
        StopButton.IsEnabled = true;
        Open(server.Url + page);
        Status.Text = "本地预览运行中，修改后请重新预览。";
    }

    async void StopPreview(object sender, RoutedEventArgs e) => await Run("预览已停止。", Stop);

    async Task<Site> Build(Project project)
    {
        project.Save(Settings);
        var site = await Task.Run(() => hugo.Build(project, Work));
        File.WriteAllText(Last, site.Output);
        Status.Text = $"已构建 {site.Titles.Length} 篇文章。点击右上角查看静态文件。";
        return site;
    }

    async void BuildSite(object sender, RoutedEventArgs e) =>
        await Run("Hugo 正在构建…", () => Build(Snapshot()));

    async void PreviewSite(object sender, RoutedEventArgs e) =>
        await Run("正在构建预览…", async () => await ShowPreview(await Build(Snapshot())));

    async void OpenOutput(object sender, RoutedEventArgs e) => await Run("可以复制 public 目录中的全部文件。", () =>
    {
        var path = File.Exists(Last) ? File.ReadAllText(Last) : "";
        if (!Directory.Exists(path) || !Notes.Inside(Work, path)) throw new IOException("请先构建网站。");
        Open(path);
        return Task.CompletedTask;
    });

    async void Publish(object sender, RoutedEventArgs e) => await Run("正在重新构建正式网站…", async () =>
    {
        var p = Snapshot();
        if (p.Repository == "") throw new IOException("请填写已有 GitHub 仓库，例如 alice/blog。");
        var site = await Build(p);
        var files = Directory.GetFiles(site.Output, "*", SearchOption.AllDirectories);
        string sample = string.Join("\n", p.Selected.Take(10));
        if (p.Selected.Length > 10) sample += "\n…";
        var question = $"目标：{p.Repository}  /  gh-pages\n网址：{p.SiteUrl()}\n\n" +
            $"将公开 {p.Selected.Length} 篇文章及其引用的附件，共 {files.Length} 个文件。\n{sample}\n\n" +
            "未勾选的旧文章将从站点移除，历史提交仍会保留。确认推送吗？";
        if (MessageBox.Show(this, question, "确认公开发布", MessageBoxButton.YesNo,
            MessageBoxImage.Warning, MessageBoxResult.No) != MessageBoxResult.Yes)
        {
            Status.Text = "已取消推送。";
            return;
        }
        Status.Text = "正在推送，请按 Git 提示完成登录…";
        var hash = await new Pages(Path.Combine(Data, "receipts")).Publish(p, site);
        Status.Text = $"远程提交 {hash[..8]}。请在 GitHub Pages 检查部署状态。";
        MessageBox.Show(this, $"gh-pages 已同步。首次请在仓库 Settings → Pages 选择 gh-pages / (root)。\n" +
            $"GitHub 完成部署后访问 {p.SiteUrl()}。", "推送完成");
    });

    async void OnClosing(object? sender, CancelEventArgs e)
    {
        if (busy) { e.Cancel = true; return; }
        try
        {
            if (loaded && source != "") Snapshot().Save(Settings);
            if (server != null)
            {
                e.Cancel = true;
                busy = true;
                await Stop();
                busy = false;
                _ = Dispatcher.InvokeAsync(Close);
            }
        }
        catch (Exception ex)
        {
            busy = false;
            MessageBox.Show(ex.Message);
        }
    }
}
