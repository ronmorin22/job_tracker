; Inno Setup script for the Job Tracker installer.
; Build it with ..\build-installer.ps1 (locally) or the Release workflow (CI).
; Expects dist\JobTracker.exe and dist\JobTracker.ico to exist.
;
; The installer is per-user by default (no admin prompt); someone with admin
; rights can choose "Install for all users" instead. Uninstalling removes the
; program but keeps the user's data in %APPDATA%\JobTracker.

#ifndef AppVersion
  #define AppVersion "0.0.0-dev"
#endif
#ifndef NumericVersion
  #define NumericVersion "0.0.0"
#endif

[Setup]
; AppId identifies the app for upgrades and uninstall. Never change it.
AppId={{8B5F2E4A-3C1D-4E7B-9A6F-2D1C0B9E8F7A}
AppName=Job Tracker
AppVersion={#AppVersion}
AppVerName=Job Tracker {#AppVersion}
AppPublisherURL=https://github.com/ronmorin22/job_tracker
AppSupportURL=https://github.com/ronmorin22/job_tracker/issues
AppUpdatesURL=https://github.com/ronmorin22/job_tracker/releases
VersionInfoVersion={#NumericVersion}
VersionInfoProductName=Job Tracker

DefaultDirName={autopf}\Job Tracker
DefaultGroupName=Job Tracker
DisableProgramGroupPage=yes
PrivilegesRequired=lowest
PrivilegesRequiredOverridesAllowed=dialog

ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
MinVersion=10.0

; Close a running Job Tracker before upgrading or uninstalling.
CloseApplications=yes
RestartApplications=no

OutputDir=..\dist
OutputBaseFilename=JobTracker-Setup-v{#AppVersion}
SetupIconFile=..\dist\JobTracker.ico
UninstallDisplayIcon={app}\JobTracker.ico
UninstallDisplayName=Job Tracker
WizardStyle=modern
Compression=lzma2/max
SolidCompression=yes

[Tasks]
Name: "desktopicon"; Description: "{cm:CreateDesktopIcon}"; GroupDescription: "{cm:AdditionalIcons}"; Flags: unchecked

[Files]
Source: "..\dist\JobTracker.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\dist\JobTracker.ico"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\README.md"; DestDir: "{app}"; Flags: ignoreversion

[Icons]
Name: "{autoprograms}\Job Tracker"; Filename: "{app}\JobTracker.exe"; IconFilename: "{app}\JobTracker.ico"
Name: "{autodesktop}\Job Tracker"; Filename: "{app}\JobTracker.exe"; IconFilename: "{app}\JobTracker.ico"; Tasks: desktopicon

[Run]
Filename: "{app}\JobTracker.exe"; Description: "{cm:LaunchProgram,Job Tracker}"; Flags: nowait postinstall skipifsilent
