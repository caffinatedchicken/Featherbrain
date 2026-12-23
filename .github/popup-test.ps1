# Opens the popup on real Windows, clicks it and takes pictures.
$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.Windows.Forms, System.Drawing
Add-Type @'
using System; using System.Text; using System.Runtime.InteropServices;
public class W {
 [StructLayout(LayoutKind.Sequential)] public struct R { public int l,t,r,b; }
 [DllImport("user32.dll", CharSet=CharSet.Unicode)] public static extern IntPtr FindWindowW(string c, string t);
 [DllImport("user32.dll")] public static extern bool GetWindowRect(IntPtr h, out R r);
 [DllImport("user32.dll")] public static extern bool IsWindowVisible(IntPtr h);
 [DllImport("user32.dll")] public static extern IntPtr GetForegroundWindow();
 [DllImport("user32.dll")] public static extern bool SetCursorPos(int x, int y);
 [DllImport("user32.dll")] public static extern void mouse_event(uint f, uint x, uint y, uint d, IntPtr e);
}
'@
$u = 'http://127.0.0.1:3690'
New-Item -ItemType Directory -Force shots, try | Out-Null
Copy-Item FeatherBrain.exe try
function Shot($n) {
  $b = [Windows.Forms.Screen]::PrimaryScreen.Bounds
  $i = New-Object Drawing.Bitmap $b.Width, $b.Height
  $g = [Drawing.Graphics]::FromImage($i); $g.CopyFromScreen(0, 0, 0, 0, $i.Size); $i.Save("$pwd\shots\$n.png")
  $c = $i.Clone([Drawing.Rectangle]::new($b.Width - 350, $b.Height - 440, 350, 440), $i.PixelFormat)
  $m = New-Object IO.MemoryStream; $c.Save($m, [Drawing.Imaging.ImageFormat]::Png)
  $t = [Convert]::ToBase64String($m.ToArray())
  for ($k = 0; $k -lt $t.Length; $k += 4000) { Write-Host "PIC $n $($t.Substring($k, [Math]::Min(4000, $t.Length - $k)))" }
}
function Popup { $h = [W]::FindWindowW('FeatherBrainIgor', 'Igor'); if ($h -eq 0) { throw 'no popup window' }; $h }
function Start-Igor { $p = Start-Process try\FeatherBrain.exe -ArgumentList '-stille' -PassThru -RedirectStandardError try\err.txt -RedirectStandardOutput try\out.txt; Start-Sleep 3; $p }
function Click($dx) {
  $r = New-Object W+R; [void][W]::GetWindowRect((Popup), [ref]$r)
  $s = ($r.r - $r.l) / 320
  [void][W]::SetCursorPos($r.l + $dx * $s, $r.t + 337 * $s); Start-Sleep -Milliseconds 200
  [W]::mouse_event(2, 0, 0, 0, 0); [W]::mouse_event(4, 0, 0, 0, 0); Start-Sleep 1
}
function State { Invoke-RestMethod "$u/api/state" }
function Must($ok, $what) { if (-not $ok) { throw "FAILED: $what" }; "ok: $what" }

$p = Start-Igor
Must (-not [W]::IsWindowVisible((Popup))) 'hidden while there is nothing to remember'
$p.Kill(); Start-Sleep 1
$n = Get-Date
@{ next = 9; notes = @(
  @{ id = 1; at = $n.AddMinutes(-3.4).ToString('o'); kind = 'husk'; seen = $false; text = "Mester ville huske: h$([char]0xE6)lde vand p$([char]0xE5) den gode ripe & finde $([char]0xE6)blerne frem" },
  @{ id = 2; at = $n.AddMinutes(-1).ToString('o'); kind = 'husk'; seen = $false; text = "Mester ville huske: l$([char]0xE6)se" }) } |
  ConvertTo-Json -Depth 5 | Set-Content -Encoding utf8NoBOM try\igor-data.json
$fg = [W]::GetForegroundWindow()
$p = Start-Igor
Must ([W]::IsWindowVisible((Popup))) 'shown when something waits'
Must ([W]::GetForegroundWindow() -ne (Popup)) 'does not take the keyboard'
Shot a1; Start-Sleep -Milliseconds 700; Shot a2
$c0 = $p.TotalProcessorTime.TotalSeconds; $h0 = $p.HandleCount; Start-Sleep 10; $p.Refresh()
"cpu: $([math]::Round(($p.TotalProcessorTime.TotalSeconds - $c0) * 10, 1)) % of one core, memory $([math]::Round($p.WorkingSet64/1MB)) MB, handles $h0 -> $($p.HandleCount)"
Click 233
Must ((State).notes[0].seen) 'Set answers the first'
Must ([W]::GetForegroundWindow() -ne (Popup)) 'still does not take the keyboard'
Shot b1
Click 87
Must ((State).reminders.Count -eq 1) 'Om en time saves it for later'
Must (-not [W]::IsWindowVisible((Popup))) 'gone when all is answered'
Invoke-RestMethod "$u/api/popop" -Method Post -Body '{}' -Headers @{ 'X-Igor' = '1'; Origin = $u } | Out-Null
Start-Sleep 2; Shot c1
foreach ($k in 1..5) { Invoke-RestMethod "$u/api/popop" -Method Post -Body '{}' -Headers @{ 'X-Igor' = '1'; Origin = $u } | Out-Null; Start-Sleep 2; Shot "d$k" }
Click 233
Must (-not [W]::IsWindowVisible((Popup))) 'the trial can be closed'
$p.Kill(); Start-Sleep 1
@{ next = 9; notes = @(@{ id = 1; at = (Get-Date).ToString('o'); kind = 'nyt'; level = 'vent'; seen = $false; url = "$u/"; text = 'Te-manden: Den store ripe-test' }) } |
  ConvertTo-Json -Depth 5 | Set-Content -Encoding utf8NoBOM try\igor-data.json
$p = Start-Igor; Shot e1; Click 87
Must ((State).notes[0].seen) 'a video can be opened from the popup'
foreach ($x in '@kurzgesagt', 'https://www.dr.dk/nyheder/service/feeds/senestenyt') {
  Invoke-RestMethod "$u/api/nyt" -Method Post -Body (@{ page = $x; level = 'misc'; words = '' } | ConvertTo-Json) -Headers @{ 'X-Igor' = '1'; Origin = $u } | Out-Null
}
Start-Sleep 12
foreach ($f in (State).feeds) { "live: $($f.page) | started $($f.started) | $($f.name) | known $($f.known.Count) | $($f.detail)" }
Must (-not $p.HasExited) 'Igor is still awake'
$p.Kill(); Get-Content try\err.txt, try\out.txt
