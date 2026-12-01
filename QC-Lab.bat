@echo off
rem QC Lab launcher - opens the app in its own window (Microsoft Edge app mode)
setlocal
set "APP=%~dp0QC-Lab.html"
set "URL=file:///%APP:\=/%"
set "EDGE=%ProgramFiles(x86)%\Microsoft\Edge\Application\msedge.exe"
if not exist "%EDGE%" set "EDGE=%ProgramFiles%\Microsoft\Edge\Application\msedge.exe"
set "CHROME=%ProgramFiles%\Google\Chrome\Application\chrome.exe"
if exist "%EDGE%" (
  start "" "%EDGE%" --app="%URL%" --window-size=1366,860
) else if exist "%CHROME%" (
  start "" "%CHROME%" --app="%URL%" --window-size=1366,860
) else (
  start "" "%APP%"
)
endlocal
