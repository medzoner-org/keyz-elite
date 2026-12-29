@echo off
setlocal
rem Backs the lighting up, opens the app, then restores the lighting.
rem One trial per "make windows*", which removes this folder: Linux may already be
rem stopping Windows when a trial ends.
mkdir "%~dp0running" 2>nul || (
  echo A trial already ran or is running. For another one, run make again on Linux.
  ping -n 6 127.0.0.1 >nul
  exit /b 1
)
set "D=%USERPROFILE%\keyz-trial"
set "K=%D%\keyz.exe"
set "A=%D%\keyz-desktop.exe"
set "R=%TEMP%\keyz-result.txt"
set "B=%D%\before-%RANDOM%-%RANDOM%.json"
if not exist "%D%" mkdir "%D%"
ver > "%R%"
copy /y "%~dp0keyz.exe" "%K%" >nul || goto copyfailed
copy /y "%~dp0keyz-desktop.exe" "%A%" >nul || goto copyfailed
call :run version || goto end
call :run status || goto end
call :run keys status || goto end
call :run backup "%B%" || goto end
copy /y "%B%" "%~dp0before.json" >nul
if errorlevel 1 (
  echo FAILED to export the backup>> "%R%"
  goto end
)
echo The app opens. Close it when you are done: the trial then ends by itself.
rem Keys and macros need this explicit choice.
set KEYZ_DESKTOP_APPLY=1
start "" /wait "%A%"
if errorlevel 1 echo FAILED to run the app>> "%R%"
echo ^> app closed>> "%R%"
call :run status
call :run restore "%B%"
call :run status
call :run keys status
echo ^> files >> "%R%"
dir /b "%LOCALAPPDATA%\keyz-elite-400" >> "%R%" 2>&1
goto end
:copyfailed
echo FAILED to copy the programs>> "%R%"
:end
echo END>> "%R%"
type "%R%"
copy /y "%R%" "%~dp0result.txt" >nul
echo.
echo Done. The keyboard goes back to Linux.
ping -n 16 127.0.0.1 >nul
exit /b 0
:run
echo ^> %*>> "%R%"
"%K%" %* >> "%R%" 2>&1
if errorlevel 1 (
  echo FAILED>> "%R%"
  exit /b 1
)
exit /b 0
