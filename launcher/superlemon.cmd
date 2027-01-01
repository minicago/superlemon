@echo off
setlocal

rem The command "superlemon" starts the server with the contest of the
rem current directory.

set "SUPERLEMON_HOME=%~dp0.."

if exist "%SUPERLEMON_HOME%\runtime\node.exe" goto bundled

where node >nul 2>nul
if errorlevel 1 goto nonode

node "%SUPERLEMON_HOME%\server\launch.js" %*
exit /b %ERRORLEVEL%

:bundled
"%SUPERLEMON_HOME%\runtime\node.exe" "%SUPERLEMON_HOME%\server\launch.js" %*
exit /b %ERRORLEVEL%

:nonode
echo superlemon: node was not found in the PATH
exit /b 1