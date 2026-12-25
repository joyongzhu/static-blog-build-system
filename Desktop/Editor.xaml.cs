using System.ComponentModel;
using System.IO;
using System.Windows;
using System.Windows.Input;

namespace SBBS;

public partial class Editor : Window
{
    readonly string path;
    readonly Func<string, Task> preview;
    string original;
    bool rendering;

    public Editor(string path, Func<string, Task> preview)
    {
        InitializeComponent();
        this.path = path;
        this.preview = preview;
        Title = Path.GetFileName(path) + "  ·  Markdown";
        original = Notes.Read(path);
        Body.Text = original;
    }

    string TextToSave() => Body.Text.ReplaceLineEndings(original.Contains("\r\n") ? "\r\n" : "\n");

    void Save(object sender, RoutedEventArgs e)
    {
        try
        {
            string text = TextToSave();
            Notes.SaveEdit(path, original, text);
            original = text;
            Title = Path.GetFileName(path) + "  ·  已保存";
        }
        catch (Exception ex) { MessageBox.Show(this, ex.Message); }
    }

    void OnKey(object sender, KeyEventArgs e)
    {
        if (e.Key == Key.S && Keyboard.Modifiers == ModifierKeys.Control)
        {
            Save(sender, e);
            e.Handled = true;
        }
    }

    async void ShowDraft(object sender, RoutedEventArgs e)
    {
        if (rendering) return;
        rendering = true;
        try { await preview(Body.Text); }
        catch (Exception ex) { MessageBox.Show(this, ex.Message); }
        finally { rendering = false; }
    }

    void OnClosing(object? sender, CancelEventArgs e)
    {
        e.Cancel = rendering || (TextToSave() != original && MessageBox.Show(this,
            "放弃未保存的修改？", "编辑原文", MessageBoxButton.YesNo, MessageBoxImage.Warning,
            MessageBoxResult.No) != MessageBoxResult.Yes);
    }
}
