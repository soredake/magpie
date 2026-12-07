; Inno Setup script for magpie (https://github.com/yetone/magpie).
;
; Build it with installer\build.ps1, which finds ISCC, fills in the version
; and the arch, and expects dist\magpie-windows-<arch>.exe (make
; release-windows). Manually:
;
;   ISCC.exe /DMyAppVersion=0.1.5301 /DMyVersionInfo=0.1.5301.0 installer\magpie.iss
;
; Installing over a running magpie closes it first and starts it again
; afterwards, and uninstalling runs `magpie uninstall --yes --keep-data`:
; every agent is put back the way it was while magpie's settings, providers,
; sign-ins and usage in %USERPROFILE%\.config\magpie stay, so installing
; again finds everything as it was.
;
; A package manager names itself on the command line, as oh-my-posh's MSI
; takes INSTALLER:
;
;   magpie-...-setup.exe /VERYSILENT /INSTALLER=winget
;
; The value is recorded in HKCU\Software\magpie's `Installer`, and magpie
; leaves the Start menu shortcut and the Installed apps entry to this
; installer from then on instead of adding its own beside them. Without it
; the value is `manual`: this installer put them there too.

#ifndef MyAppVersion
  #define MyAppVersion "dev"
#endif
#ifndef MyVersionInfo
  #define MyVersionInfo "0.0.0.0"
#endif
#ifndef MyArch
  #define MyArch "amd64"
#endif

#define MyAppName "magpie"
#define MyAppExeName "magpie.exe"
#define MyAppURL "https://usemagpie.ai"
#define MyAppGithub "https://github.com/yetone/magpie"

[Setup]
; Keep this AppId forever: it is what Windows sees as one program across
; upgrades, and what the uninstaller's registry key is made from.
AppId={{7D3C1B42-58A9-4C1E-9C6D-1F0B6A2E4C77}
AppName={#MyAppName}
AppVersion={#MyAppVersion}
AppVerName={#MyAppName} {#MyAppVersion}
VersionInfoVersion={#MyVersionInfo}
AppPublisher={#MyAppName}
AppPublisherURL={#MyAppURL}
AppSupportURL={#MyAppGithub}/issues
AppUpdatesURL={#MyAppURL}
DefaultDirName={autopf}\magpie
DisableProgramGroupPage=yes
DisableWelcomePage=yes
DisableReadyPage=yes
AllowNoIcons=yes
; magpie updates itself and keeps its settings as the user, so the installer
; is the user's too, with no administrator: the same folder magpie installs
; itself into (%LOCALAPPDATA%\Programs\magpie), which its updater can write.
PrivilegesRequired=lowest
; Windows 10 1809: magpie needs WebView2, and its bundled ConPTY for Windows 10.
MinVersion=10.0.17763
OutputDir=..\dist
OutputBaseFilename=magpie-{#MyAppVersion}-windows-{#MyArch}-setup
SetupIconFile=magpie.ico
UninstallDisplayIcon={app}\{#MyAppExeName}
UninstallDisplayName={#MyAppName}
Compression=lzma2/max
SolidCompression=yes
LZMAUseSeparateProcess=yes
WizardStyle=modern
; A running magpie is closed and started again by [Code] below, silently,
; rather than by Inno's own "close applications" list.
CloseApplications=no
RestartApplications=no
ChangesAssociations=no
; No [UninstallDelete] on purpose: %USERPROFILE%\.config\magpie and
; %APPDATA%\magpie (WebView2's profile) are the user's and are left alone.

#if MyArch == "arm64"
ArchitecturesAllowed=arm64
ArchitecturesInstallIn64BitMode=arm64
#else
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
#endif

[Languages]
Name: "english"; MessagesFile: "compiler:Default.isl"

[Tasks]
Name: "startmenu"; Description: "Create a &Start Menu shortcut"; GroupDescription: "Shortcuts:"
; Off by default, as most users don't want one; start menu is on.
Name: "desktopicon"; Description: "Create a &desktop shortcut"; GroupDescription: "Shortcuts:"; Flags: unchecked

[Files]
Source: "..\dist\magpie-windows-{#MyArch}.exe"; DestDir: "{app}"; DestName: "{#MyAppExeName}"; Flags: ignoreversion

[Icons]
; The same Magpie.lnk magpie itself makes on its first start, so an upgrade
; or a later start keeps pointing this one at the exe instead of adding a
; second entry.
Name: "{autoprograms}\Magpie"; Filename: "{app}\{#MyAppExeName}"; Tasks: startmenu; Comment: "All your plans, one pool. Any agent."
Name: "{autodesktop}\Magpie"; Filename: "{app}\{#MyAppExeName}"; Tasks: desktopicon; Comment: "All your plans, one pool. Any agent."

[Registry]
; Win+R and `start magpie` find it before the first launch (magpie rewrites
; this itself at every start, so it follows the exe if it is moved).
Root: HKCU; Subkey: "Software\Microsoft\Windows\CurrentVersion\App Paths\magpie.exe"; ValueType: string; ValueName: ""; ValueData: "{app}\{#MyAppExeName}"; Flags: uninsdeletekey
Root: HKCU; Subkey: "Software\Microsoft\Windows\CurrentVersion\App Paths\magpie.exe"; ValueType: string; ValueName: "Path"; ValueData: "{app}"
; The folder magpie's own updater installed itself into, so an update
; replaces this copy rather than putting a second one in the default folder.
Root: HKCU; Subkey: "Software\magpie"; ValueType: string; ValueName: "InstallLocation"; ValueData: "{app}"; Flags: uninsdeletevalue
; The installer that installed magpie (INSTALLER=winget, or "manual"):
; magpie reads it at every start and leaves the Start menu shortcut, App
; Paths and Installed apps entry to this installer (shortcut.Ensure).
Root: HKCU; Subkey: "Software\magpie"; ValueType: string; ValueName: "Installer"; ValueData: "{code:InstallerValue}"; Flags: uninsdeletevalue

[Run]
; Only when it was running before the install: close it, update it, and put
; it back. Runs in silent installs too, so an unattended update restarts it.
Filename: "{app}\{#MyAppExeName}"; Description: "Start magpie"; Flags: nowait; Check: RestartMagpie

[UninstallRun]
; magpie's own uninstall: it disconnects every agent and puts back what each
; had (Codex's config.toml, Claude Code's settings), stops its background
; service, removes its login item and app registration. --keep-data stops
; short of deleting settings, providers, sign-ins and usage.
Filename: "{app}\{#MyAppExeName}"; Parameters: "uninstall --yes --keep-data --from-installer"; Flags: runhidden waituntilterminated skipifdoesntexist; RunOnceId: "MagpieUninstall"

[Code]
var
  MagpieWasRunning: Boolean;

// InstallerValue is the installer that installed magpie, as it named itself
// on the command line: INSTALLER=winget (or /INSTALLER=winget) from winget's
// switches, anything else a package manager calls itself. "manual" when it
// said nothing, the setup.exe run by hand. Param is what {code:} passes,
// nothing where the script names none.
function InstallerValue(Param: String): String;
var
  V: String;
  At: Integer;
begin
  V := ExpandConstant('{param:INSTALLER}');
  if V = '' then
  begin
    // a bare NAME=value, which {param:} doesn't take for one of its own
    V := Uppercase(GetCmdTail());
    At := Pos('INSTALLER=', V);
    if At > 0 then
    begin
      V := Copy(V, At + Length('INSTALLER='), Length(V));
      At := Pos(' ', V);
      if At > 0 then
        V := Copy(V, 1, At - 1);
      V := RemoveQuotes(V);
    end
    else
      V := '';
  end;
  if V = '' then
    V := 'manual';
  Result := Lowercase(V);
end;

// MagpieRunning: is a magpie.exe process alive? tasklist's exact-name filter
// keeps out anything else, and /FO CSV keeps its lines to one process each.
function MagpieRunning(): Boolean;
var
  OutputPath: String;
  ResultCode: Integer;
  Lines: TArrayOfString;
  I: Integer;
begin
  Result := False;
  OutputPath := ExpandConstant('{tmp}\magpie-tasklist.txt');
  DeleteFile(OutputPath);
  if not Exec(ExpandConstant('{cmd}'),
    '/C tasklist /FI "IMAGENAME eq magpie.exe" /NH /FO CSV > "' + OutputPath + '"',
    '', SW_HIDE, ewWaitUntilTerminated, ResultCode) then
    Exit;
  if not FileExists(OutputPath) then
    Exit;
  if not LoadStringsFromFile(OutputPath, Lines) then
    Exit;
  for I := 0 to GetArrayLength(Lines) - 1 do
  begin
    if Pos('"magpie.exe"', Lowercase(Lines[I])) > 0 then
    begin
      Result := True;
      Exit;
    end;
  end;
end;

// StopMagpie: close every running magpie without a dialog. It is asked to
// quit first (taskkill without /F posts WM_CLOSE); a tray app can just hide
// its window at that, so it is then ended, and its children with it (/T)
// or the install would meet a locked exe. RestartMagpie puts it back.
procedure StopMagpie();
var
  ResultCode: Integer;
  I: Integer;
begin
  if not MagpieRunning() then
    Exit;
  MagpieWasRunning := True;
  Exec(ExpandConstant('{sys}\taskkill.exe'), '/IM magpie.exe /T', '',
    SW_HIDE, ewWaitUntilTerminated, ResultCode);
  for I := 1 to 6 do
  begin
    Sleep(250);
    if not MagpieRunning() then
      Exit;
  end;
  Exec(ExpandConstant('{sys}\taskkill.exe'), '/IM magpie.exe /T /F', '',
    SW_HIDE, ewWaitUntilTerminated, ResultCode);
  for I := 1 to 24 do
  begin
    Sleep(250);
    if not MagpieRunning() then
      Exit;
  end;
end;

function RestartMagpie(): Boolean;
begin
  Result := MagpieWasRunning and FileExists(ExpandConstant('{app}\{#MyAppExeName}'));
end;

// Before the first file is copied, so the exe is never locked.
function PrepareToInstall(var NeedsRestart: Boolean): String;
begin
  StopMagpie();
  Result := '';
end;

// usUninstall is before [UninstallRun]: magpie must be gone before its own
// uninstall runs (it refuses while an app is served) and before the files
// are deleted.
procedure CurUninstallStepChanged(CurUninstallStep: TUninstallStep);
begin
  if CurUninstallStep = usUninstall then
    StopMagpie();
end;
