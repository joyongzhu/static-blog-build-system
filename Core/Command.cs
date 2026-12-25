using System.Diagnostics;

namespace SBBS;

internal static class Command
{
    public static async Task<string> Run(string cwd, string executable, params string[] args)
    {
        var info = new ProcessStartInfo(executable)
        {
            WorkingDirectory = cwd, UseShellExecute = false, CreateNoWindow = true,
            RedirectStandardError = true, RedirectStandardOutput = true, RedirectStandardInput = true
        };
        foreach (var arg in args) info.ArgumentList.Add(arg);
        info.Environment["GIT_TERMINAL_PROMPT"] = "0";
        using var proc = Process.Start(info) ?? throw new IOException("无法启动 " + executable);
        proc.StandardInput.Close();
        var output = proc.StandardOutput.ReadToEndAsync();
        var errors = proc.StandardError.ReadToEndAsync();
        using var timeout = new CancellationTokenSource(TimeSpan.FromMinutes(5));
        try { await proc.WaitForExitAsync(timeout.Token); }
        catch (OperationCanceledException)
        {
            if (!proc.HasExited) proc.Kill(true);
            throw new TimeoutException("执行超时：" + executable);
        }
        if (proc.ExitCode != 0) throw new IOException($"{executable} 执行失败：{await errors}\n{await output}");
        return (await output).Trim();
    }
}
