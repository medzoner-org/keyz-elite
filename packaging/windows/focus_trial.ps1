# Checks that the app survives a focus which WebView2 refuses, then cancels an
# import and imports a profile through the native dialog.
param([Parameter(Mandatory)][string]$Program, [string[]]$Steps = @("disabled", "minimized", "import"))
$ErrorActionPreference = "Stop"
Add-Type -AssemblyName UIAutomationClient, UIAutomationTypes
Add-Type -Namespace Keyz -Name Native -MemberDefinition @"
[DllImport("user32.dll")] public static extern bool EnableWindow(IntPtr w, bool on);
[DllImport("user32.dll")] public static extern bool IsWindowEnabled(IntPtr w);
[DllImport("user32.dll")] public static extern bool IsIconic(IntPtr w);
[DllImport("user32.dll")] public static extern bool ShowWindow(IntPtr w, int how);
[DllImport("user32.dll")] public static extern bool SetForegroundWindow(IntPtr w);
[DllImport("user32.dll")] public static extern IntPtr SendMessage(IntPtr w, uint m, IntPtr a, IntPtr b);
[DllImport("user32.dll")] public static extern IntPtr GetDlgItem(IntPtr w, int id);
[DllImport("user32.dll", EntryPoint = "SendMessageW", CharSet = CharSet.Unicode)] public static extern IntPtr SendText(IntPtr w, uint m, IntPtr a, string text);
"@
$element = [Windows.Automation.AutomationElement]
$types = [Windows.Automation.ControlType]
$log = [IO.Path]::GetTempFileName()
$app = Start-Process $Program -PassThru -RedirectStandardError $log

function Check($step) {
  Start-Sleep 2
  if ($app.HasExited) { Get-Content $log | Write-Host; throw "the application stopped: $step" }
  Write-Host "ok: $step"
}
function Find($root, $type, $name, $seconds = 30) {
  $condition = [Windows.Automation.AndCondition]::new(
    [Windows.Automation.PropertyCondition]::new($element::ControlTypeProperty, $type),
    [Windows.Automation.PropertyCondition]::new($element::NameProperty, $name))
  for ($i = 0; $i -lt $seconds; $i++) {
    $found = $root.FindFirst("Descendants", $condition)
    if ($found) { return $found }
    Start-Sleep 1
  }
}
function Need($root, $type, $name) {
  $found = Find $root $type $name
  if (-not $found) { Check "looking for $name"; throw "$name not found" }
  $found
}
function Click($root, $name) {
  (Need $root $types::Button $name).GetCurrentPattern([Windows.Automation.InvokePattern]::Pattern).Invoke()
}
# WM_SETFOCUS, as Windows sends it.
function Focus { [void][Keyz.Native]::SendMessage($window, 7, [IntPtr]::Zero, [IntPtr]::Zero) }
function NeedPageFocus {
  $focus = $element::FocusedElement.Current
  if ($focus.ControlType -ne $types::Document -or $focus.Name -ne "KEYZ Elite 400") {
    throw "the page did not get the focus back: $($focus.ControlType.ProgrammaticName) $($focus.Name)"
  }
}
function OpenImport {
  Click $page "Import JSON profile (up to 1024 bytes)"
  $dialog = Need $page $types::Window "Import local lighting profile"
  if ([Keyz.Native]::IsWindowEnabled($window)) { throw "the dialog did not disable the window" }
  Focus
  Check "focus behind the dialog"
  $dialog
}

try {
  for ($i = 0; $i -lt 30 -and -not $app.HasExited -and $app.MainWindowTitle -ne "KEYZ Elite 400"; $i++) {
    Start-Sleep 1
    $app.Refresh()
  }
  $window = $app.MainWindowHandle
  [void][Keyz.Native]::SetForegroundWindow($window)
  Check "open"
  if ("disabled" -in $Steps) {
    [void][Keyz.Native]::EnableWindow($window, $false)
    if ([Keyz.Native]::IsWindowEnabled($window)) { throw "the window is not disabled" }
    Focus
    [void][Keyz.Native]::EnableWindow($window, $true)
    Check "focus while disabled"
  }
  if ("minimized" -in $Steps) {
    [void][Keyz.Native]::ShowWindow($window, 6)
    if (-not [Keyz.Native]::IsIconic($window)) { throw "the window is not minimized" }
    Focus
    [void][Keyz.Native]::ShowWindow($window, 9)
    Check "focus while minimized"
  }
  if ("import" -in $Steps) {
    $page = $element::FromHandle($window)
    # The page may not listen yet to the first click.
    for ($i = 0; $i -lt 10; $i++) {
      Click $page "Local profiles"
      if (Find $page $types::Button "Import JSON profile (up to 1024 bytes)" 3) { break }
    }
    $dialog = OpenImport
    $dialog.GetCurrentPattern([Windows.Automation.WindowPattern]::Pattern).Close()
    [void](Need $page $types::Text "Import cancelled.")
    Check "import cancelled"
    NeedPageFocus

    $file = Join-Path ([IO.Path]::GetTempPath()) "keyz-trial.json"
    [IO.File]::WriteAllText($file, '{"format":"keyz-local-profile-v1","version":1,"name":"Trial","effect":"static","level":80}')
    $dialog = OpenImport
    $dialog = [IntPtr]$dialog.Current.NativeWindowHandle
    $name = [Keyz.Native]::GetDlgItem($dialog, 0x47C) # cmb13
    if ($name -eq [IntPtr]::Zero) { throw "no file name field" }
    [void][Keyz.Native]::SendText($name, 0xC, [IntPtr]::Zero, $file) # WM_SETTEXT
    [void][Keyz.Native]::SendMessage($dialog, 0x111, [IntPtr]1, [IntPtr]::Zero) # WM_COMMAND, IDOK
    [void](Need $page $types::Text "JSON profile imported. Simulation unchanged.")
    Check "profile imported"
    NeedPageFocus
  }
} finally {
  if (-not $app.HasExited) { $app.Kill() }
}
