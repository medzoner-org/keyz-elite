@echo off
setlocal
rem Backs the lighting up, opens the app, then restores the lighting.
set "D=%USERPROFILE%\keyz-trial"
set "K=%D%\keyz.exe"
set "A=%D%\keyz-desktop.exe"
set "R=%TEMP%\keyz-result.txt"
set "B=%D%\before-%RANDOM%-%RANDOM%.json"
if not exist "%D%" mkdir "%D%"
copy /y "%~dp0keyz.exe" "%K%" >nul
copy /y "%~dp0keyz-desktop.exe" "%A%" >nul
ver > "%R%"
call :run version || goto end
call :run status || goto end
call :run backup "%B%" || goto end
copy /y "%B%" "%~dp0before.json" >nul
if errorlevel 1 (
  echo FAILED to export the backup>> "%R%"
  goto end
)
echo The app opens. Close it when you are done: the trial then ends by itself.
start "" /wait "%A%"
echo ^> app closed, code %errorlevel% >> "%R%"
call :run status
call :run restore "%B%"
call :run status
echo ^> files >> "%R%"
dir /b "%LOCALAPPDATA%\keyz-elite-400" >> "%R%" 2>&1
:end
echo END>> "%R%"
type "%R%"
copy /y "%R%" "%~dp0result.txt" >nul
echo.
echo Done. The keyboard goes back to Linux.
ping -n 16 127.0.0.1 >nul
exit /b
:run
echo ^> %*>> "%R%"
"%K%" %* >> "%R%" 2>&1
if errorlevel 1 (
  echo FAILED>> "%R%"
  exit /b 1
)
exit /b 0
